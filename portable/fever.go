package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"
)

type Fever struct {
	Auth  int `json:"auth"`
	Feeds []struct {
		ID    int64
		Title string
	}
	Items []struct {
		ID               int64
		Feed             int64 `json:"feed_id"`
		Title, URL, HTML string
		Read             int   `json:"is_read"`
		Saved            int   `json:"is_saved"`
		When             int64 `json:"created_on_time"`
	}
}

var feverCall = func(q url.Values, form url.Values) (Fever, error) {
	var v Fever
	key := os.Getenv("NNW_FEVER_KEY")
	if key == "" || resolve(server, server) == "" {
		return v, errors.New("set NNW_FEVER_KEY and HTTPS Fever endpoint")
	}
	u, e := url.Parse(server)
	if e != nil {
		return v, e
	}
	q.Set("api", "")
	u.RawQuery = q.Encode()
	form.Set("api_key", key)
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.PostForm(u.String(), form)
	if e != nil {
		return v, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return v, fmt.Errorf("Fever HTTP %d", resp.StatusCode)
	}
	e = json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&v)
	if e == nil && v.Auth != 1 {
		e = errors.New("Fever authorization failed")
	}
	return v, e
}

func (s *State) fresh() error {
	if !readOnly {
		for len(s.Pending) > 0 {
			c := s.Pending[0]
			as := map[string]string{"read": "read", "unread": "unread", "star": "saved", "unstar": "unsaved"}[c.Op]
			if as == "" {
				return errors.New("invalid Fever change")
			}
			if _, e := feverCall(url.Values{}, url.Values{"mark": {"item"}, "as": {as}, "id": {c.ID}}); e != nil {
				return e
			}
			reply, e := feverCall(url.Values{"items": {""}, "with_ids": {c.ID}}, url.Values{})
			if e != nil {
				return e
			}
			if len(reply.Items) != 1 {
				return errors.New("Fever update missing")
			}
			item := reply.Items[0]
			if strconv.FormatInt(item.ID, 10) != c.ID || ((as == "read" || as == "unread") && (item.Read != 0) != (as == "read")) || ((as == "saved" || as == "unsaved") && (item.Saved != 0) != (as == "saved")) {
				return errors.New("Fever change not confirmed")
			}
			s.Pending = s.Pending[1:]
		}
	}
	f, e := feverCall(url.Values{"feeds": {""}}, url.Values{})
	if e != nil {
		return e
	}
	names := map[int64]string{}
	for _, x := range f.Feeds {
		names[x.ID] = x.Title
	}
	page, e := feverCall(url.Values{"items": {""}}, url.Values{})
	if e != nil {
		return e
	}
	var snap Snapshot
	seen := map[string]bool{}
	for _, x := range page.Items {
		a := Article{Feed: strconv.FormatInt(x.Feed, 10), Source: names[x.Feed], ID: strconv.FormatInt(x.ID, 10), Title: x.Title, URL: x.URL, Body: plain(x.HTML), Seen: x.Read != 0, Star: x.Saved != 0, When: x.When}
		if m := img.FindStringSubmatch(x.HTML); len(m) > 1 {
			a.Image = resolve(a.URL, m[1])
		}
		snap.Items = append(snap.Items, a)
		seen[a.key()] = true
	}
	for _, a := range s.Items {
		if !seen[a.key()] {
			snap.Items = append(snap.Items, a)
		}
	}
	return s.merge(snap)
}
