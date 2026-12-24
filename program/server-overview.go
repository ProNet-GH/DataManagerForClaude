// SPDX-License-Identifier: GPL-3.0-only
// server-overview.go: answers for search, the overview (space used) and leftovers.
package main

import (
	"net/http"
	"path/filepath"
	"sort"
)

// ---- search, overview, leftovers ----

func (a *App) apiSearch(w http.ResponseWriter, r *http.Request) (any, error) {
	hits, full := a.search(r.URL.Query().Get("q"))
	return map[string]any{"hits": hits, "full": full}, nil
}

func (a *App) apiOverview(w http.ResponseWriter, r *http.Request) (any, error) {
	idx := a.index()
	if idx == nil {
		return map[string]any{"ready": false}, nil
	}
	type kindSize struct {
		Kind  string `json:"kind"`
		Count int    `json:"count"`
		Size  int64  `json:"size"`
		// Others: chats that are not open, by their place. They count in Size, not in Count.
		Others map[string]int `json:"others,omitempty"`
	}
	sizes := map[string]*kindSize{}
	for _, k := range kinds {
		sizes[k] = &kindSize{Kind: k}
	}
	type big struct {
		ID    string `json:"id"`
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Group string `json:"group"`
		Size  int64  `json:"size"`
	}
	var bigs []big
	sizing := false
	idx.mu.RLock()
	for _, it := range idx.order {
		ks := sizes[it.Kind]
		if placeRank(it.Place) == 0 {
			ks.Count++
		}
		ks.Size += it.Size
		sizing = sizing || it.Sizing
		bigs = append(bigs, big{it.ID, it.Kind, it.Name, it.Group, it.Size})
	}
	sizes["chats"].Others = countPlaces(idx.order)
	projects := idx.projects
	secret := idx.secret
	idx.mu.RUnlock()
	sort.Slice(bigs, func(i, j int) bool { return bigs[i].Size > bigs[j].Size })
	if len(bigs) > 12 {
		bigs = bigs[:12]
	}
	var list []*kindSize
	for _, k := range kinds {
		if a.st.Access(k) != accOff {
			list = append(list, sizes[k])
		}
	}
	left := 0
	for _, p := range projects {
		if !p.Exists {
			left++
		}
	}
	return map[string]any{"ready": true, "kinds": list, "biggest": bigs, "sizing": sizing, "secret": secret,
		"projects": len(projects), "leftovers": left}, nil
}

func (a *App) apiLeftovers(w http.ResponseWriter, r *http.Request) (any, error) {
	idx := a.index()
	out := []*Project{}
	if idx != nil {
		for _, p := range idx.projects {
			if !p.Exists {
				c := *p
				out = append(out, &c)
			}
		}
	}
	return map[string]any{"leftovers": out, "canDelete": a.st.Access("chats") == accManage && a.st.Access("memory") == accManage}, nil
}

func (a *App) leftoverFolder(folder string) (*Project, error) {
	idx := a.index()
	if idx == nil {
		return nil, say("problem.notFound")
	}
	for _, p := range idx.projects {
		if p.Folder == folder && !p.Exists {
			return p, nil
		}
	}
	return nil, say("problem.leftoverGone")
}

func (a *App) apiLeftoversDelete(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct{ Folder string }
	if err := readBody(r, &in); err != nil {
		return nil, err
	}
	if a.st.Access("chats") != accManage || a.st.Access("memory") != accManage {
		return nil, say("problem.turnOnBoth")
	}
	p, err := a.leftoverFolder(in.Folder)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(a.env.Claude, "projects", p.Folder)
	if !within(filepath.Join(a.env.Claude, "projects"), dir) || filepath.Base(dir) != p.Folder {
		return nil, say("problem.notFound")
	}
	if err := a.recycle([]string{dir}); err != nil {
		return nil, err
	}
	a.rescan()
	return map[string]any{"deleted": true}, nil
}
