package main

import (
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
