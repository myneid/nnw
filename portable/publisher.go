package main

import (
	"bytes"
	"encoding/xml"
	"net/url"
	"strings"
)

// Upgrade only the fetch URL. NetNewsWire uses the original feed ID for edits.
func previewURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || u.Hostname() == "" || u.Port() != "" && u.Port() != "443" {
		return ""
	}
	if u.Scheme == "http" {
		u.Scheme = "https"
	}
	if u.Scheme != "https" {
		return ""
	}
	return u.String()
}

func pageImage(page string, b []byte) string {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	var twitter string
	for {
		tok, err := d.RawToken()
		if err != nil {
			return twitter
		}
		tag, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch strings.ToLower(tag.Name.Local) {
		case "body":
			return twitter
		case "meta":
			var key, value string
			for _, a := range tag.Attr {
				switch strings.ToLower(a.Name.Local) {
				case "property", "name":
					key = strings.ToLower(strings.TrimSpace(a.Value))
				case "content":
					value = strings.TrimSpace(a.Value)
				}
			}
			candidate := resolve(page, value)
			if candidate == "" {
				continue
			}
			switch key {
			case "og:image", "og:image:secure_url", "og:image:url":
				return candidate
			case "twitter:image", "twitter:image:src":
				twitter = candidate
			}
		}
	}
}

func discoverImage(a Article, get func(string, int64) ([]byte, error)) string {
	if feed := previewURL(a.Feed); feed != "" {
		if data, e := get(feed, 12<<20); e == nil {
			rows, _ := parseFeed(feed, data)
			for _, r := range rows {
				if (r.ID == a.ID && a.ID != "" || r.URL != "" && r.URL == a.URL) && r.Image != "" {
					return r.Image
				}
			}
		}
	}
	if page := previewURL(a.URL); page != "" {
		if data, e := get(page, 3<<20); e == nil {
			return pageImage(page, data)
		}
	}
	return ""
}
