package main

import (
	"encoding/xml"
	"strconv"
	"strings"
	"unicode"
)

// Cache text and style flags, never publisher-provided terminal sequences.
type fragment struct {
	Text  string
	Style uint8
}
type paragraph struct {
	Prefix string
	Major  bool
	Runs   []fragment
}
type typography []paragraph

const (
	bold uint8 = 1 << iota
	italic
	link
	heading
	code
)

func (a *Article) setBody(src string) {
	a.Body = plain(src)
	a.Format = nil
	if !strings.Contains(src, "<") {
		return
	}
	d := xml.NewDecoder(strings.NewReader(src))
	d.Strict = false
	d.AutoClose = xml.HTMLAutoClose
	d.Entity = xml.HTMLEntity
	var blocks typography
	var p paragraph
	var style uint8
	var lists []int
	var hidden string
	quote := 0
	flush := func() {
		if len(p.Runs) > 0 {
			if quote > 0 {
				p.Prefix = "│ " + p.Prefix
			}
			blocks = append(blocks, p)
			p = paragraph{}
		}
	}
	for {
		tok, err := d.Token()
		if err != nil {
			if len(strings.TrimSpace(src[d.InputOffset():])) > 0 {
				return
			}
			break
		}
		var name string
		var end bool
		switch t := tok.(type) {
		case xml.CharData:
			if hidden == "" {
				p.Runs = append(p.Runs, fragment{clean(string(t)), style})
			}
			continue
		case xml.StartElement:
			name = strings.ToLower(t.Name.Local)
		case xml.EndElement:
			name = strings.ToLower(t.Name.Local)
			end = true
		default:
			continue
		}
		if hidden != "" {
			if end && name == hidden {
				hidden = ""
			}
			continue
		}
		var bit uint8
		switch name {
		case "script", "style", "head", "template":
			if !end {
				hidden = name
			}
		case "p", "div", "br", "section", "article", "tr", "figure", "hr":
			flush()
		case "h1", "h2", "h3", "h4", "h5", "h6":
			flush()
			bit = heading
			if !end {
				p.Major = name == "h1" || name == "h2"
			}
		case "strong", "b":
			bit = bold
		case "em", "i", "cite", "figcaption":
			bit = italic
		case "a":
			bit = link
		case "code", "kbd":
			bit = code
		case "blockquote":
			flush()
			if end {
				quote = max(0, quote-1)
			} else {
				quote++
			}
		case "ul", "ol":
			flush()
			if end {
				if len(lists) > 0 {
					lists = lists[:len(lists)-1]
				}
			} else if name == "ol" {
				lists = append(lists, 1)
			} else {
				lists = append(lists, 0)
			}
		case "li":
			flush()
			if !end {
				p.Prefix = "• "
				if j := len(lists) - 1; j >= 0 && lists[j] > 0 {
					p.Prefix = strconv.Itoa(lists[j]) + ". "
					lists[j]++
				}
			}
		}
		if end {
			style &^= bit
		} else {
			style |= bit
		}
	}
	flush()
	var body []string
	for _, p := range blocks {
		var b strings.Builder
		for _, f := range p.Runs {
			b.WriteString(f.Text)
		}
		if s := strings.TrimSpace(b.String()); s != "" {
			body = append(body, s)
		}
	}
	a.Body = strings.Join(body, "\n")
	a.Format = &blocks
}
func ansi(s uint8) string {
	var v string
	if s&(bold|heading) != 0 {
		v += strong
	}
	if s&italic != 0 {
		v += "\033[3m"
	}
	if s&link != 0 {
		v += "\033[4m" + accent
	} else if s&heading != 0 {
		v += accent
	} else if s&code != 0 {
		v += "\033[36m"
	}
	return v
}
func (blocks typography) lines(width int) []string {
	var out []string
	for _, p := range blocks {
		prefix := clean(p.Prefix)
		if span(prefix) > width-2 {
			prefix = ""
		}
		n := width - span(prefix)
		var text strings.Builder
		var styles []uint8
		space := false
		for _, f := range p.Runs {
			for _, r := range clean(f.Text) {
				if unicode.IsSpace(r) {
					space = text.Len() > 0
					continue
				}
				if space {
					text.WriteByte(' ')
					styles = append(styles, 0)
					space = false
				}
				text.WriteRune(r)
				styles = append(styles, f.Style)
			}
		}
		if text.Len() == 0 {
			continue
		}
		i := 0
		original := []rune(text.String())
		for _, line := range wrapText(text.String(), n, true) {
			splitURL := strings.HasSuffix(line, "↩") && i+len([]rune(line)) <= len(original) && original[i+len([]rune(line))-1] != '↩'
			if splitURL {
				line = strings.TrimSuffix(line, "↩")
			}
			var b strings.Builder
			b.WriteString(prefix)
			prefix = strings.Repeat(" ", span(prefix))
			var active uint8
			for _, r := range line {
				if styles[i] != active {
					if active != 0 {
						b.WriteString(reset)
					}
					active = styles[i]
					b.WriteString(ansi(active))
				}
				b.WriteRune(r)
				i++
			}
			if active != 0 {
				b.WriteString(reset)
			}
			if splitURL {
				b.WriteString("↩")
				prefix = ""
			}
			out = append(out, b.String())
			if i < len(styles) && styles[i] == 0 && len(line) > 0 {
				// Wrap omits spaces between words, but not inside long words.
				if original[i] == ' ' {
					i++
				}
			}
		}
		if p.Major {
			out = append(out, rule+strings.Repeat("─", width)+reset)
		}
		if p.Prefix == "" {
			out = append(out, "")
		}
	}
	return out
}
