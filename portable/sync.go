package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed bridge.applescript
var script string
var call = func(args ...string) ([]byte, error) {
	return runBridge(context.Background(), args...)
}

func runBridge(parent context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", append([]string{"-"}, args...)...)
	cmd.Stdin = strings.NewReader(script)
	b, e := cmd.Output()
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var exit *exec.ExitError
		if errors.As(e, &exit) && len(exit.Stderr) > 0 {
			return nil, fmt.Errorf("NetNewsWire bridge: %s", clean(strings.TrimSpace(string(exit.Stderr))))
		}
		return nil, fmt.Errorf("NetNewsWire bridge: %w", e)
	}
	return b, nil
}

func macList() ([]Article, error) {
	b, e := call("list")
	if e != nil {
		return nil, e
	}
	var root []json.RawMessage
	if json.Unmarshal(b, &root) != nil || len(root) != 2 {
		return nil, errors.New("bad account response")
	}
	var feeds [][]json.RawMessage
	if e = json.Unmarshal(root[1], &feeds); e != nil {
		return nil, e
	}
	var items []Article
	now := time.Now().Unix()
	decode := func(row []json.RawMessage, fields ...any) bool {
		if len(row) != len(fields) {
			return false
		}
		for i, p := range fields {
			if json.Unmarshal(row[i], p) != nil {
				return false
			}
		}
		return true
	}
	for _, f := range feeds {
		var feed, name string
		var rows [][]json.RawMessage
		if !decode(f, &feed, &name, &rows) {
			return nil, errors.New("bad feed row")
		}
		for _, r := range rows {
			a := Article{Feed: feed, Source: name}
			var age float64
			if !decode(r, &a.ID, &a.Title, &a.Seen, &a.Star, &age) {
				return nil, errors.New("bad story row")
			}
			a.When = now - int64(age)
			items = append(items, a)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].When > items[j].When })
	return items, nil
}
func preview(a Article, skipImages bool) (Article, error) {
	b, e := call("preview", a.Feed, a.ID, a.Title)
	if e != nil {
		return a, e
	}
	parts := strings.SplitN(string(b), "\n", 3)
	if len(parts) != 3 {
		return a, errors.New("bad preview")
	}
	a.URL = parts[0]
	a.Image = parts[1]
	a.setBody(parts[2])
	if m := img.FindStringSubmatch(parts[2]); a.Image == "" && len(m) > 1 {
		a.Image = resolve(a.URL, m[1])
	}
	if !skipImages && a.Image == "" {
		a.Image = discoverImage(a, fetch)
	}
	return a, nil
}

var deviceRE = regexp.MustCompile("^[a-f0-9]{32}$")

func applyQueue(v *Snapshot, r Request) error {
	return applyWith(v, r, call)
}
func applyWith(v *Snapshot, r Request, invoke func(...string) ([]byte, error)) error {
	if !deviceRE.MatchString(r.Device) {
		return errors.New("invalid device")
	}
	if v.Ack == nil {
		v.Ack = map[string]uint64{}
	}
	for _, c := range r.Changes {
		if c.Seq <= v.Ack[r.Device] {
			continue
		}
		if c.Seq != v.Ack[r.Device]+1 {
			return errors.New("missing change")
		}
		a := Article{Feed: c.Feed, ID: c.ID, Title: c.Title}
		if e := c.apply(&a); e != nil {
			return e
		}
		b, e := invoke(c.Op, c.Feed, c.ID, c.Title)
		if e != nil {
			return e
		}
		flags := strings.Split(strings.ToLower(strings.TrimSpace(string(b))), ":")
		i := 0
		want := a.Seen
		if c.Op == "star" || c.Op == "unstar" {
			i = 1
			want = a.Star
		}
		if len(flags) != 2 || flags[i] != fmt.Sprint(want) {
			return errors.New("unconfirmed update")
		}
		v.Ack[r.Device] = c.Seq
	}
	return nil
}
func macSync(r Request) (Snapshot, error) {
	return macExchange(r, call, true)
}
func macExchange(r Request, invoke func(...string) ([]byte, error), list bool) (Snapshot, error) {
	var v Snapshot
	if r.Preview != nil {
		a, e := preview(*r.Preview, r.NoImages)
		v.Items = []Article{a}
		return v, e
	}
	dir := filepath.Join(home, ".local/share/nnw-portable/bridge")
	f, e := lock(dir)
	if e != nil {
		return v, e
	}
	defer f.Close()
	path := filepath.Join(dir, "ack.json")
	if e = load(path, &v.Ack); e != nil && !os.IsNotExist(e) {
		return v, e
	}
	err := applyWith(&v, r, invoke)
	if e = save(path, v.Ack); e != nil {
		return v, e
	}
	if err != nil {
		return v, err
	}
	if !list {
		return v, nil
	}
	v.Items, e = macList()
	return v, e
}
func exchange(r Request) (Snapshot, error) {
	if backend == "netnewswire" {
		return macSync(r)
	}
	var v Snapshot
	if backend == "directory" {
		if !readOnly && len(r.Changes) > 0 {
			if e := save(filepath.Join(shared, "out-"+r.Device+".json"), r); e != nil {
				return v, e
			}
		}
		e := load(filepath.Join(shared, "snapshot.json"), &v)
		return v, e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	b, e := json.Marshal(r)
	if e != nil {
		return v, e
	}
	cmd := exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "--", server, "~/.local/bin/nnw-portable --serve")
	cmd.Stdin = bytes.NewReader(b)
	b, e = cmd.Output()
	if e != nil {
		return v, fmt.Errorf("SSH bridge: %w", e)
	}
	e = json.Unmarshal(b, &v)
	return v, e
}
func publish() error {
	f, e := lock(filepath.Join(home, ".local/share/nnw-portable/bridge"))
	if e != nil {
		return e
	}
	defer f.Close()
	path := filepath.Join(shared, "snapshot.json")
	var v Snapshot
	if e = load(path, &v); e != nil && !os.IsNotExist(e) {
		return e
	}
	paths, e := filepath.Glob(filepath.Join(shared, "out-*.json"))
	if e != nil {
		return e
	}
	var errs []error
	for _, p := range paths {
		var r Request
		if e = load(p, &r); e != nil {
			return e
		}
		if filepath.Base(p) != "out-"+r.Device+".json" {
			return errors.New("wrong outbox")
		}
		if e = applyQueue(&v, r); e != nil {
			errs = append(errs, e)
		}
	}
	old := map[string]Article{}
	for _, a := range v.Items {
		old[a.key()] = a
	}
	v.Items, e = macList()
	if e != nil {
		return e
	}
	n := 0
	for i, a := range v.Items {
		if b := old[a.key()]; b.Title == a.Title && b.Body != "" {
			a.URL = b.URL
			a.Image = b.Image
			a.Body = b.Body
			a.Format = b.Format
			v.Items[i] = a
			continue
		}
		if n < limit {
			n++
			if b, err := preview(a, noImages); err == nil {
				v.Items[i] = b
			} else {
				errs = append(errs, err)
				break
			}
		}
	}
	v.Generation++
	if e = save(path, v); e != nil {
		return e
	}
	return errors.Join(errs...)
}

