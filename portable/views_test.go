package main

import "testing"

func TestArticleViews(t *testing.T) {
	stories := []Article{{Seen: false}, {Seen: true}, {Star: true}, {Star: true, Seen: true}}
	for j, mask := range []int{15, 5, 10, 12} {
		if chooseView(byte('1'+j), 0) != j || chooseView('f', (j+3)%4) != j {
			t.Fatal("shortcut", j)
		}
		for i, a := range stories {
			if matches(a, j, "", "") != (mask&(1<<i) != 0) {
				t.Fatal(j, i)
			}
		}
	}
	a := Article{Star: true, Feed: "F", Title: "Example"}
	if !matches(a, viewStarred, "F", "ex") || matches(a, viewStarred, "B", "ex") || matches(a, viewStarred, "F", "other") {
		t.Fatal("scope")
	}
}
