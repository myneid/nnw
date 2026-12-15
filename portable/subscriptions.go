package main

import (
	"bufio"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type outline struct {
	Text string `xml:"text,attr"`
	Type string `xml:"type,attr"`
	URL  string `xml:"xmlUrl,attr"`
}
type document struct {
	XMLName xml.Name  `xml:"opml"`
	Version string    `xml:"version,attr"`
	Title   string    `xml:"head>title"`
	Feeds   []outline `xml:"body>outline"`
}

func validURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && clean(raw) == raw
}
func (s *State) subscribe(raw string) error {
	if !validURL(raw) && !filepath.IsAbs(raw) {
		return errors.New("use HTTPS or an absolute local file path")
	}
	for _, u := range s.Feeds {
		if u == raw {
			return errors.New("already subscribed")
		}
	}
	s.Feeds = append(s.Feeds, raw)
	return nil
}

// Read outlines as a stream so even nested folders do not need recursion.
func (s *State) importOPML(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	r := &io.LimitedReader{R: f, N: 8<<20 + 1}
	d := xml.NewDecoder(r)
	var add []string
	seen := map[string]bool{}
	for _, u := range s.Feeds {
		seen[u] = true
	}
	depth, skipped, duplicates := 0, 0, 0
	root, body, inBody := false, false, false
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
		switch x := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				if root || x.Name.Local != "opml" {
					return "", errors.New("expected an OPML document")
				}
				root = true
			}
			if depth == 2 && x.Name.Local == "body" {
				body = true
				inBody = true
			}
			if !inBody || x.Name.Local != "outline" {
				continue
			}
			for _, a := range x.Attr {
				if !strings.EqualFold(a.Name.Local, "xmlUrl") {
					continue
				}
				u := strings.TrimSpace(a.Value)
				if !validURL(u) {
					skipped++
				} else if seen[u] {
					duplicates++
				} else {
					seen[u] = true
					add = append(add, u)
				}
				break
			}
		case xml.EndElement:
			if depth == 2 {
				inBody = false
			}
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(x)) != "" {
				return "", errors.New("unexpected text outside OPML")
			}
		}
	}
	if !body || r.N == 0 {
		return "", errors.New("missing OPML body or input exceeds 8 MiB")
	}
	s.Feeds = append(s.Feeds, add...)
	return fmt.Sprintf("Added %d, duplicates %d, skipped %d (HTTPS only)", len(add), duplicates, skipped), nil
}
func (s *State) exportOPML(path string) (string, error) {
	doc := document{Version: "2.0", Title: "nnw subscriptions"}
	names := map[string]string{}
	for _, a := range s.Items {
		names[a.Feed] = a.Source
	}
	for _, u := range s.Feeds {
		if validURL(u) {
			doc.Feeds = append(doc.Feeds, outline{first(names[u], u), "rss", u})
		}
	}
	b, e := xml.MarshalIndent(doc, "", "  ")
	if e != nil {
		return "", e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return "", e
	}
	_, e = f.WriteString(xml.Header + string(b) + "\n")
	ce := f.Close()
	if e != nil {
		return "", e
	}
	if ce != nil {
		return "", ce
	}
	return fmt.Sprintf("Exported %d subscriptions; omitted %d local paths", len(doc.Feeds), len(s.Feeds)-len(doc.Feeds)), nil
}
func (s *State) status(u string) string {
	if s.Paused[u] {
		return "paused"
	}
	return "active"
}
func prompt(in *bufio.Reader, h, w int, label string) (string, error) {
	var line []rune
	for {
		fmt.Printf("\033[%d;1H\033[K%s", h, clip(label+string(line), w-1))
		r, _, e := in.ReadRune()
		if e != nil {
			return "", e
		}
		switch r {
		case 27, 3:
			return "", nil
		case 10, 13:
			return strings.TrimSpace(string(line)), nil
		case 127, 8:
			if len(line) > 0 {
				line = line[:len(line)-1]
			}
		default:
			if r >= 32 && len(line) < 4096 {
				line = append(line, r)
			}
		}
	}
}
func (s *State) manager(in *bufio.Reader, h, w int) (string, error) {
	page := 0
	size := max(1, h-5)
	msg := ""
	for {
		fmt.Print("\033[2J\033[H\033[1;36mSubscriptions\033[0m")
		for i := page; i < min(page+size, len(s.Feeds)); i++ {
			u := s.Feeds[i]
			fmt.Printf("\033[%d;1H%s", i-page+3, clip(fmt.Sprintf("%d  %-6s  %s", i+1, s.status(u), u), w-1))
		}
		fmt.Printf("\033[%d;1H%s\033[%d;1H%s", h-2, clip(msg, w-1), h-1, clip("a add   i import   e export   number pause/resume   n/p pages   q back", w-1))
		cmd, e := prompt(in, h, w, "> ")
		if e != nil {
			return "", e
		}
		if cmd == "q" || cmd == "" {
			return msg, nil
		}
		if cmd == "n" {
			if page+size < len(s.Feeds) {
				page += size
			}
			continue
		}
		if cmd == "p" {
			page = max(0, page-size)
			continue
		}
		if readOnly && cmd != "e" {
			msg = "Read only"
			continue
		}
		if cmd == "a" || cmd == "i" || cmd == "e" {
			label := map[string]string{"a": "HTTPS URL or absolute file: ", "i": "Import OPML: ", "e": "New OPML file: "}[cmd]
			v, e := prompt(in, h, w, label)
			if e != nil {
				return "", e
			}
			if v == "" {
				continue
			}
			switch cmd {
			case "a":
				e = s.subscribe(v)
				msg = "Subscribed"
			case "i":
				msg, e = s.importOPML(v)
			case "e":
				msg, e = s.exportOPML(v)
			}
			if e != nil {
				msg = e.Error()
				continue
			}
			if cmd == "e" {
				continue
			}
		} else {
			n, e := strconv.Atoi(cmd)
			if e != nil || n < 1 || n > len(s.Feeds) {
				msg = "Choose a feed number"
				continue
			}
			if s.Paused == nil {
				s.Paused = map[string]bool{}
			}
			u := s.Feeds[n-1]
			s.Paused[u] = !s.Paused[u]
			msg = "Feed " + s.status(u)
		}
		if e = save(stateFile, s); e != nil {
			return "", e
		}
		msg += " · q back, then r to refresh"
	}
}
