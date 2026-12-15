package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var backend, server, shared, stateFile, home, dir string
var readOnly, offline, kitty, noImages bool
var limit int

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, clean(e.Error()))
		os.Exit(1)
	}
}
func run() error {
	var add, source, importPath, exportPath string
	var feeds bool
	flag.StringVar(&importPath, "import-opml", "", "add HTTPS subscriptions without fetching")
	flag.StringVar(&exportPath, "export-opml", "", "write new OPML file")
	flag.BoolVar(&feeds, "feeds", false, "list local subscriptions")
	var serve, pub, list, once bool
	var every time.Duration
	flag.StringVar(&backend, "backend", "local", "local | netnewswire | remote | directory | freshrss")
	flag.StringVar(&server, "server", "", "SSH host alias or FreshRSS Fever endpoint")
	flag.StringVar(&shared, "data-dir", "", "trusted shared exchange directory")
	flag.StringVar(&dir, "store", "", "private device cache (never share)")
	flag.StringVar(&source, "import-swift", "", "seed empty private cache from Swift nnw directory")
	flag.StringVar(&add, "add", "", "subscribe to HTTPS RSS/Atom URL or absolute XML file")
	flag.BoolVar(&serve, "serve", false, "one Mac bridge request on stdin")
	flag.BoolVar(&pub, "publish", false, "Mac: process shared changes and export snapshot")
	flag.IntVar(&limit, "limit", 20, "new article previews per export")
	flag.DurationVar(&every, "every", 0, "repeat --publish or --sync at this interval")
	flag.BoolVar(&offline, "offline", false, "use private cache only")
	flag.BoolVar(&readOnly, "read-only", false, "do not change or replay flags")
	flag.BoolVar(&once, "sync", false, "sync and exit")
	flag.BoolVar(&list, "list", false, "print headlines and exit")
	flag.BoolVar(&kitty, "kitty", false, "render inline PNG previews in Kitty terminals")
	flag.BoolVar(&noImages, "no-images", false, "skip image display")
	flag.Parse()
	var e error
	home, e = os.UserHomeDir()
	if e != nil {
		return e
	}
	if serve || pub {
		if offline || readOnly || serve && pub {
			return errors.New("bridge modes require online read/write mode")
		}
		if serve {
			var r Request
			if e = json.NewDecoder(io.LimitReader(os.Stdin, 16<<20)).Decode(&r); e != nil {
				return e
			}
			v, e := macSync(r)
			if e != nil {
				return e
			}
			return json.NewEncoder(os.Stdout).Encode(v)
		}
		if shared == "" {
			return errors.New("specify --data-dir")
		}
		for {
			if e = publish(); e != nil {
				return e
			}
			if every <= 0 {
				return nil
			}
			time.Sleep(every)
		}
	}
	switch backend {
	case "local", "netnewswire":
	case "directory":
		if shared == "" {
			return errors.New("specify --data-dir")
		}
		shared, e = filepath.Abs(shared)
		if e != nil {
			return e
		}
	case "remote", "freshrss":
		if server == "" {
			return errors.New("specify --server")
		}
	default:
		return errors.New("unsupported backend")
	}
	origin := backend + "|" + server + "|" + shared
	if dir == "" {
		dir = filepath.Join(home, ".local/share/nnw-portable", backend+"-"+hash(origin)[:12])
	}
	f, e := lock(dir)
	if e != nil {
		return e
	}
	defer f.Close()
	stateFile = filepath.Join(dir, "state.json")
	s, e := openState(origin)
	if e != nil {
		return e
	}
	if source != "" {
		if backend == "freshrss" {
			return errors.New("cannot import NetNewsWire IDs into Fever")
		}
		if e = s.importSwift(source); e != nil {
			return e
		}
	}
	if add != "" || importPath != "" || exportPath != "" || feeds {
		if backend != "local" {
			return errors.New("feed management requires local backend")
		}
		count := 0
		for _, b := range []bool{add != "", importPath != "", exportPath != "", feeds} {
			if b {
				count++
			}
		}
		if count != 1 || source != "" {
			return errors.New("choose one subscription action")
		}
		if feeds {
			for i, u := range s.Feeds {
				fmt.Printf("%d  %s  %s\n", i+1, s.status(u), clean(u))
			}
			return nil
		}
		if exportPath != "" {
			msg, err := s.exportOPML(exportPath)
			if err == nil {
				fmt.Println(msg)
			}
			return err
		}
		if readOnly {
			return errors.New("read only")
		}
		if importPath != "" {
			msg, err := s.importOPML(importPath)
			if err != nil {
				return err
			}
			if e = save(stateFile, &s); e != nil {
				return e
			}
			fmt.Println(msg)
			return nil
		}
		if e = s.subscribe(add); e != nil {
			return e
		}
	}
	if e = save(stateFile, &s); e != nil {
		return e
	}
	for {
		err := s.refresh()
		if e = save(stateFile, &s); e != nil {
			return e
		}
		if list {
			for _, a := range s.Items {
				fmt.Printf("%s %s  %s\n", marker(a), clean(a.Source), clean(a.Title))
			}
		}
		if list || once || add != "" {
			if err != nil || every <= 0 {
				return err
			}
			time.Sleep(every)
			continue
		}
		if len(s.Items) == 0 && backend != "local" {
			if err != nil {
				return err
			}
			return errors.New("no stories yet; local: --add https://example.org/feed --sync")
		}
		note := ""
		if err != nil {
			note = "Cached: " + err.Error()
		}
		return s.ui(strings.TrimSpace(note))
	}
}
