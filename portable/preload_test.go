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

func TestPhotoWindow(t *testing.T) {
	b, k, o, n, d := backend, kitty, offline, noImages, dir
	defer func() { backend, kitty, offline, noImages, dir = b, k, o, n, d }()
	backend, kitty, offline, noImages, dir = "remote", true, false, false, t.TempDir()
	a := Article{ID: "next", Body: "preview", Image: "fixture"}
	if err := write(dir+"/images/"+hash(a.Image)+".png", []byte("cached")); err != nil {
		t.Fatal(err)
	}
	s := State{Items: []Article{{ID: "active"}, {ID: "hidden"}, a}}
	p := newWarmer()
	attempted := map[string]bool{}
	p.nearbyPhotos(&s, []int{0, 2}, 0, attempted)
	r := <-p.ready
	if !r.image || r.article.ID != "next" || len(p.pictures) != 1 {
		t.Fatal(r)
	}
	p.accept(&s, r)
	p.nearbyPhotos(&s, []int{0, 2}, 0, attempted)
	if len(p.pictures) != 0 || s.Items[2].Seen || len(s.Pending) != 0 || attempted[previewID(a)] {
		t.Fatal("unexpected retry, read or blocked foreground")
	}
}

func TestFlushDuringNavigation(t *testing.T) {
	s := State{Device: "mac", Seq: 2, Items: []Article{{ID: "current"}}, Pending: []Change{{Seq: 1}, {Seq: 2}}}
	p := newSyncer()
	p.active = true
	err := p.accept(&s, syncResult{flagsOnly: true, snap: Snapshot{Ack: map[string]uint64{"mac": 1}}})
	if err != nil || p.active || len(s.Pending) != 1 || s.Pending[0].Seq != 2 || len(s.Items) != 1 {
		t.Fatal(err, s)
	}
}
