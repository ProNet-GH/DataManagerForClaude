// SPDX-License-Identifier: GPL-3.0-only
// server-export-import.go: answers for export, import, web memory and Refresh.
package main

import (
	"net/http"
	"os"
	"strings"
)

// ---- export and import ----

func (a *App) apiExport(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		IDs      []string
		Readable bool
		Folder   string // a leftover: all its chats and memory
	}
	if err := readBody(r, &in); err != nil {
		return nil, err
	}
	if in.Folder != "" {
		if _, err := a.leftoverFolder(in.Folder); err != nil {
			return nil, err
		}
		idx := a.index()
		idx.mu.RLock()
		for _, it := range idx.order {
			if it.Folder == in.Folder {
				in.IDs = append(in.IDs, it.ID)
			}
		}
		idx.mu.RUnlock()
	}
	res, err := a.export(in.IDs, in.Readable)
	if err == errCancelled {
		return map[string]any{"cancelled": true}, nil
	}
	return res, err
}

func (a *App) apiReveal(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ Path string }
	if err := readBody(r, &in); err != nil {
		return nil, err
	}
	a.mu.Lock()
	ok := a.made[strings.ToLower(in.Path)]
	a.mu.Unlock()
	if !ok {
		return nil, say("problem.notFound")
	}
	reveal(in.Path)
	return map[string]any{"ok": true}, nil
}

func (a *App) apiImportOpen(w http.ResponseWriter, r *http.Request) (any, error) {
	p, err := a.receiveZip(r.Body, 32<<30)
	if err != nil {
		return nil, err
	}
	s, err := a.openImport(p)
	if err != nil {
		os.Remove(p)
		return nil, err
	}
	return s, nil
}

func (a *App) apiImportApply(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		ID    string
		Picks []ImportPick
	}
	if err := readBody(r, &in); err != nil {
		return nil, err
	}
	res, err := a.applyImport(in.ID, in.Picks)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	if a.imp != nil {
		os.Remove(a.imp.zipPath)
		a.imp = nil
	}
	a.mu.Unlock()
	a.rescan()
	return res, nil
}

func (a *App) apiWebMemory(w http.ResponseWriter, r *http.Request) (any, error) {
	if a.st.Access("memory") == accOff {
		return nil, say("problem.memoryOff")
	}
	p, err := a.receiveZip(r.Body, 1<<30)
	if err != nil {
		return nil, err
	}
	n, err := a.openWebMemory(p)
	if err != nil {
		return nil, err
	}
	a.rescan()
	return map[string]any{"files": n}, nil
}

func (a *App) apiRefresh(w http.ResponseWriter, r *http.Request) (any, error) {
	a.rescan()
	return a.apiState(w, r)
}
