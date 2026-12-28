package main

import (
	"fmt"
	"strings"
)

// Keep Kitty uploads separate from the visible rows: a one-time transfer
// must not make the next otherwise identical frame look different.
type screen struct {
	width int
	rows  []strings.Builder
}

func (s *screen) at(y, x int, v string) {
	if y >= 1 && y <= len(s.rows) {
		fmt.Fprintf(&s.rows[y-1], "\033[%d;%dH%s", y, x, v)
	}
}

func (s screen) diff(prev screen, graphics string) string {
	full := s.width != prev.width || len(s.rows) != len(prev.rows)
	var out strings.Builder
	out.WriteString(graphics)
	for i := range s.rows {
		row := s.rows[i].String()
		if full || row != prev.rows[i].String() {
			fmt.Fprintf(&out, "\033[%d;1H\033[2K%s", i+1, row)
		}
	}
	return out.String()
}
