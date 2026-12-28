package main

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestReaderCache(t *testing.T) {
	root := t.TempDir()
	link := "https://example.org/report"
	get := func(s string, n int64) ([]byte, error) {
		if s != link || n > 4<<20 {
			t.Fatal(s, n)
		}
		return []byte("<html><head><title>Field report</title></head><body><nav>MenuTrash</nav><article><p>" + strings.Repeat("This is a detailed <strong>field report</strong> about the weather in the mountains. ", 12) + "</p><script>HiddenScript</script></article></body></html>"), nil
	}
	p, e := readPage(root, link, false, get)
	if e != nil || p.Format == nil || !strings.Contains(p.Body, "field report") || strings.Contains(p.Body, "MenuTrash") || strings.Contains(p.Body, "HiddenScript") {
		t.Fatal(e, p.Body)
	}
	cached, e := readPage(root, link, true, nil)
	if e != nil || cached.Body != p.Body || cached.Format == nil {
		t.Fatal(e)
	}
	if _, e = readPage(root, link+"2", true, nil); e != notCached {
		t.Fatal(e)
	}
}
func TestReaderLive(t *testing.T) {
	link := os.Getenv("NNW_TEST_ARTICLE")
	if link == "" {
		t.Skip()
	}
	p, e := readPage(t.TempDir(), link, false, fetch)
	if e != nil || len(p.Body) < 500 {
		t.Fatal(e, len(p.Body))
	}
	t.Log(len(p.Body), "bytes, styled:", p.Format != nil)
}

func TestReaderBlocked(t *testing.T) {
	root := t.TempDir()
	link := "https://example.org/blocked"
	p, err := readPage(root, link, false, func(string, int64) ([]byte, error) { return nil, errors.New("HTTP 403") })
	if err == nil || p.Body != "" {
		t.Fatal("blocked page should leave snippet visible")
	}
	if _, err = readPage(root, link, true, nil); err != notCached {
		t.Fatal("cached a failed request")
	}
}
