// SPDX-License-Identifier: GPL-3.0-only
// server-changing.go: answers that save, delete and bring back safety copies (Manage mode only).
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ---- changing ----

func (a *App) apiSave(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		ID, F, Content, Mod string
	}
	if err := readBody(r, &in); err != nil {
		return nil, err
	}
	it, acc := a.item(in.ID)
	if it == nil {
		return nil, say("problem.itemGone")
	}
	if acc != accManage || (it.Type != "text" && it.Type != "bundle") {
		return nil, say("problem.viewOnly", "kind", kindName(it.Kind))
	}
	p, err := sub(it, in.F)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, say("problem.fileGone")
	}
	if strconv.FormatInt(fi.ModTime().UnixNano(), 10) != in.Mod {
		return nil, say("problem.changedMeanwhile")
	}
	if !isText(p) || fi.Size() > maxView || len(in.Content) > maxView {
		return nil, say("problem.notEditable")
	}
	if strings.EqualFold(filepath.Ext(p), ".json") {
		var v any
		if err := json.Unmarshal([]byte(in.Content), &v); err != nil {
			return nil, say("problem.badJson", "reason", err.Error())
		}
	}
	old, _ := os.ReadFile(p)
	content := in.Content
	if strings.Contains(string(old), "\r\n") && !strings.Contains(content, "\r\n") {
		content = strings.ReplaceAll(content, "\n", "\r\n") // keep Windows line ends
	}
	if string(old) == content {
		return map[string]any{"saved": false, "mod": in.Mod}, nil
	}
	if err := a.keepCopy(p); err != nil {
		return nil, say("problem.noSafetyCopy", "reason", err.Error())
	}
	if err := writeFileAtomic(p, []byte(content)); err != nil {
		return nil, err
	}
	fi, _ = os.Stat(p)
	go a.rescan()
	return map[string]any{"saved": true, "mod": strconv.FormatInt(fi.ModTime().UnixNano(), 10)}, nil
}

// pathsToDelete: a chat goes with its folder of the same name.
func pathsToDelete(it *Item) []string {
	out := []string{it.Path}
	if it.Type == "chat" {
		side := strings.TrimSuffix(it.Path, filepath.Ext(it.Path))
		if isDir(side) {
			out = append(out, side)
		}
	}
	return out
}

func (a *App) apiDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ IDs []string }
	if err := readBody(r, &in); err != nil {
		return nil, err
	}
	var paths []string
	skipped := 0
	for _, id := range in.IDs {
		it, acc := a.item(id)
		if it == nil || acc != accManage || it.Fixed {
			skipped++
			continue
		}
		paths = append(paths, pathsToDelete(it)...)
	}
	if len(paths) == 0 {
		return nil, say("problem.nothingToDelete")
	}
	if err := a.recycle(paths); err != nil {
		go a.rescan()
		return nil, err
	}
	a.rescan()
	return map[string]any{"deleted": len(in.IDs) - skipped, "skipped": skipped}, nil
}

func (a *App) apiCopies(w http.ResponseWriter, r *http.Request) (any, error) {
	it, _, err := a.getItem(r)
	if err != nil {
		return nil, err
	}
	p, err := sub(it, r.URL.Query().Get("f"))
	if err != nil {
		return nil, err
	}
	return map[string]any{"copies": a.listCopies(p)}, nil
}

func (a *App) apiCompare(w http.ResponseWriter, r *http.Request) (any, error) {
	it, _, err := a.getItem(r)
	if err != nil {
		return nil, err
	}
	p, err := sub(it, r.URL.Query().Get("f"))
	if err != nil {
		return nil, err
	}
	cp, err := a.copyPath(p, r.URL.Query().Get("c"))
	if err != nil {
		return nil, err
	}
	before, err := readLimited(cp, maxView)
	if err != nil {
		return nil, err
	}
	after, _ := readLimited(p, maxView)
	d := diffLines(string(before), string(after))
	return map[string]any{"before": string(before), "diff": d, "tooDifferent": d == nil}, nil
}

func (a *App) apiRestore(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ ID, F, C string }
	if err := readBody(r, &in); err != nil {
		return nil, err
	}
	it, acc := a.item(in.ID)
	if it == nil {
		return nil, say("problem.itemGone")
	}
	if acc != accManage || (it.Type != "text" && it.Type != "bundle") {
		return nil, say("problem.turnOnManage", "kind", kindName(it.Kind))
	}
	p, err := sub(it, in.F)
	if err != nil {
		return nil, err
	}
	cp, err := a.copyPath(p, in.C)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(cp)
	if err != nil {
		return nil, err
	}
	if err := a.keepCopy(p); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(p, b); err != nil {
		return nil, err
	}
	go a.rescan()
	return map[string]any{"restored": true}, nil
}
