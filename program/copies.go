// SPDX-License-Identifier: GPL-3.0-only
// copies.go: the safety copy kept before every change, the list of copies, and cleaning up old ones.
package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Before a file is changed or replaced, the old version is copied to OwnData\copies\<file id>\<time>.copy,
// with path.txt naming the file it belongs to. Copies older than the chosen number of days are removed at start.

type Copy struct {
	Name string    `json:"name"`
	Time time.Time `json:"time"`
	Size int64     `json:"size"`
}

func (a *App) copyDir(path string) string {
	return filepath.Join(a.env.OwnData, "copies", pathID(path))
}

// keepCopy saves the current content of path (if it exists) before it is changed.
func (a *App) keepCopy(path string) error {
	src, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer src.Close()
	dir := a.copyDir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "path.txt"), []byte(path), 0o600); err != nil {
		return err
	}
	name := time.Now().Format("20060102-150405.000") + ".copy"
	dst, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(dst.Name())
		return err
	}
	return dst.Close()
}

func (a *App) listCopies(path string) []Copy {
	out := []Copy{}
	for _, e := range readDirSafe(a.copyDir(path)) {
		if !strings.HasSuffix(e.Name(), ".copy") {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		t, err := time.ParseInLocation("20060102-150405.000", strings.TrimSuffix(e.Name(), ".copy"), time.Local)
		if err != nil {
			t = fi.ModTime()
		}
		out = append(out, Copy{Name: e.Name(), Time: t, Size: fi.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

// copyPath: the file of one copy; the name must be one this program made.
func (a *App) copyPath(path, name string) (string, error) {
	if name != filepath.Base(name) || !strings.HasSuffix(name, ".copy") || strings.ContainsAny(name, `\/:`) {
		return "", say("problem.copyGone")
	}
	p := filepath.Join(a.copyDir(path), name)
	if !isFile(p) {
		return "", say("problem.copyGone")
	}
	return p, nil
}

// cleanCopies removes copies older than the chosen number of days.
func (a *App) cleanCopies() {
	set, _ := a.st.Get()
	limit := time.Now().AddDate(0, 0, -set.KeepCopiesDays)
	root := filepath.Join(a.env.OwnData, "copies")
	for _, d := range readDirSafe(root) {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(root, d.Name())
		left := 0
		for _, e := range readDirSafe(dir) {
			if !strings.HasSuffix(e.Name(), ".copy") {
				continue
			}
			if fi, err := e.Info(); err == nil && fi.ModTime().Before(limit) {
				os.Remove(filepath.Join(dir, e.Name()))
			} else {
				left++
			}
		}
		if left == 0 {
			os.RemoveAll(dir)
		}
	}
}
