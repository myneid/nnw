package main

import "errors"

// The UI owns all mutable state. Workers receive copies, never live article pointers.
type previewResult struct {
	article Article
	image   bool
	err     error
}
type warmer struct {
	reformat string
	ready    chan previewResult
	loading  map[string]bool
	failed   map[string]bool
	pictures map[string]bool
}

func newWarmer() *warmer {
	return &warmer{"", make(chan previewResult, 4), map[string]bool{}, map[string]bool{}, map[string]bool{}}
}
func previewID(a Article) string { return a.key() + "\x00" + a.Title }
func bridgeMode() bool           { return backend == "netnewswire" || backend == "remote" }
func (p *warmer) schedule(s *State, rows []int, pos int) {
	if offline || !bridgeMode() || pos < 0 || pos >= len(rows) {
		return
	}
	// One speculative request; reserve a second slot for an unexpected jump.
	for _, delta := range []int{0, 1, -1, 2} {
		j := pos + delta
		if j < 0 || j >= len(rows) {
			continue
		}
		a := s.Items[rows[j]]
		if a.Body != "" && !(delta == 0 && backend == "netnewswire" && a.Format == nil && p.reformat == previewID(a)) {
			continue
		}
		k := previewID(a)
		if p.loading[k] || p.failed[k] {
			continue
		}
		if len(p.loading) >= 2 || delta != 0 && len(p.loading) > 0 {
			return
		}
		if p.reformat == k {
			p.reformat = ""
		}
		p.loading[k] = true
		req := Request{Device: s.Device, Preview: &a, NoImages: true}
		go func() {
			v, e := exchange(req)
			if e == nil {
				if len(v.Items) != 1 || previewID(v.Items[0]) != k {
					e = errors.New("preview mismatch")
				} else {
					a = v.Items[0]
				}
			}
			p.ready <- previewResult{article: a, err: e}
		}()
		return
	}
}
func (p *warmer) image(a Article) {
	k := previewID(a)
	if offline || !kitty || noImages || p.pictures[k] || len(p.pictures) >= 2 {
		return
	}
	p.pictures[k] = true
	go func() {
		if a.Image == "" && bridgeMode() {
			a.Image = discoverImage(a, fetch)
		}
		if a.Image != "" {
			picture(a, 76, 32)
		}
		p.ready <- previewResult{article: a, image: true}
	}()
}

// A refresh can reorder or replace the list during a request.
func (p *warmer) accept(s *State, r previewResult) int {
	a := r.article
	k := previewID(a)
	if r.image {
		delete(p.pictures, k)
	} else {
		delete(p.loading, k)
		if r.err != nil || a.Body == "" {
			p.failed[k] = true
		}
	}
	if r.err != nil {
		return -1
	}
	for i := range s.Items {
		b := &s.Items[i]
		if b.ID != a.ID || b.Feed != a.Feed || b.Title != a.Title {
			continue
		}
		if r.image {
			if b.URL == a.URL && b.Image == "" {
				b.Image = a.Image
			}
		} else if b.Body == "" || (b.Format == nil && a.Body != "" && a.Format != nil) {
			b.URL = a.URL
			b.Body = a.Body
			b.Format = a.Format
			if a.Image != "" {
				b.Image = a.Image
			}
		}
		return i
	}
	return -1
}

// Only one speculative download. A jump must not queue behind two neighbors.
// Don't flag speculative attempts as foreground attempts: selection can retry a miss.
func (p *warmer) nearbyPhotos(s *State, rows []int, pos int, attempted map[string]bool) {
	if offline || !kitty || noImages || !bridgeMode() || len(p.pictures) > 0 {
		return
	}
	for _, d := range []int{1, -1, 2} {
		j := pos + d
		if j < 0 || j >= len(rows) {
			continue
		}
		a := s.Items[rows[j]]
		k := previewID(a)
		if a.Body == "" || (a.Image == "" && a.URL == "") || attempted[k] || attempted["near:"+k] {
			continue
		}
		attempted["near:"+k] = true
		p.image(a)
		return
	}
}
