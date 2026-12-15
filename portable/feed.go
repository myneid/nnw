package main

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

var tags = regexp.MustCompile("(?s)<[^>]*>")
var breaks = regexp.MustCompile("(?i)<(?:br|/p|/div|/li|/h[1-6])[^>]*>")
var img = regexp.MustCompile("(?i)<img[^>]*[[:space:]]src=[\"']([^\"']+)")

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func plain(s string) string {
	var out []string
	for _, v := range strings.Split(breaks.ReplaceAllString(s, "\n"), "\n") {
		x := strings.Join(strings.Fields(clean(html.UnescapeString(tags.ReplaceAllString(v, "")))), " ")
		if x != "" {
			out = append(out, x)
		}
	}
	return strings.Join(out, "\n")
}
func resolve(base, ref string) string {
	if strings.TrimSpace(ref) == "" {
		return ""
	}
	u, e := url.Parse(base)
	if e != nil {
		return ""
	}
	v, e := u.Parse(strings.TrimSpace(ref))
	if e != nil || v.User != nil || v.Host == "" || v.Scheme != "https" {
		return ""
	}
	return v.String()
}
func fetch(raw string, limit int64) ([]byte, error) {
	if resolve(raw, raw) == "" {
		return nil, errors.New("HTTPS URL required")
	}
	tr := &http.Transport{}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(addr)
		if e != nil {
			return nil, e
		}
		ips, e := net.DefaultResolver.LookupIP(ctx, "ip4", host)
		if e != nil {
			return nil, e
		}
		for _, ip := range ips {
			if ip.IsGlobalUnicast() && !ip.IsPrivate() {
				v := ip.To4()
				if v == nil || v[0] == 100 && v[1] >= 64 && v[1] < 128 {
					continue
				}
				return (&net.Dialer{}).DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), port))
			}
		}
		return nil, errors.New("no public feed address")
	}
	defer tr.CloseIdleConnections()
	client := http.Client{Timeout: 12 * time.Second, Transport: tr, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || r.URL.Scheme != "https" || r.URL.User != nil {
			return errors.New("unsafe redirect")
		}
		return nil
	}}
	resp, e := client.Get(raw)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("download too large")
	}
	return b, e
}

type Link struct {
	URL    string `xml:"url,attr"`
	Href   string `xml:"href,attr"`
	Rel    string `xml:"rel,attr"`
	Type   string `xml:"type,attr"`
	Medium string `xml:"medium,attr"`
	Text   string `xml:",chardata"`
}
type Entry struct {
	Title       string `xml:"title"`
	ID          string `xml:"id"`
	GUID        string `xml:"guid"`
	Links       []Link `xml:"link"`
	Enclosures  []Link `xml:"enclosure"`
	Content     []Link `xml:"content"`
	Thumb       Link   `xml:"thumbnail"`
	Summary     string `xml:"summary"`
	Description string `xml:"description"`
	Encoded     string `xml:"encoded"`
	Date        string `xml:"pubDate"`
	Updated     string `xml:"updated"`
	Published   string `xml:"published"`
}
type Feed struct {
	Title   string  `xml:"title"`
	Items   []Entry `xml:"item"`
	Entries []Entry `xml:"entry"`
}

func first(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
func parseFeed(raw string, b []byte) ([]Article, error) {
	var doc struct {
		XMLName xml.Name
		Channel Feed `xml:"channel"`
		Feed
	}
	if e := xml.Unmarshal(b, &doc); e != nil {
		return nil, e
	}
	f := doc.Channel
	if doc.XMLName.Local == "feed" {
		f = doc.Feed
	} else if doc.XMLName.Local != "rss" {
		return nil, errors.New("not RSS or Atom")
	}
	var out []Article
	for _, v := range append(f.Items, f.Entries...) {
		a := Article{Feed: raw, Source: first(plain(f.Title), raw), Title: first(plain(v.Title), "(Untitled)")}
		body := v.Encoded
		for _, l := range append(append(v.Links, v.Enclosures...), v.Content...) {
			if l.Rel == "alternate" || l.Rel == "" && l.Href != "" {
				a.URL = resolve(raw, l.Href)
			}
			if (l.Medium == "image" || strings.HasPrefix(l.Type, "image/")) && a.Image == "" {
				a.Image = resolve(raw, first(l.URL, l.Href))
			}
		}
		for _, l := range v.Links {
			if l.Text != "" {
				a.URL = resolve(raw, l.Text)
			}
		}
		for _, l := range v.Content {
			body = first(body, l.Text)
		}
		body = first(body, v.Description, v.Summary)
		a.Body = plain(body)
		a.ID = first(v.ID, v.GUID, a.URL, hash(a.Title+body))
		if a.Image == "" {
			a.Image = resolve(raw, v.Thumb.URL)
		}
		if m := img.FindStringSubmatch(body); a.Image == "" && len(m) > 1 {
			a.Image = resolve(first(a.URL, raw), html.UnescapeString(m[1]))
		}
		for _, layout := range []string{time.RFC3339, time.RFC1123Z, time.RFC1123, time.RFC822Z, "2006-01-02T15:04:05"} {
			if t, e := time.Parse(layout, first(v.Published, v.Date, v.Updated)); e == nil {
				a.When = t.Unix()
				break
			}
		}
		out = append(out, a)
	}
	return out, nil
}
func (s *State) refreshLocal() error {
	index := map[string]int{}
	for i, a := range s.Items {
		index[a.key()] = i
	}
	var errs []error
	for _, u := range s.Feeds {
		if s.Paused[u] {
			continue
		}
		var b []byte
		var e error
		if strings.HasPrefix(u, "/") {
			b, e = os.ReadFile(u)
		} else {
			b, e = fetch(u, 12<<20)
		}
		if e != nil {
			errs = append(errs, e)
			continue
		}
		entries, e := parseFeed(u, b)
		if e != nil {
			errs = append(errs, e)
			continue
		}
		for _, a := range entries {
			if i, ok := index[a.key()]; ok {
				a.Seen = s.Items[i].Seen
				a.Star = s.Items[i].Star
				s.Items[i] = a
			} else {
				index[a.key()] = len(s.Items)
				s.Items = append(s.Items, a)
			}
		}
	}
	sort.SliceStable(s.Items, func(i, j int) bool { return s.Items[i].When > s.Items[j].When })
	return errors.Join(errs...)
}
