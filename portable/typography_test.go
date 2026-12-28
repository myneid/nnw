package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestTypography(t *testing.T) {
	var a Article
	a.setBody(`<h2>Overview</h2><p>Try <strong>bold</strong>, <em>italic</em> &amp; <a href="x">links</a>.</p><ol><li>First</li><li>Second</li></ol><blockquote>Quoted</blockquote><script>hide()</script>`)
	if a.Format == nil {
		t.Fatal(a.Body)
	}
	v := strings.Join(a.Format.lines(50), "\n")
	for _, s := range []string{strong + accent + "Overview", strong + "bold", "\033[3mitalic", "\033[4m" + accent + "links", "1. First", "2. Second", "│ Quoted"} {
		if !strings.Contains(v, s) {
			t.Fatalf("%q missing %q", v, s)
		}
	}
	if strings.Contains(v, "hide") {
		t.Fatal(v)
	}
	a.setBody("<p>before <b>" + strings.Repeat("字", 60) + "</b> after &amp; more.</p>")
	for n := 4; n < 80; n++ {
		for _, line := range a.Format.lines(n) {
			if span(regexp.MustCompile("\033\\[[0-9;]*m").ReplaceAllString(line, "")) > n {
				t.Fatal(n, line)
			}
		}
	}
}

func TestStyledURL(t *testing.T) {
	var a Article
	a.setBody("<p><strong>https://example.org/abc?xyz=3</strong></p>")
	lines := a.Format.lines(12)
	if !strings.HasSuffix(lines[0], "↩") || !strings.HasSuffix(lines[1], "↩") {
		t.Fatal(lines)
	}
}
