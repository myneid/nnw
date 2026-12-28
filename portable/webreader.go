package main

import (
	"bytes"
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	readability "codeberg.org/readeck/go-readability/v2"
)

type webPage struct {
	Body   string
	Format *typography
	Image  string
}

var notCached = errors.New("not cached offline")
var unreadable = errors.New("no readable article found")

func readPage(root, link string, localOnly bool, get func(string, int64) ([]byte, error)) (webPage, error) {
	path := filepath.Join(root, "reader", hash(link)+".json")
	var cached webPage
	if load(path, &cached) == nil && cached.Body != "" {
		return cached, nil
	}
	if localOnly {
		return webPage{}, notCached
	}
	data, err := get(link, 4<<20)
	if err != nil {
		return webPage{}, errors.New("publisher unavailable")
	}
	u, err := url.Parse(link)
	if err != nil {
		return webPage{}, unreadable
	}
	result, err := readability.FromReader(bytes.NewReader(data), u)
	if err != nil || result.Node == nil {
		return webPage{}, unreadable
	}
	var html bytes.Buffer
	if result.RenderHTML(&html) != nil {
		return webPage{}, unreadable
	}
	var a Article
	a.setBody(html.String())
	if len(strings.Fields(a.Body)) < 20 {
		return webPage{}, unreadable
	}
	page := webPage{a.Body, a.Format, resolve(link, result.ImageURL())}
	if save(path, page) != nil {
		return page, errors.New("could not cache article")
	}
	return page, nil
}

type webResult struct {
	page webPage
	err  error
}

// A detached request may finish caching, but cannot update another selection.
type webReader struct {
	key   string
	ready chan webResult
	page  webPage
	slots chan struct{}
}

func webKey(a Article) string { return previewID(a) + "\x00" + a.URL }
func (r *webReader) close() {
	r.key = ""
	r.page = webPage{}
	r.ready = nil
}
func (r *webReader) toggle(a Article) string {
	if r.key != "" {
		r.close()
		return ""
	}
	link := previewURL(a.URL)
	if link == "" {
		return "No usable article link"
	}
	if r.slots == nil {
		r.slots = make(chan struct{}, 2)
	}
	select {
	case r.slots <- struct{}{}:
	default:
		return "Downloads busy · W retry"
	}
	r.key = webKey(a)
	r.ready = make(chan webResult, 1)
	go func(out chan webResult, slots chan struct{}, root string, localOnly bool) {
		page, err := readPage(root, link, localOnly, fetch)
		<-slots
		out <- webResult{page, err}
	}(r.ready, r.slots, dir, offline)
	return ""
}
