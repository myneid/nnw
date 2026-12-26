package main

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

const (
	reset    = "\033[0m"
	muted    = "\033[38;5;245m"
	accent   = "\033[38;5;75m"
	rule     = "\033[38;5;239m"
	strong   = "\033[1m"
	selected = "\033[48;5;26;97m"
)

func cells(r rune) int {
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Cf, r) {
		return 0
	}
	if r >= 0x1100 && (r <= 0x115f || r >= 0x2e80 && r <= 0xa4cf || r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff || r >= 0xff01 && r <= 0xff60 || r >= 0x1f300 && r <= 0x1faff || r >= 0x20000 && r <= 0x3ffff) {
		return 2
	}
	return 1
}
func span(s string) int {
	n := 0
	for _, r := range s {
		n += cells(r)
	}
	return n
}
func fit(s string, n int) string {
	s = clean(s)
	if span(s) <= n {
		return s
	}
	if n < 1 {
		return ""
	}
	return clip(s, n-1) + "…"
}
func initials(s string) string {
	var b strings.Builder
	for _, word := range strings.Fields(s) {
		for _, r := range word {
			b.WriteRune(unicode.ToUpper(r))
			break
		}
		if span(b.String()) >= 2 {
			break
		}
	}
	return clip(b.String(), 3)
}
func stamp(sec int64) string {
	if sec <= 0 {
		return ""
	}
	d := time.Unix(sec, 0)
	now := time.Now()
	if now.Year() == d.Year() && now.YearDay() == d.YearDay() {
		return d.Format("3:04 PM")
	}
	return d.Format("Jan 2")
}

type painter func(int, int, string)

func center(at painter, y, x, width int, style, text string) {
	text = fit(text, width)
	at(y, x+(width-span(text))/2, style+text+reset)
}
func (s *State) sidebar(at painter, rows []int, list listWindow, pos, left, h, filter int, feed, query string) {
	unread := 0
	for _, i := range rows {
		if !s.Items[i].Seen {
			unread++
		}
	}
	label := viewNames[filter]
	if filter == viewAll {
		label = "All Articles"
	}
	if feed != "" && len(rows) > 0 {
		label += " · " + s.Items[rows[pos]].Source
	}
	if query != "" {
		label += " · /" + query
	}
	badge := fmt.Sprintf("%d articles · %d unread", len(rows), unread)
	if filter == viewUnread {
		badge = fmt.Sprintf("%d unread", unread)
	}
	if filter == viewRead {
		badge = fmt.Sprintf("%d read", len(rows))
	}
	if filter == viewStarred {
		badge = fmt.Sprintf("%d starred", len(rows))
	}
	if offline {
		badge += " · offline"
	}
	if len(s.Pending) > 0 {
		badge += fmt.Sprintf(" · %d queued", len(s.Pending))
	}
	center(at, 1, 1, left, strong, label)
	center(at, 2, 1, left, muted, badge)
	for y := 1; y < h; y++ {
		at(y, left+1, rule+"│"+reset)
	}
	start, count, step := list.start, list.count, list.step
	for j := start; j < min(len(rows), start+count); j++ {
		a := s.Items[rows[j]]
		y := 3 + (j-start)*step
		x := 4
		if left >= 34 {
			x = 7
		}
		width := left - x
		meta, head, icon := muted, "", accent
		if !a.Seen {
			head = strong
		}
		if j == pos {
			for k := 0; k < 3; k++ {
				at(y+k, 1, selected+strings.Repeat(" ", left)+reset)
			}
			meta = selected + "\033[38;5;153m"
			icon = meta
			head = selected + strong
		}
		if !a.Seen {
			at(y, 1, icon+"●"+reset)
		}
		if x == 7 {
			center(at, y+1, 3, 3, icon, initials(a.Source))
		}
		tag := a.Source
		if a.Star {
			tag = "★ " + tag
		}
		ts := stamp(a.When)
		at(y, x, meta+fit(tag, width-span(ts)-1)+reset)
		if ts != "" {
			at(y, left-span(ts), meta+ts+reset)
		}
		lines := wrap(a.Title, width)
		for k := 0; k < min(2, len(lines)); k++ {
			v := lines[k]
			if k == 1 && len(lines) > 2 {
				v = clip(v, width-1) + "…"
			}
			at(y+1+k, x, head+v+reset)
		}
		if step == 4 {
			at(y+3, x, rule+strings.Repeat("─", width)+reset)
		}
	}
}
func articleColumn(w, left int) (int, int) {
	width := min(76, w-left-4)
	return left + 2 + (w-left-width-1)/2, width
}
func articleLines(a Article, width int) ([]string, int) {
	lines := wrap(a.Title, width)
	n := len(lines)
	source := a.Source
	if a.Star {
		source = "★ " + source
	}
	lines = append(lines, source, strings.Repeat("─", width), "")
	if a.Format != nil && a.Body != "" {
		lines = append(lines, a.Format.lines(width)...)
		return append(lines, wrapText(a.URL, width, true)...), n
	}
	for _, p := range strings.Split(first(a.Body, "No cached article text"), "\n") {
		if strings.TrimSpace(p) == "" {
			continue
		}
		lines = append(lines, wrapText(p, width, true)...)
		lines = append(lines, "")
	}
	return append(lines, wrapText(a.URL, width, true)...), n
}
