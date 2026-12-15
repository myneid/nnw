package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Import is intentionally one-way: Swift owns pending-v1.json and its locks.
func (s *State) importSwift(src string) error {
	if len(s.Items) > 0 || len(s.Pending) > 0 || len(s.Feeds) > 0 {
		return errors.New("import requires an empty private store")
	}
	var index struct{ Items []Article }
	if e := load(filepath.Join(src, "headlines-v1.json"), &index); e != nil {
		return e
	}
	for i := range index.Items {
		a := &index.Items[i]
		path := filepath.Join(src, hash(a.Feed+"\x00"+a.ID+"\x00"+a.Title)+".article")
		b, e := os.ReadFile(path)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return e
		}
		parts := strings.SplitN(string(b), "\n", 3)
		if len(parts) < 3 {
			continue
		}
		a.URL = parts[0]
		a.Image = parts[1]
		a.Body = plain(parts[2])
		if m := img.FindStringSubmatch(parts[2]); a.Image == "" && len(m) > 1 {
			a.Image = resolve(a.URL, m[1])
		}
		for _, key := range []string{"image:" + a.Image, "page:" + a.URL} {
			if strings.HasSuffix(key, ":") {
				continue
			}
			png, e := os.ReadFile(filepath.Join(src, hash(key)+".png"))
			if e != nil {
				continue
			}
			if a.Image == "" {
				a.Image = "cached:" + a.key()
			}
			if e = write(filepath.Join(dir, "images", hash(a.Image)+".png"), png); e != nil {
				return e
			}
			break
		}
	}
	s.Items = index.Items
	return nil
}
