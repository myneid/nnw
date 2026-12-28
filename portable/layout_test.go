package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestHeadlineLayout(t *testing.T) {
	for _, n := range []int{12, 24, 40, 76} {
		for _, v := range wrap("東京📚 notes "+strings.Repeat("長", 80), n) {
			if span(v) > n {
				t.Fatal(v)
			}
		}
	}
	if initials("Fast Company") != "FC" {
		t.Fatal("bad initials")
	}
	x, w := articleColumn(180, 45)
	if w != 76 || x <= 46 || x+w > 180 {
		t.Fatal(x, w)
	}
	lines, n := articleLines(Article{Title: "Title", Source: "Feed", Body: "Alpha\nBeta"}, 40)
	if n != 1 || lines[1] != "Feed" || lines[4] != "Alpha" || lines[6] != "Beta" {
		t.Fatal(lines)
	}
}
func TestListScroll(t *testing.T) {
	items := make([]Article, 40)
	rows := make([]int, 40)
	for i := range items {
		items[i] = Article{Source: "Feed", Title: fmt.Sprintf("Story %d", i)}
		rows[i] = i
	}
	s := State{Items: items}
	// left 38, height 32: stride 4, so seven stories fit and the middle slot is the fourth.
	bar := selected + strings.Repeat(" ", 38) + reset
	top := func(pos int) int {
		first := -1
		var list listWindow
		list.layout(32, len(rows), pos, true)
		s.sidebar(func(y, x int, v string) {
			if x == 1 && v == bar && (first < 0 || y < first) {
				first = y
			}
		}, rows, list, pos, 38, 32, 0, "", "")
		return first
	}
	if got := top(0); got != 3 {
		t.Fatalf("first story should stay at the top row, got %d", got)
	}
	if got := top(20); got != 15 {
		t.Fatalf("cursor should hold the middle slot (row 15), got %d", got)
	}
	if got := top(39); got != 27 {
		t.Fatalf("last story should be the bottom slot (row 27), got %d", got)
	}
}
func TestSyncerHandsOffWork(t *testing.T) {
	old := backend
	defer func() { backend = old }()
	p := newSyncer()
	backend = "netnewswire"
	p.active = true
	if p.start(&State{}) {
		t.Fatal("a second refresh must not start while one is in flight")
	}
	p.active = false
	backend = "local"
	if p.start(&State{}) {
		t.Fatal("local feeds must stay on the synchronous path")
	}
}
func TestSelection(t *testing.T) {
	s := State{Items: []Article{{Source: "Fast Company", Title: "Elizabeth Banks on why empathy is a leadership superpower"}}}
	painted := 0
	s.sidebar(func(y, x int, v string) {
		if x == 1 && v == selected+strings.Repeat(" ", 38)+reset {
			painted++
		}
	}, []int{0}, listWindow{0, 4, 7}, 0, 38, 32, 0, "", "")
	if painted != 3 {
		t.Fatalf("highlight rows: %d", painted)
	}
}
