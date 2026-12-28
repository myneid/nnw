package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPartialQuitAck(t *testing.T) {
	device := strings.Repeat("a", 32)
	v := Snapshot{Ack: map[string]uint64{device: 1}}
	r := Request{Device: device, Changes: []Change{{Seq: 1, Op: "read"}, {Seq: 2, Op: "read"}, {Seq: 3, Op: "read"}}}
	n := 0
	err := applyWith(&v, r, func(...string) ([]byte, error) {
		n++
		if n == 2 {
			return nil, context.DeadlineExceeded
		}
		return []byte("true:false"), nil
	})
	if !errors.Is(err, context.DeadlineExceeded) || v.Ack[device] != 2 || n != 2 {
		t.Fatal(err, v.Ack, n)
	}
}

func TestSlowFlagBatch(t *testing.T) {
	oldHome, oldBackend, oldCall, ro, off := home, backend, call, readOnly, offline
	defer func() { home, backend, call, readOnly, offline = oldHome, oldBackend, oldCall, ro, off }()
	home, backend, readOnly, offline = t.TempDir(), "netnewswire", false, false
	s := State{Device: strings.Repeat("a", 32), Seq: 9}
	for i := uint64(1); i <= 9; i++ {
		s.Pending = append(s.Pending, Change{Seq: i, Op: "read"})
	}
	calls := 0
	call = func(args ...string) ([]byte, error) {
		if args[0] != "read" {
			return nil, errors.New("unexpected catalog reload")
		}
		calls++
		if calls == 1 {
			time.Sleep(850 * time.Millisecond)
		}
		return []byte("true:false"), nil
	}
	p := newSyncer()
	p.flush(&s)
	if !p.active {
		t.Fatal("no worker")
	}
	p.flush(&s)
	if err := p.accept(&s, <-p.ready); err != nil || calls != 8 || len(s.Pending) != 1 || s.Pending[0].Seq != 9 {
		t.Fatal(err, calls, s.Pending)
	}
	p.flush(&s)
	if err := p.accept(&s, <-p.ready); err != nil || calls != 9 || len(s.Pending) != 0 {
		t.Fatal(err, calls, s.Pending)
	}
}
