package main

import (
	"strings"
	"testing"
	"time"
)

func TestNearbyPreload(t *testing.T) {
	old, b, o := call, backend, offline
	defer func() { call, backend, offline = old, b, o }()
	backend = "netnewswire"
	offline = false
	calls := make(chan string, 8)
	gate := make(chan struct{})
	call = func(args ...string) ([]byte, error) {
		if args[0] != "preview" {
			t.Errorf("unexpected operation %s", args[0])
		}
		calls <- args[2]
		if args[2] == "C" {
			<-gate
		}
		return []byte("https://example.test/" + args[2] + "\n\nPreview " + args[2]), nil
	}
	s := State{}
	for _, id := range strings.Split("ABCDEF", "") {
		s.Items = append(s.Items, Article{Feed: "F", ID: id, Title: id})
	}
	s.Items[1].Body = "selected"
	rows := []int{0, 1, 2, 4, 5}
	p := newWarmer()
	wait := func(c string) {
		t.Helper()
		select {
		case v := <-calls:
			if v != c {
				t.Fatalf("got %s want %s", v, c)
			}
		case <-time.After(time.Second):
			t.Fatal("blocked", c)
		}
	}
	receive := func() {
		t.Helper()
		select {
		case r := <-p.ready:
			p.accept(&s, r)
		case <-time.After(time.Second):
			t.Fatal("result blocked")
		}
	}
	p.schedule(&s, rows, 1)
	wait("C")
	p.schedule(&s, rows, 1)
	if len(p.loading) != 1 {
		t.Fatal("duplicate request")
	}
	p.schedule(&s, rows, 4)
	wait("F")
	receive()
	close(gate)
	receive()
	p.schedule(&s, rows, 1)
	wait("A")
	receive()
	p.schedule(&s, rows, 1)
	wait("E")
	receive()
	p.schedule(&s, rows, 2)
	if len(p.loading) != 0 || s.Items[3].Body != "" || s.Items[2].Body != "Preview C" {
		t.Fatal("bad filtered window")
	}
	for _, a := range s.Items {
		if a.Seen || a.Star {
			t.Fatal("changed flags")
		}
	}
	if len(s.Pending) != 0 {
		t.Fatal("queued changes")
	}
	offline = true
	p.schedule(&s, []int{3}, 0)
	if len(p.loading) != 0 {
		t.Fatal("offline activity")
	}
}
func TestPreviewIdentity(t *testing.T) {
	s := State{Items: []Article{{ID: "2", Title: "Other"}, {ID: "1", Title: "Article", Star: true, Seen: true}}}
	p := newWarmer()
	a := Article{ID: "1", Title: "Article", Body: "loaded"}
	if p.accept(&s, previewResult{article: a}) != 1 || !s.Items[1].Star || !s.Items[1].Seen {
		t.Fatal("lost flags or wrong row")
	}
	a.Title = "stale"
	if p.accept(&s, previewResult{article: a}) != -1 {
		t.Fatal("stale preview applied")
	}
}
