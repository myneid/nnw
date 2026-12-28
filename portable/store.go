package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type Article struct {
	Format                                    *typography `json:",omitempty"`
	Feed, Source, ID, Title, URL, Image, Body string
	Seen, Star                                bool
	When                                      int64
}

func hash(s string) string    { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func (a Article) key() string { return hash(a.Feed + "\x00" + a.ID) }

type Change struct {
	Feed, ID, Title, Op string
	Seq                 uint64
}

func (c Change) key() string { return Article{Feed: c.Feed, ID: c.ID}.key() }
func (c Change) apply(a *Article) error {
	if c.key() != a.key() || a.Title != c.Title {
		return errors.New("article mismatch")
	}
	switch c.Op {
	case "read", "unread":
		a.Seen = c.Op == "read"
	case "star", "unstar":
		a.Star = c.Op == "star"
	default:
		return errors.New("invalid change")
	}
	return nil
}

type Request struct {
	Device   string
	Changes  []Change
	Preview  *Article
	NoImages bool
}
type Snapshot struct {
	Items      []Article
	Ack        map[string]uint64
	Generation uint64
}
type State struct {
	Paused          map[string]bool
	Origin, Device  string
	Feeds           []string
	Items           []Article
	Pending         []Change
	Seq, Generation uint64
}

func (s *State) change(i int, op string) error {
	a := &s.Items[i]
	c := Change{a.Feed, a.ID, a.Title, op, s.Seq + 1}
	if err := c.apply(a); err != nil {
		return err
	}
	if backend != "local" {
		s.Seq++
		s.Pending = append(s.Pending, c)
	}
	return nil
}
func (s *State) merge(v Snapshot) error {
	if v.Generation != 0 && v.Generation < s.Generation {
		return errors.New("older snapshot ignored")
	}
	ack := v.Ack[s.Device]
	if ack > s.Seq {
		return errors.New("device history mismatch")
	}
	for len(s.Pending) > 0 && s.Pending[0].Seq <= ack {
		s.Pending = s.Pending[1:]
	}
	old := map[string]Article{}
	for _, a := range s.Items {
		old[a.key()] = a
	}
	index := map[string]*Article{}
	for i := range v.Items {
		a := &v.Items[i]
		k := a.key()
		index[k] = a
		if b, ok := old[k]; ok && a.Title == b.Title && a.Body == "" {
			a.Body = b.Body
			a.Format = b.Format
			a.Image = b.Image
			a.URL = b.URL
		}
	}
	for _, c := range s.Pending {
		if a := index[c.key()]; a != nil {
			_ = c.apply(a)
		}
	}
	s.Items = v.Items
	s.Generation = v.Generation
	return nil
}
func load(path string, dst any) error {
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	return json.Unmarshal(b, dst)
}
func save(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return write(path, b)
}
func write(path string, b []byte) error {
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".writing-")
	if e != nil {
		return e
	}
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func lock(dir string) (*os.File, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, errors.New("another instance owns this store")
	}
	return f, nil
}
func openState(origin string) (State, error) {
	var s State
	e := load(stateFile, &s)
	if os.IsNotExist(e) {
		var id [16]byte
		if _, e = rand.Read(id[:]); e != nil {
			return s, e
		}
		s.Device = fmt.Sprintf("%x", id)
		s.Origin = origin
		return s, nil
	}
	if e == nil && (s.Origin != origin || strings.TrimSpace(s.Device) == "") {
		e = errors.New("wrong store for backend or device")
	}
	return s, e
}
