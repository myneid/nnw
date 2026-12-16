package main

import (
	"strings"
	"testing"
)

func TestBackgroundRedraw(t *testing.T) {
	f := screen{80, make([]strings.Builder, 24)}
	f.at(2, 3, "article")
	if got := f.diff(f, ""); got != "" {
		t.Fatal("identical frame repainted", got)
	}
	g := screen{80, make([]strings.Builder, 24)}
	g.at(2, 3, "article")
	g.at(23, 1, "status")
	if got := g.diff(f, ""); got != "\033[23;1H\033[2K\033[23;1Hstatus" {
		t.Fatalf("status update: %q", got)
	}
	if got := f.diff(g, ""); got != "\033[23;1H\033[2K" {
		t.Fatalf("stale status: %q", got)
	}
}
