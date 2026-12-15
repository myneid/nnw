package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func marker(a Article) string {
	m := " "
	if !a.Seen {
		m = "•"
	}
	if a.Star {
		return m + "★"
	}
	return m + " "
}
func clip(s string, n int) string {
	r := []rune(clean(s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}
func wrap(s string, n int) []string {
	var lines []string
	for _, p := range strings.Split(s, "\n") {
		line := ""
		for _, w := range strings.Fields(clean(p)) {
			if len([]rune(line+" "+w)) > n && line != "" {
				lines = append(lines, line)
				line = ""
			}
			for len([]rune(w)) > n {
				r := []rune(w)
				lines = append(lines, string(r[:n]))
				w = string(r[n:])
			}
			line = strings.TrimSpace(line + " " + w)
		}
		lines = append(lines, line)
	}
	return lines
}
func stty(args ...string) string {
	c := exec.Command("stty", args...)
	c.Stdin = os.Stdin
	b, _ := c.Output()
	return strings.TrimSpace(string(b))
}
func picture(a Article) string {
	if !kitty || noImages || a.Image == "" {
		return ""
	}
	path := filepath.Join(dir, "images", hash(a.Image)+".png")
	b, e := os.ReadFile(path)
	if e != nil {
		if offline {
			return ""
		}
		data, e := fetch(a.Image, 6<<20)
		if e != nil {
			return ""
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || cfg.Width < 2 || cfg.Height < 2 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16000000 {
			return ""
		}
		src, _, e := image.Decode(bytes.NewReader(data))
		if e != nil {
			return ""
		}
		var buf bytes.Buffer
		if png.Encode(&buf, src) != nil {
			return ""
		}
		b = buf.Bytes()
		_ = write(path, b)
	}
	data := base64.StdEncoding.EncodeToString(b)
	var out strings.Builder
	opt := "a=T,f=100,i=71234,c=34,r=9,C=1,q=2,"
	for len(data) > 0 {
		n := min(4096, len(data))
		m := 0
		if n < len(data) {
			m = 1
		}
		fmt.Fprintf(&out, "\033_G%sm=%d;%s\033\\", opt, m, data[:n])
		data = data[n:]
		opt = ""
	}
	return out.String()
}

type keyStream chan byte

func (k keyStream) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	c, ok := <-k
	if !ok {
		return 0, io.EOF
	}
	b[0] = c
	return 1, nil
}
func (s *State) ui(note string) error {
	mode := stty("-g")
	if mode == "" {
		return fmt.Errorf("terminal required; use --list")
	}
	stty("raw", "-echo")
	defer stty(mode)
	fmt.Print("\033[?1049h\033[?25l")
	defer fmt.Print("\033[?25h\033[?1049l")
	raw := bufio.NewReader(os.Stdin)
	keys := make(chan byte, 128)
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer close(keys)
		for {
			c, e := raw.ReadByte()
			if e != nil {
				return
			}
			select {
			case keys <- c:
			case <-done:
				return
			}
		}
	}()
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	var ticks <-chan time.Time
	if !offline {
		ticks = ticker.C
	}
	input := bufio.NewReader(keyStream(keys))
	pos, off, filter := 0, 0, 0
	query, feed := "", ""
	last := ""
	auto := true
	defer func() {
		if last != "" {
			fmt.Print("\033_Ga=d,d=I,i=71234,q=2\033\\")
		}
	}()
	for {
		h, w := 24, 80
		fmt.Sscan(stty("size"), &h, &w)
		h = max(h, 10)
		w = max(w, 36)
		left := min(42, w/3)
		if w < 72 {
			left = 0
		}
		var rows []int
		for i, a := range s.Items {
			if !matches(a, filter, feed, query) {
				continue
			}
			rows = append(rows, i)
		}
		pos = min(max(pos, 0), max(0, len(rows)-1))
		var buf strings.Builder
		at := func(y, x int, v string) { fmt.Fprintf(&buf, "\033[%d;%dH%s", y, x, v) }
		for row := 1; row <= h; row++ {
			at(row, 1, "\033[2K")
		}
		at(1, 1, "\033[1;36m"+clip(fmt.Sprintf("nnw • %s  %s  %d/%d  queued %d  %s", backend, []string{"All", "Unread", "Starred"}[filter], min(pos+1, len(rows)), len(rows), len(s.Pending), query), w)+"\033[0m")
		i := -1
		key := ""
		if len(s.Items) == 0 && backend == "local" {
			at(3, 3, "Welcome to nnw")
			at(5, 3, clip("F   Manage feeds", w-3))
			at(6, 3, clip("    a   Add RSS or Atom", w-3))
			at(7, 3, clip("    i   Import an OPML file", w-3))
			at(9, 3, clip("r   Refresh after adding feeds", w-3))
		} else if len(rows) == 0 {
			at(3, 2, "No matching headlines")
		}
		if len(rows) > 0 {
			i = rows[pos]
			a := &s.Items[i]
			if auto && !offline && a.Body == "" && (backend == "remote" || backend == "netnewswire") {
				fmt.Print("\033[1;1HLoading preview…")
				if v, e := exchange(Request{Device: s.Device, Preview: a, NoImages: noImages || !kitty}); e == nil && len(v.Items) == 1 && v.Items[0].key() == a.key() {
					b := v.Items[0]
					a.URL = b.URL
					a.Body = b.Body
					a.Image = b.Image
					if e = save(stateFile, s); e != nil {
						return e
					}
				} else {
					note = "Preview unavailable"
				}
			}
			if auto && !strings.Contains(a.Body, "(No article text in feed.)") && !readOnly && !a.Seen && a.Body != "" && filter != 1 {
				if e := s.change(i, "read"); e != nil {
					return e
				}
				if e := save(stateFile, s); e != nil {
					return e
				}
			}
			auto = false
			if left > 0 {
				start := max(0, pos-(h-4)/4)
				for j := start; j < len(rows) && 2*(j-start)+3 < h-1; j++ {
					b := s.Items[rows[j]]
					y := 2 + 2*(j-start)
					if j == pos {
						buf.WriteString("\033[44;97m")
					}
					at(y, 1, clip(marker(b)+" "+b.Source, left-2))
					at(y+1, 1, clip(b.Title, left-2))
					buf.WriteString("\033[0m")
				}
			}
			width := w - left - 2
			at(2, left+1, "\033[1m"+clip(a.Source, width)+"\033[0m")
			lines := wrap(a.Title+"\n\n"+first(a.Body, "No cached article text")+"\n\n"+a.URL, width)
			y := 3
			if off == 0 && kitty && !noImages && a.Image != "" && h >= 20 {
				key = a.Image
				if key != last {
					if last != "" {
						buf.WriteString("\033_Ga=d,d=I,i=71234,q=2\033\\")
					}
					pic := picture(*a)
					if pic == "" {
						key = ""
					} else {
						at(y, left+1, pic)
					}
				}
				if key != "" {
					y += 10
				}
			}
			off = min(off, max(0, len(lines)-1))
			for j := off; j < len(lines) && y < h-1; j++ {
				at(y, left+1, lines[j])
				y++
			}
		}
		if last != "" && key == "" {
			buf.WriteString("\033_Ga=d,d=I,i=71234,q=2\033\\")
		}
		last = key
		at(h-1, 1, "\033[33m"+clip(note, w)+"\033[0m")
		at(h, 1, clip("F feeds  j/k select  space/b scroll  m read  s star  f filter  Tab feed  / search  r sync  q quit", w))
		fmt.Print(buf.String())
		var ch byte
		var e error
		var ok bool
		select {
		case ch, ok = <-keys:
			if !ok {
				return nil
			}
		case <-ticks:
			ch = 'R'
		}
		if ch == 27 {
			var d byte
			select {
			case prefix := <-keys:
				if prefix == '[' {
					select {
					case d = <-keys:
					case <-time.After(60 * time.Millisecond):
					}
				}
			case <-time.After(60 * time.Millisecond):
			}
			ch = map[byte]byte{'A': 'k', 'B': 'j', 'C': ' ', 'D': 'b'}[d]
		}
		note = ""
		switch ch {
		case 'F':
			if backend != "local" {
				note = "Manage feeds on the upstream service"
				continue
			}
			if last != "" {
				fmt.Print("\033_Ga=d,d=I,i=71234,q=2\033\\")
				last = ""
			}
			note, e = s.manager(input, h, w)
			if e != nil {
				return e
			}
		case 'q', 3:
			if !offline && !readOnly && len(s.Pending) > 0 {
				if e = s.refresh(); e != nil {
					return fmt.Errorf("saved pending changes: %w", e)
				}
				return save(stateFile, s)
			}
			return nil
		case 'j', 'k':
			if ch == 'j' {
				pos++
			} else {
				pos--
			}
			off = 0
			auto = true
		case ' ':
			off += h - 6
		case 'b':
			off = max(0, off-h+6)
		case 'f':
			filter = (filter + 1) % 3
			pos = 0
			off = 0
			auto = true
		case 9:
			if feed == "" && i >= 0 {
				feed = s.Items[i].Feed
			} else {
				feed = ""
			}
			pos = 0
			off = 0
			auto = true
		case '/':
			query = ""
			for {
				fmt.Printf("\033[%d;1H\033[K/%s", h, clip(query, w-2))
				r, _, err := input.ReadRune()
				if err != nil {
					return err
				}
				if r == 13 || r == 10 || r == 27 {
					break
				}
				if r == 127 {
					if query != "" {
						q := []rune(query)
						query = string(q[:len(q)-1])
					}
				} else if r >= 32 {
					query += string(r)
				}
			}
			pos = 0
			off = 0
			auto = true
		case 'm', 's':
			if i < 0 || readOnly {
				note = "Read only"
				continue
			}
			op := "read"
			if s.Items[i].Seen {
				op = "unread"
			}
			if ch == 's' {
				op = "star"
				if s.Items[i].Star {
					op = "unstar"
				}
			}
			if e = s.change(i, op); e != nil {
				return e
			}
			if e = save(stateFile, s); e != nil {
				return e
			}
			note = "Saved • " + strconv.Itoa(len(s.Pending)) + " pending"
		case 'r', 'R':
			if offline {
				note = "Offline"
				continue
			}
			active := ""
			if i >= 0 {
				active = s.Items[i].key()
			}
			if e = s.refresh(); e != nil {
				note = e.Error()
			} else {
				note = "Synced " + time.Now().Format("15:04")
				visible := 0
				for _, a := range s.Items {
					if !matches(a, filter, feed, query) {
						continue
					}
					if a.key() == active {
						pos = visible
						break
					}
					visible++
				}
			}
			if e = save(stateFile, s); e != nil {
				return e
			}
			auto = true
		}
	}
}

func matches(a Article, filter int, feed, query string) bool {
	return !(filter == 1 && a.Seen || filter == 2 && !a.Star || feed != "" && a.Feed != feed || !strings.Contains(strings.ToLower(a.Title+" "+a.Source), strings.ToLower(query)))
}
