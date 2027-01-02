package main

import (
	"bufio"
	"bytes"

	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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
	s = clean(s)
	for i, r := range s {
		n -= cells(r)
		if n < 0 {
			return s[:i]
		}
	}
	return s
}
func wrap(s string, n int) []string { return wrapText(s, n, false) }

// Reserve the gutters only for URL breaks within a single word.
func wrapText(s string, n int, links bool) []string {
	n = max(2, n)
	var lines []string
	for _, p := range strings.Split(s, "\n") {
		line := ""
		used := 0
		for _, word := range strings.Fields(clean(p)) {
			size := span(word)
			if used > 0 && used+1+size > n {
				lines = append(lines, line)
				line = ""
				used = 0
			}
			link := links && (strings.Contains(word, "://") || strings.Contains(word, "www.") || strings.Contains(word, "mailto:"))
			for size > n {
				end := 0
				cols := 0
				for i, r := range word {
					if cols+cells(r) > n {
						end = i
						break
					}
					cols += cells(r)
				}
				part := word[:end]
				if link {
					part += "↩"
				}
				lines = append(lines, part)
				word = word[end:]
				size -= cols
			}
			if line != "" {
				line += " "
				used++
			}
			line += word
			used += size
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
func picture(a Article, width, capacity int) ([]byte, int, int) {
	return renderPicture(a, width, capacity, true)
}
func renderPicture(a Article, width, capacity int, download bool) ([]byte, int, int) {
	path := filepath.Join(dir, "images", hash(a.Image)+".png")
	b, e := os.ReadFile(path)
	if e != nil || a.Image == "" {
		if cached := swiftImage(a); len(cached) > 0 {
			b = cached
		} else {
			if !download || offline || a.Image == "" {
				return nil, 0, 0
			}
			data, e := fetch(a.Image, 6<<20)
			if e != nil {
				return nil, 0, 0
			}
			cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
			if e != nil || cfg.Width < 2 || cfg.Height < 2 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16000000 {
				return nil, 0, 0
			}
			src, _, e := image.Decode(bytes.NewReader(data))
			if e != nil {
				return nil, 0, 0
			}
			var buf bytes.Buffer
			if png.Encode(&buf, src) != nil {
				return nil, 0, 0
			}
			b = buf.Bytes()
			_ = write(path, b)
		}
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Height < 1 || cfg.Width < 1 {
		return nil, 0, 0
	}
	aspect := float64(cfg.Width) / float64(cfg.Height)
	rows := min(capacity, max(1, int(float64(width)/(2*aspect)+0.5)))
	cols := min(width, max(1, int(2*float64(rows)*aspect+0.5)))
	return b, cols, rows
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

func unreadPacket(n int) string {
	return terminalPacket(fmt.Sprintf("\033]7501;state=count:id=nnw-unread:app=nnw:count=%d\033\\", n))
}

func (s *State) oldestFirst(rows []int) {
	sort.SliceStable(rows, func(i, j int) bool { return s.Items[rows[i]].When < s.Items[rows[j]].When })
}

func (s *State) ui(note string) error {
	mode := stty("-g")
	if mode == "" {
		return fmt.Errorf("terminal required; use --list")
	}
	stty("raw", "-echo")
	defer stty(mode)
	fmt.Print("\033[?1049h\033[?25l", mouseOn)
	defer fmt.Print(mouseOff, "\033[?25h\033[?1049l")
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
	pos, off, filter := 0, 0, viewUnread
	var list listWindow
	follow := true
	browsing := false
	restore := ""
	lastCount := -1
	defer func() { fmt.Print(unreadPacket(0)) }()
	query, feed := "", ""
	// Keep stories opened in this Unread session navigable until the view changes.
	opened := map[string]bool{}
	visibleInView := func(a Article) bool {
		if filter == viewUnread && a.Seen && opened[previewID(a)] {
			a.Seen = false
		}
		return matches(a, filter, feed, query)
	}
	var title, photo layer
	var previous screen
	attempted := map[string]bool{}
	warm := newWarmer()
	var reader webReader
	sync := newSyncer()
	var flushTicks <-chan time.Time
	if backend == "netnewswire" && !offline && !readOnly {
		flushTimer := time.NewTicker(3 * time.Second)
		defer flushTimer.Stop()
		flushTicks = flushTimer.C
	}
	imageRows := 0
	auto := true
	defer func() { fmt.Print(title.clear(), photo.clear()) }()
	for {
		h, w := 24, 80
		fmt.Sscan(stty("size"), &h, &w)
		h = max(h, 10)
		w = max(w, 36)
		left := min(50, max(29, w/4))
		if w < 72 {
			left = 0
		}
		var rows []int
		unread := 0
		for i, a := range s.Items {
			if !a.Seen {
				unread++
			}
			if !visibleInView(a) {
				continue
			}
			rows = append(rows, i)
		}
		if filter == viewUnread {
			s.oldestFirst(rows)
		}
		if restore != "" {
			for j, index := range rows {
				if s.Items[index].key() == restore {
					pos = j
					break
				}
			}
			restore = ""
		}
		pos = min(max(pos, 0), max(0, len(rows)-1))
		list.layout(h, len(rows), pos, follow)
		var buf strings.Builder
		current := screen{w, make([]strings.Builder, h)}
		at := current.at
		if left == 0 && len(rows) > 0 {
			center(at, 1, 1, w, muted, fmt.Sprintf("%s  ·  %d / %d", viewNames[filter], pos+1, len(rows)))
		}
		i := -1
		showTitle, showImage := false, false
		if len(s.Items) == 0 && backend == "local" {
			at(3, 3, "Welcome to nnw")
			at(5, 3, clip("F   Manage feeds", w-3))
			at(6, 3, clip("    a   Add RSS or Atom", w-3))
			at(7, 3, clip("    i   Import an OPML file", w-3))
			at(9, 3, clip("r   Refresh after adding feeds", w-3))
		} else if len(rows) == 0 {
			center(at, 1, 1, w, strong, viewNames[filter]+" · 0 articles")
			center(at, 3, 1, w, muted, "No matching headlines")
			center(at, 5, 1, w, accent, "1  Show all articles")
		}
		if reader.key != "" && (len(rows) == 0 || reader.key != webKey(s.Items[rows[pos]])) {
			reader.close()
			off = 0
		}
		if len(rows) > 0 {
			i = rows[pos]
			a := &s.Items[i]
			warm.nearbyPhotos(s, rows, pos, attempted)
			warm.schedule(s, rows, pos)
			id := previewID(*a)
			waiting := !offline && bridgeMode() && a.Body == "" && !warm.failed[id]
			if auto && !strings.Contains(a.Body, "(No article text in feed.)") && !readOnly && !a.Seen && strings.TrimSpace(a.Body) != "" {
				unread--
				if filter == viewUnread {
					opened[id] = true
				}
				if e := s.change(i, "read"); e != nil {
					return e
				}
				if e := save(stateFile, s); e != nil {
					return e
				}
			}
			auto = auto && waiting
			if left > 0 {
				s.sidebar(at, rows, list, pos, left, h, filter, feed, query)
			}
			x, width := articleColumn(w, left)
			display := *a
			if waiting {
				display.Body = "Loading preview…"
			} else if warm.failed[id] && a.Body == "" {
				display.Body = "Preview unavailable · i retry"
			}
			if reader.page.Body != "" {
				display.Body, display.Format = reader.page.Body, reader.page.Format
				display.Image = first(display.Image, reader.page.Image)
				waiting = false
			}
			lines, titleN := articleLines(display, width)
			y := 2
			capacity := h - 3
			imageRows = 0
			if off == 0 && kitty && !noImages {
				if !*plainTitle && width >= 38 && capacity >= 14 {
					n := title.show(&buf, at, fmt.Sprintf("%d:%s", w, a.Title), y, x, width, func() ([]byte, int, int) { return headline(a.Title, width) })
					if n > 0 {
						showTitle = true
						lines = lines[titleN:]
						titleN = 0
						y += n
						capacity -= n
						imageRows += n
					}
				}
				if !waiting && (display.Image != "" || bridgeMode() && a.URL != "") && capacity-titleN >= 9 {
					n := photo.show(&buf, at, fmt.Sprintf("%d:%d:%d:%s:%s", w, h, y+titleN, display.Image, a.URL), y+titleN+2, x, width, func() ([]byte, int, int) { return renderPicture(display, width, capacity-titleN-5, false) })
					if n > 0 {
						showImage = true
						imageRows += n
					} else if !attempted[id] && !offline {
						warm.image(display)
						if warm.pictures[id] {
							attempted[id] = true
						}
					}
				}
			}
			maxOff := max(0, len(lines)-capacity)
			if kitty && !noImages && display.Image != "" {
				maxOff = max(1, maxOff)
			}
			off = min(off, maxOff)
			for j := off; j < len(lines) && y < h-1; j++ {
				if j == titleN+2 && showImage {
					y += photo.rows
				}
				if y >= h-1 {
					break
				}
				switch {
				case j < titleN:
					center(at, y, x, width, strong, lines[j])
				case j == titleN:
					center(at, y, x, width, accent, lines[j])
				case j == titleN+1:
					at(y, x, rule+lines[j]+reset)
				default:
					if j > 0 && strings.HasSuffix(lines[j-1], "↩") {
						at(y, x-1, "↪"+lines[j])
					} else {
						at(y, x, lines[j])
					}
				}
				y++
			}
		}
		if !showTitle {
			buf.WriteString(title.clear())
		}
		if !showImage {
			buf.WriteString(photo.clear())
		}
		status := note
		if reader.ready != nil {
			status = "Loading article… · W cancel"
		} else if reader.key != "" && status == "" {
			status = "Web article · W snippet"
		}
		at(h-1, 1, "\033[33m"+clip(status, w)+"\033[0m")
		at(h, 1, viewBar(filter, w))
		if lastCount != unread {
			fmt.Print(unreadPacket(unread))
			lastCount = unread
		}
		fmt.Print(current.diff(previous, buf.String()))
		previous = current
		var ch byte
		var e error
		var ok bool
		select {
		case result := <-reader.ready:
			reader.ready = nil
			reader.page = result.page
			if result.page.Body == "" {
				reader.close()
			} else {
				off = 0
				delete(attempted, previewID(s.Items[i]))
			}
			if result.err != nil {
				note = "Reader: " + result.err.Error() + " · W retry"
			}
			continue
		case result := <-warm.ready:
			updated := warm.accept(s, result)
			if updated >= 0 && updated == i {
				if err := save(stateFile, s); err != nil {
					return err
				}
			}
			continue
		case <-flushTicks:
			sync.flush(s)
			continue
		case result := <-sync.ready:
			if result.flagsOnly {
				if err := sync.accept(s, result); err != nil {
					note = fmt.Sprintf("Flag sync: %v • %d pending", err, len(s.Pending))
				} else {
					note = fmt.Sprintf("Saved • %d pending", len(s.Pending))
				}
				if err := save(stateFile, s); err != nil {
					return err
				}
				continue
			}
			// Keep the cursor on whatever the reader is looking at now, not when the sync began.
			active := ""
			if i >= 0 {
				active = s.Items[i].key()
			}
			if e = sync.accept(s, result); e != nil {
				note = e.Error()
			} else {
				note = "Synced " + time.Now().Format("15:04")
				if filter == viewUnread && !browsing {
					clear(opened)
					pos, off, list.start = 0, 0, 0
				} else {
					restore = active
				}
				lastCount = -1
			}
			if e = save(stateFile, s); e != nil {
				return e
			}
			auto = true
			continue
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
			if d == '<' {
				if m, valid := readMouse(keys); valid {
					if target, clicked := list.mouse(m, left, w, h, len(rows), &off); clicked {
						browsing = true
						pos, off, auto, follow = target, 0, true, false
						note = ""
					} else if m.x <= left && (m.button == 64 || m.button == 65) {
						follow = false
					}
				}
				continue
			}
			ch = map[byte]byte{'A': 'k', 'B': 'j', 'C': ' ', 'D': 'b'}[d]
		}
		note = ""
		switch ch {
		case 'W':
			if i >= 0 {
				note = reader.toggle(s.Items[i])
				off = 0
			}
		case 'i':
			fmt.Print(photo.clear())
			if i >= 0 {
				delete(attempted, previewID(s.Items[i]))
				delete(warm.failed, previewID(s.Items[i]))
				warm.reformat = previewID(s.Items[i])
			}
			off = 0
			auto = true
		case 'v':
			kitty = !kitty
			off = 0
		case 'F':
			if backend != "local" {
				note = "Manage feeds on the upstream service"
				continue
			}
			fmt.Print(title.clear(), photo.clear())
			fmt.Print(mouseOff)
			previous = screen{}
			note, e = s.manager(input, h, w)
			fmt.Print(mouseOn)
			if e != nil {
				return e
			}
		case 'q', 3:
			if !offline && !readOnly && len(s.Pending) > 0 {
				if backend == "netnewswire" {
					if sync.active { // Pending changes are already durable; avoid racing the bridge lock.
						select {
						case result := <-sync.ready:
							if result.flagsOnly {
								_ = sync.accept(s, result)
							}
						case <-time.After(800 * time.Millisecond):
							return nil
						}
					}
					err := s.syncMac(true)
					if e = save(stateFile, s); e != nil {
						return e
					}
					if err != nil {
						return fmt.Errorf("saved pending changes: %w", err)
					}
					return nil
				}
				if e = s.refresh(); e != nil {
					return fmt.Errorf("saved pending changes: %w", e)
				}
				return save(stateFile, s)
			}
			return nil
		case 'j', 'k':
			follow = ch == 'j' || filter != viewUnread
			if ch == 'j' {
				pos++
			} else {
				pos--
				if !follow {
					list.start = max(0, min(pos, max(list.start, pos-list.count+1)))
				}
			}
			browsing = pos > 0
			off = 0
			auto = true
		case ' ':
			advance := h - 6
			if imageRows > 0 {
				advance = max(1, advance-imageRows)
			}
			off += advance
		case 'b':
			off = max(0, off-h+6)
		case 'f', '1', '2', '3', '4', 'a', 'u', 'd', '*':
			follow = true
			browsing = false
			clear(opened)
			filter = chooseView(ch, filter)
			if ch == '1' || ch == 'a' {
				feed = ""
				query = ""
			}
			pos = 0
			off = 0
			auto = true
		case 9:
			follow = true
			browsing = false
			clear(opened)
			if feed == "" && i >= 0 {
				feed = s.Items[i].Feed
			} else {
				feed = ""
			}
			pos = 0
			off = 0
			auto = true
		case '/':
			follow = true
			browsing = false
			clear(opened)
			query = ""
			previous.rows[h-1].Reset()
			fmt.Print(mouseOff)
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
			fmt.Print(mouseOn)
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
			if filter == viewUnread && ch == 'm' {
				opened[previewID(s.Items[i])] = true
				auto = false
			}
			if e = s.change(i, op); e != nil {
				return e
			}
			if e = save(stateFile, s); e != nil {
				return e
			}
			if !visibleInView(s.Items[i]) {
				follow = true
				off = 0
				auto = true
			}
			note = "Saved • " + strconv.Itoa(len(s.Pending)) + " pending"
		case 'r', 'R':
			if offline {
				note = "Offline"
				continue
			}
			if sync.active {
				note = "Already syncing…"
				continue
			}
			if sync.start(s) {
				note = "Syncing…"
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
				if filter == viewUnread && !browsing {
					clear(opened)
					pos, off, list.start = 0, 0, 0
				} else {
					restore = active
				}
				lastCount = -1
			}
			if e = save(stateFile, s); e != nil {
				return e
			}
			auto = true
		}
	}
}

const (
	viewAll = iota
	viewUnread
	viewRead
	viewStarred
)

var viewNames = []string{"All", "Unread", "Read", "Starred"}

func chooseView(ch byte, current int) int {
	switch ch {
	case 'a', '1':
		return viewAll
	case 'u', '2':
		return viewUnread
	case 'd', '3':
		return viewRead
	case '*', '4':
		return viewStarred
	}
	return (current + 1) % len(viewNames)
}
func viewBar(active, w int) string {
	var b strings.Builder
	for j, name := range viewNames {
		style := muted
		if j == active {
			style = selected + strong
		}
		fmt.Fprintf(&b, "%s%d %s%s ", style, j+1, name, reset)
	}
	if w >= 44 {
		b.WriteString(muted + clip(" W web  F feeds  j/k move  m read/unread  s star  Tab feed  / search  r sync  q quit", w-34) + reset)
	}
	return b.String()
}
func matches(a Article, filter int, feed, query string) bool {
	if feed != "" && a.Feed != feed {
		return false
	}
	switch filter {
	case viewUnread:
		if a.Seen {
			return false
		}
	case viewRead:
		if !a.Seen {
			return false
		}
	case viewStarred:
		if !a.Star {
			return false
		}
	}
	return query == "" || strings.Contains(strings.ToLower(a.Title+" "+a.Source), strings.ToLower(query))
}
