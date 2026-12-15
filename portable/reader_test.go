package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFeeds(t *testing.T) {
	for _, raw := range []string{
		`<rss xmlns:media="http://search.yahoo.com/mrss/"><channel><title>Test</title><item><title>One</title><guid>A</guid><link>https://site.test/a</link><description><![CDATA[<p>Hello</p>]]></description><media:content medium="image" url="https://site.test/img"/></item></channel></rss>`,
		`<feed xmlns="http://www.w3.org/2005/Atom"><title>Test</title><entry><title>One</title><id>A</id><link href="https://site.test/a"/><content type="html">&lt;p&gt;Hello&lt;/p&gt;</content><link rel="enclosure" type="image/jpeg" href="https://site.test/img"/></entry></feed>`,
	} {
		a, e := parseFeed("https://site.test/rss", []byte(raw))
		if e != nil || len(a) != 1 || a[0].Body != "Hello" || a[0].ID != "A" || a[0].Image != "https://site.test/img" || a[0].URL != "https://site.test/a" {
			t.Fatalf("%+v %v", a, e)
		}
	}
	if strings.Contains(clean("\033]bad\a"), "\033") {
		t.Fatal("escape leaked")
	}
}
func TestOffline(t *testing.T) {
	old := backend
	backend = "local"
	defer func() { backend = old }()
	p := filepath.Join(t.TempDir(), "feed.xml")
	if e := os.WriteFile(p, []byte("<rss><channel><item><title>A</title><guid>a</guid></item></channel></rss>"), 0600); e != nil {
		t.Fatal(e)
	}
	s := State{Feeds: []string{p}}
	if e := s.refreshLocal(); e != nil {
		t.Fatal(e)
	}
	s.change(0, "star")
	s.change(0, "read")
	if e := s.refreshLocal(); e != nil || len(s.Items) != 1 || !s.Items[0].Seen || !s.Items[0].Star || len(s.Pending) != 0 {
		t.Fatal(s, e)
	}
	if e := save(p+".json", s); e != nil {
		t.Fatal(e)
	}
	var check State
	if e := load(p+".json", &check); e != nil || !check.Items[0].Star {
		t.Fatal(e)
	}
}
func TestDirectory(t *testing.T) {
	old, ob, oh, od, ol := call, backend, home, shared, limit
	defer func() { call, backend, home, shared, limit = old, ob, oh, od, ol }()
	backend = "directory"
	home = t.TempDir()
	shared = t.TempDir()
	limit = 2
	count := 0
	read, star := false, false
	call = func(args ...string) ([]byte, error) {
		switch args[0] {
		case "list":
			return []byte(fmt.Sprintf(`[[],[["F","Feed",[["1","Title",%t,%t,12]]]]]`, read, star)), nil
		case "preview":
			return []byte("https://example.test\nhttps://example.test/photo.jpg\n<p>Body</p>"), nil
		case "read":
			read = true
		case "star":
			star = true
		default:
			t.Fatal(args)
		}
		count++
		return []byte(fmt.Sprintf("%t:%t", read, star)), nil
	}
	if e := publish(); e != nil {
		t.Fatal(e)
	}
	a, b := State{Device: strings.Repeat("a", 32)}, State{Device: strings.Repeat("b", 32)}
	for _, s := range []*State{&a, &b} {
		if e := s.refresh(); e != nil || s.Items[0].Body != "Body" {
			t.Fatal(s, e)
		}
	}
	a.change(0, "read")
	b.change(0, "star")
	for _, s := range []*State{&a, &b} {
		if e := s.refresh(); e != nil || len(s.Pending) != 1 {
			t.Fatal(s, e)
		}
	}
	for j := 0; j < 2; j++ {
		if e := publish(); e != nil {
			t.Fatal(e)
		}
	}
	if count != 2 {
		t.Fatal("duplicate replay", count)
	}
	for _, s := range []*State{&a, &b} {
		if e := s.refresh(); e != nil || len(s.Pending) != 0 || !s.Items[0].Seen || !s.Items[0].Star {
			t.Fatal(s, e)
		}
	}
	if a.merge(Snapshot{Generation: 1}) == nil {
		t.Fatal("accepted stale snapshot")
	}
}
func TestNoFalseAck(t *testing.T) {
	old := call
	defer func() { call = old }()
	call = func(...string) ([]byte, error) { return []byte("false:false"), nil }
	r := Request{Device: strings.Repeat("a", 32), Changes: []Change{{Op: "read", Seq: 1}}}
	var v Snapshot
	if applyQueue(&v, r) == nil || v.Ack[r.Device] != 0 {
		t.Fatal("acked failed read")
	}
	r.Changes[0].Seq = 2
	if applyQueue(&v, r) == nil {
		t.Fatal("sequence gap")
	}
}
func TestFever(t *testing.T) {
	old := feverCall
	defer func() { feverCall = old }()
	saved := false
	feverCall = func(q, form url.Values) (Fever, error) {
		if form.Get("as") == "saved" {
			saved = true
		}
		var v Fever
		raw := `{"auth":1,"feeds":[{"id":1,"title":"News"}],"items":[{"id":3,"feed_id":1,"title":"One","is_saved":0}]}`
		if saved {
			raw = strings.Replace(raw, "saved\":0", "saved\":1", 1)
		}
		return v, json.Unmarshal([]byte(raw), &v)
	}
	s := State{}
	if e := s.fresh(); e != nil || len(s.Items) != 1 {
		t.Fatal(e, s)
	}
	s.change(0, "star")
	if e := s.fresh(); e != nil || !s.Items[0].Star || len(s.Pending) != 0 {
		t.Fatal(s, e)
	}
}

func TestSSHTransport(t *testing.T) {
	old, host := backend, server
	defer func() { backend, server = old, host }()
	backend = "remote"
	server = "mac-fixture"
	bin := t.TempDir()
	fixture := `#!/bin/sh
set -e
test "$7" = mac-fixture
test "$8" = '~/.local/bin/nnw-portable --serve'
read -r payload || test -n "$payload"
case "$payload" in *'"Device":"test-device"'*) echo '{"Items":[{"ID":"remote-test"}]}';; *) exit 2;; esac
`
	if e := os.WriteFile(filepath.Join(bin, "ssh"), []byte(fixture), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", bin)
	snap, e := exchange(Request{Device: "test-device"})
	if e != nil || len(snap.Items) != 1 || snap.Items[0].ID != "remote-test" {
		t.Fatal(snap, e)
	}
}
func TestBridgeMatches(t *testing.T) {
	b, e := os.ReadFile("../bridge.applescript")
	if e != nil || string(b) != script {
		t.Fatal("sync embedded bridge with ../bridge.applescript", e)
	}
}
