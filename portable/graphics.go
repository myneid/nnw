package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"flag"
	"fmt"
	"image/png"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var plainTitle = flag.Bool("plain-title", false, "use text instead of a graphical headline")
var direct = flag.Bool("direct-kitty", false, "use Kitty without Unicode placements")
var mux = os.Getenv("TMUX") != ""

type layer struct {
	id         int
	key        string
	cols, rows int
}

func packet(s string) string {
	return terminalPacket("\033_G" + s + "\033\\")
}

func terminalPacket(cmd string) string {
	if mux {
		return "\033Ptmux;" + strings.ReplaceAll(cmd, "\033", "\033\033") + "\033\\"
	}
	return cmd
}
func (l *layer) clear() string {
	if l.key == "" {
		return ""
	}
	l.key = ""
	return packet(fmt.Sprintf("a=d,d=I,i=%d,q=2;", l.id))
}
func (l *layer) show(out *strings.Builder, at painter, key string, y, x, width int, load func() ([]byte, int, int)) int {
	if l.key != key {
		out.WriteString(l.clear())
		b, c, r := load()
		if len(b) == 0 || c < 1 || r < 1 || c > len(marks) || r > len(marks) {
			return 0
		}
		l.id = rand.IntN(0xfffffe) + 1
		l.key = key
		l.cols = c
		l.rows = r
		fmt.Fprintf(out, "\033[%d;%dH", y, x+(width-c)/2)
		mode := "U=1,"
		if *direct {
			mode = ""
		}
		head := fmt.Sprintf("a=T,%sf=100,i=%d,c=%d,r=%d,C=1,q=2,", mode, l.id, c, r)
		data := base64.StdEncoding.EncodeToString(b)
		for len(data) > 0 {
			n := min(4096, len(data))
			m := 0
			if n < len(data) {
				m = 1
			}
			out.WriteString(packet(fmt.Sprintf("%sm=%d;%s", head, m, data[:n])))
			head = ""
			data = data[n:]
		}
	}
	if !*direct {
		color := fmt.Sprintf("\033[38;2;%d;%d;%dm", l.id>>16, l.id>>8&255, l.id&255)
		for i := 0; i < l.rows; i++ {
			var row strings.Builder
			row.WriteString(color)
			for j := 0; j < l.cols; j++ {
				row.WriteRune(0x10eeee)
				row.WriteRune(marks[i])
				row.WriteRune(marks[j])
			}
			row.WriteString(reset)
			at(y+i, x+(width-l.cols)/2, row.String())
		}
	}
	return l.rows
}
func headline(title string, w int) ([]byte, int, int) {
	if len(title) > 2048 || title == "" {
		return nil, 0, 0
	}
	path := filepath.Join(dir, "titles", hash(fmt.Sprintf("v1:%d:%s", w, title))+".png")
	b, e := os.ReadFile(path)
	if e != nil {
		tool, e := exec.LookPath("pango-view")
		if e != nil {
			return nil, 0, 0
		}
		if os.MkdirAll(filepath.Dir(path), 0700) != nil {
			return nil, 0, 0
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, tool, "--no-display", "--pixels", "--font=Helvetica Neue Bold 52", fmt.Sprintf("--width=%d", w*20-20), "--wrap=word-char", "--align=center", "--background=transparent", "--foreground=white", "--text="+clean(title), "--output="+path)
		if cmd.Run() != nil {
			return nil, 0, 0
		}
		b, e = os.ReadFile(path)
		if e != nil {
			return nil, 0, 0
		}
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Height > 320 {
		return nil, 0, 0
	}
	return b, w, (cfg.Height + 39) / 40
}
func swiftImage(a Article) []byte {
	if backend != "netnewswire" {
		return nil
	}
	for _, key := range []string{"image:" + a.Image, "page:" + a.URL} {
		if strings.HasSuffix(key, ":") {
			continue
		}
		p := filepath.Join(home, "Library/Application Support/nnw", hash(key)+".png")
		if b, e := os.ReadFile(p); e == nil {
			return b
		}
	}
	return nil
}

var marks = []rune{0x305, 0x30d, 0x30e, 0x310, 0x312, 0x33d, 0x33e, 0x33f, 0x346, 0x34a, 0x34b, 0x34c, 0x350, 0x351, 0x352, 0x357, 0x35b, 0x363, 0x364, 0x365, 0x366, 0x367, 0x368, 0x369, 0x36a, 0x36b, 0x36c, 0x36d, 0x36e, 0x36f, 0x483, 0x484, 0x485, 0x486, 0x487, 0x592, 0x593, 0x594, 0x595, 0x597, 0x598, 0x599, 0x59c, 0x59d, 0x59e, 0x59f, 0x5a0, 0x5a1, 0x5a8, 0x5a9, 0x5ab, 0x5ac, 0x5af, 0x5c4, 0x610, 0x611, 0x612, 0x613, 0x614, 0x615, 0x616, 0x617, 0x657, 0x658, 0x659, 0x65a, 0x65b, 0x65d, 0x65e, 0x6d6, 0x6d7, 0x6d8, 0x6d9, 0x6da, 0x6db, 0x6dc, 0x6df, 0x6e0, 0x6e1, 0x6e2, 0x6e4, 0x6e7, 0x6e8, 0x6eb, 0x6ec, 0x730, 0x732, 0x733, 0x735, 0x736, 0x73a, 0x73d, 0x73f, 0x740, 0x741, 0x743, 0x745, 0x747, 0x749, 0x74a}