// The UI owns all mutable state. The sync worker gets a copy of the request and hands
// back a snapshot; only the UI goroutine merges it. Without this a slow bridge froze
// the whole reader, including the unattended fifteen minute refresh.
type syncResult struct {
	flagsOnly bool
	snap      Snapshot
	err       error
}
type syncer struct {
	ready  chan syncResult
	active bool
}

func newSyncer() *syncer { return &syncer{ready: make(chan syncResult, 1)} }

// start reports whether the refresh was handed to a worker. Backends that interleave
// their own I/O with state updates are left to the caller's synchronous path.
func (p *syncer) start(s *State) bool {
	if p.active || offline || !bridgeMode() {
		return false
	}
	req := Request{Device: s.Device}
	if !readOnly {
		req.Changes = append([]Change(nil), s.Pending...)
	}
	p.active = true
	go func() {
		v, e := exchange(req)
		p.ready <- syncResult{snap: v, err: e}
	}()
	return true
}
func (p *syncer) accept(s *State, r syncResult) error {
	p.active = false
	if r.flagsOnly {
		ack := r.snap.Ack[s.Device]
		if ack > s.Seq {
			return errors.New("device history mismatch")
		}
		for len(s.Pending) > 0 && s.Pending[0].Seq <= ack {
			s.Pending = s.Pending[1:]
		}
		return r.err
	}
	if r.err != nil {
		return r.err
	}
	return s.merge(r.snap)
}
func (s *State) refresh() error {
	if offline {
		return nil
	}
	if backend == "local" {
		return s.refreshLocal()
	}
	if backend == "freshrss" {
		return s.fresh()
	}
	r := Request{Device: s.Device}
	if !readOnly {
		r.Changes = s.Pending
	}
	if backend == "netnewswire" {
		return s.syncMac(false)
	}
	v, e := exchange(r)
	if e != nil {
		return e
	}
	return s.merge(v)
}

// Bound the batch, not the whole batch's time: each bridge call has its own
// timeout. Leave later edits in the durable queue for the next tick.
func (p *syncer) flush(s *State) {
	if p.active || backend != "netnewswire" || offline || readOnly || len(s.Pending) == 0 {
		return
	}
	p.active = true
	copyState := State{Device: s.Device, Seq: s.Seq, Pending: append([]Change(nil), s.Pending[:min(8, len(s.Pending))]...), Items: append([]Article(nil), s.Items...)}
	go func() {
		v, err := copyState.macRequest(false, call)
		p.ready <- syncResult{snap: v, err: err, flagsOnly: true}
	}()
}

func (s *State) macRequest(list bool, bridge func(...string) ([]byte, error)) (Snapshot, error) {
	r := Request{Device: s.Device}
	if !readOnly {
		r.Changes = s.Pending
	}
	links := map[string]string{}
	for _, a := range s.Items {
		if strings.HasPrefix(a.URL, "https://") {
			links[a.key()+"\x00"+a.Title] = a.URL
		}
	}
	invoke := func(args ...string) ([]byte, error) {
		if args[0] == "read" {
			a := Article{Feed: args[1], ID: args[2]}
			if link := links[a.key()+"\x00"+args[3]]; link != "" {
				args = append(args, link)
			}
		}
		return bridge(args...)
	}
	return macExchange(r, invoke, list)
}
func (s *State) syncMac(quit bool) error {
	bridge := call
	if quit {
		ctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
		defer cancel()
		bridge = func(args ...string) ([]byte, error) { return runBridge(ctx, args...) }
	}
	v, err := s.macRequest(!quit, bridge)
	if quit || err != nil {
		if ack := v.Ack[s.Device]; ack <= s.Seq {
			for len(s.Pending) > 0 && s.Pending[0].Seq <= ack {
				s.Pending = s.Pending[1:]
			}
		}
		if quit && errors.Is(err, context.DeadlineExceeded) {
			return nil
		}
		return err
	}
	return s.merge(v)
}
