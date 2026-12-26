package main

import (
	"context"
	"errors"
	"strings"
	"testing"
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
