package main

import (
	"bytes"
	"image"
	"os"
	"strings"
	"testing"
)

func TestPublisherImages(t *testing.T) {
	a := Article{Feed: "http://news.example/index.xml", URL: "https://news.example/story", ID: "42"}
	hits := 0
	got := discoverImage(a, func(u string, _ int64) ([]byte, error) {
		hits++
		if u != "https://news.example/index.xml" {
			t.Fatal(u)
		}
		return []byte(`<rss><channel><item><guid>41</guid><enclosure type="image/jpeg" url="https://news.example/other"/></item><item><guid>42</guid><enclosure type="image/jpeg" url="https://news.example/photo"/></item></channel></rss>`), nil
	})
	if got != "https://news.example/photo" || hits != 1 {
		t.Fatal(got, hits)
	}
	got = discoverImage(a, func(u string, _ int64) ([]byte, error) {
		if u == a.URL {
			return []byte(`<html><head><meta name="twitter:image" content="/twitter"><META content="/story.jpg?a=1&amp;b=2" property="og:image"></head>`), nil
		}
		return []byte("<rss><channel/></rss>"), nil
	})
	if got != "https://news.example/story.jpg?a=1&b=2" {
		t.Fatal(got)
	}
	for _, u := range []string{"file:///tmp/a", "http://user:password@news.example", "http://localhost:8000/"} {
		if previewURL(u) != "" {
			t.Fatal(u)
		}
	}
}
func TestGizmodoPreview(t *testing.T) {
	if os.Getenv("NNW_TEST_GIZMODO") != "1" {
		t.Skip("optional publisher test")
	}
	a := Article{Feed: "http://gizmodo.com/index.xml", URL: "https://gizmodo.com/curry-barker-says-obsession-2-is-not-in-the-works-yet-2000852964", ID: "https://gizmodo.com/?p=2000852964"}
	allowed := func(u string, n int64) ([]byte, error) {
		if !strings.HasPrefix(u, "https://gizmodo.com/") {
			t.Fatal(u)
		}
		t.Log(u)
		return fetch(u, n)
	}
	a.Image = discoverImage(a, allowed)
	if !strings.HasPrefix(a.Image, "https://gizmodo.com/app/uploads/2026/03/Obsession-Bear-Nikki-") {
		t.Fatal(a.Image)
	}
	data, e := allowed(a.Image, 6<<20)
	if e != nil {
		t.Fatal(e)
	}
	cfg, format, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	t.Log(format, cfg.Width, cfg.Height)
	oldDir, oldOffline := dir, offline
	defer func() { dir, offline = oldDir, oldOffline }()
	dir = t.TempDir()
	rendered, c, r := picture(a, 76, 48)
	if len(rendered) == 0 || c < 1 || r < 1 {
		t.Fatal("no rendered image")
	}
	offline = true
	cached, _, _ := picture(a, 76, 48)
	if !bytes.Equal(rendered, cached) {
		t.Fatal("offline image mismatch")
	}
	t.Log("rendered and cached", len(rendered), "bytes", c, r, "cells")
	page, e := allowed(a.URL, 3<<20)
	if e != nil {
		t.Fatal(e)
	}
	if u := pageImage(a.URL, page); !strings.Contains(u, "Obsession-Bear-Nikki") {
		t.Fatal("page fallback", u)
	}
}
