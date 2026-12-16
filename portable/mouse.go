package main

import (
	"fmt"
	"time"
)

const (
	mouseOn  = "\033[?1006h\033[?1000h"
	mouseOff = "\033[?1000l\033[?1006l"
)

type mouseEvent struct{ button, x, y int }

// Consume the entire SGR report, including releases, before reading more keys.
func readMouse(keys <-chan byte) (mouseEvent, bool) {
	timer := time.NewTimer(100 * time.Millisecond)
	defer timer.Stop()
	var m mouseEvent
	var data []byte
	for {
		select {
		case <-timer.C:
			return m, false
		case c, ok := <-keys:
			if !ok {
				return m, false
			}
			if c >= 0x40 && c <= 0x7e {
				if c != 'M' || len(data) > 32 {
					return m, false
				}
				n, err := fmt.Sscanf(string(data)+"!", "%d;%d;%d!", &m.button, &m.x, &m.y)
				return m, n == 3 && err == nil
			}
			if len(data) <= 32 {
				data = append(data, c)
			}
		}
	}
}

type listWindow struct{ start, step, count int }

func (l *listWindow) layout(h, total, pos int, follow bool) {
	l.step = 3
	if h >= 28 {
		l.step = 4
	}
	l.count = max(1, (h-3)/l.step)
	if follow {
		l.start = max(pos-l.count+1, min(pos, l.start))
	}
	l.start = max(0, min(l.start, total-l.count))
}

func (l *listWindow) mouse(m mouseEvent, left, w, h, total int, off *int) (int, bool) {
	if m.x < 1 || m.x > w || m.y < 1 || m.y >= h-1 || left > 0 && m.x == left+1 {
		return 0, false
	}
	switch m.button {
	case 64, 65:
		delta := 1
		if m.button == 64 {
			delta = -1
		}
		if m.x <= left {
			l.start = max(0, min(l.start+delta, total-l.count))
		} else {
			*off = max(0, *off+3*delta)
		}
	case 0:
		if m.x <= left && m.y >= 3 {
			row := (m.y - 3) / l.step
			index := l.start + row
			return index, (m.y-3)%l.step < 3 && row < l.count && index < total
		}
	}
	return 0, false
}
