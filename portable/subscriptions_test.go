package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOPML(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "in")
	dst := filepath.Join(d, "out")
	data := `<opml><body><outline text="Tech"><outline xmlUrl="https://example.org/a?x=1&amp;y=2"/><outline xmlUrl="https://example.org/a?x=1&amp;y=2"/><outline xmlUrl="file:///secret"/><outline xmlUrl="http://insecure.test"/><outline xmlUrl="https://user:secret@host/"/></outline></body></opml>`
	if e := os.WriteFile(src, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	s := State{Feeds: []string{"/secret"}}
	msg, e := s.importOPML(src)
	if e != nil || len(s.Feeds) != 2 || !strings.Contains(msg, "duplicates 1, skipped 3") {
		t.Fatal(e, msg, s)
	}
	if _, e = s.exportOPML(dst); e != nil {
		t.Fatal(e)
	}
	if _, e = s.exportOPML(dst); e == nil {
		t.Fatal("overwrote export")
	}
	var b State
	if _, e = b.importOPML(dst); e != nil || len(b.Feeds) != 1 || b.Feeds[0] != s.Feeds[1] {
		t.Fatal(b, e)
	}
}
func TestBadImport(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bad")
	var s State
	if e := os.WriteFile(p, []byte(`<opml><body><outline xmlUrl="https://a.test"/>`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := s.importOPML(p); e == nil || len(s.Feeds) != 0 {
		t.Fatal("partial import")
	}
}
func TestPause(t *testing.T) {
	s := State{Feeds: []string{"/nonexistent"}, Paused: map[string]bool{"/nonexistent": true}, Items: []Article{{Title: "saved"}}}
	if e := s.refreshLocal(); e != nil || len(s.Items) != 1 {
		t.Fatal(e)
	}
}
