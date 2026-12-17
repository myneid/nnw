package main

import (
	"strings"
	"testing"
)

func TestURLWrap(t *testing.T) {
	url := "https://example.org/a?b=1&c=2#end"
	lines, _ := articleLines(Article{Body: url, URL: url}, 12)
	if strings.Count(strings.Join(lines, ""), "↩") != 4 {
		t.Fatal(lines)
	}
	if strings.Contains(strings.Join(wrapText(strings.Repeat("x", 60), 12, true), ""), "↩") {
		t.Fatal("marked prose")
	}
}
