// SPDX-License-Identifier: GPL-3.0-only
// server.go: the local web server: 127.0.0.1 only, the secret key, safety checks, state and settings.
package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed screens
var webFiles embed.FS

type App struct {
	env     *Env
	st      *SettingsStore
	idxMu   sync.RWMutex
	idx     *Index
	metas   *metaCache
	mu      sync.Mutex
	made    map[string]bool // export zips made in this run (the only files "show in folder" may point at)
	imp     *importSession
	chats   map[string]chatEntry
	token   string
	port    int
	recycle func([]string) error
	scans   atomic.Int32 // scans running
	ping    atomic.Int64 // last sign of life from the window (unix ms)
	bye     atomic.Int64 // the window said goodbye (unix ms)
	// askSave asks where to save an export (the Windows Save window). Not set in tests: exports then go to the
	// export folder.
	askSave func(dir, name string) (string, bool, error)
	saving  sync.Mutex // one Save window at a time
}

type chatEntry struct {
	mod  time.Time
	size int64
	msgs []Msg
	ids  []string
	used time.Time
}

func newApp(env *Env) *App {
	desktopRoots = append([]string{}, env.DesktopData...)
	return &App{env: env, st: newSettingsStore(env), made: map[string]bool{}, chats: map[string]chatEntry{},
		token: randomID() + randomID(), recycle: recycle}
}

// chatMsgs reads a chat, keeping the last few read in memory.
func (a *App) chatMsgs(it *Item) ([]Msg, error) {
	fi, err := os.Stat(it.Path)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	e, ok := a.chats[it.Path]
	a.mu.Unlock()
	if ok && e.mod.Equal(fi.ModTime()) && e.size == fi.Size() {
		return e.msgs, nil
	}
	msgs, ids, err := readChat(it.Path)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.chats[it.Path] = chatEntry{fi.ModTime(), fi.Size(), msgs, ids, time.Now()}
	for len(a.chats) > 4 {
		var oldest string
		var t time.Time
		for k, v := range a.chats {
			if oldest == "" || v.used.Before(t) {
				oldest, t = k, v.used
			}
		}
		delete(a.chats, oldest)
	}
	a.mu.Unlock()
	return msgs, nil
}

func (a *App) rescan() {
	a.scans.Add(1)
	defer a.scans.Add(-1)
	a.scan()
}

// ---- web server: only 127.0.0.1, only with this run's secret key ----

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(webFiles, "screens")
	static := http.FileServer(http.FS(web))
	mux.Handle("/", static)
	api := map[string]func(http.ResponseWriter, *http.Request) (any, error){
		"GET /api/state":             a.apiState,
		"GET /api/texts":             a.apiTexts,
		"POST /api/settings":         a.apiSettings,
		"GET /api/items":             a.apiItems,
		"GET /api/item":              a.apiItem,
		"GET /api/file":              a.apiFile,
		"GET /api/dir":               a.apiDir,
		"GET /api/chat":              a.apiChat,
		"POST /api/save":             a.apiSave,
		"POST /api/delete":           a.apiDelete,
		"GET /api/copies":            a.apiCopies,
		"GET /api/compare":           a.apiCompare,
		"POST /api/restore":          a.apiRestore,
		"GET /api/search":            a.apiSearch,
		"GET /api/overview":          a.apiOverview,
		"GET /api/leftovers":         a.apiLeftovers,
		"POST /api/leftovers/delete": a.apiLeftoversDelete,
		"POST /api/export":           a.apiExport,
		"POST /api/reveal":           a.apiReveal,
		"POST /api/import/open":      a.apiImportOpen,
		"POST /api/import/apply":     a.apiImportApply,
		"POST /api/webmemory":        a.apiWebMemory,
		"POST /api/refresh":          a.apiRefresh,
		"POST /api/ping":             a.apiPing,
		"POST /api/bye":              a.apiBye,
	}
	for pattern, fn := range api {
		fn := fn
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			v, err := fn(w, r)
			if v == nil && err == nil {
				return // already answered
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(v)
		})
	}
	return a.guard(mux)
}

// guard lets in only this PC's own address, only with the key, and only requests from the program's own pages.
func (a *App) guard(next http.Handler) http.Handler {
	origin := fmt.Sprintf("http://127.0.0.1:%d", a.port)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Frame-Options", "DENY")
		if r.Host != fmt.Sprintf("127.0.0.1:%d", a.port) {
			http.Error(w, "wrong address", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" && r.URL.Path == "/" && r.Method == http.MethodGet {
			if subtle.ConstantTimeCompare([]byte(t), []byte(a.token)) == 1 {
				http.SetCookie(w, &http.Cookie{Name: "dmc", Value: a.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
		c, err := r.Cookie("dmc")
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(a.token)) != 1 {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, "<!DOCTYPE html><title>Data Manager for Claude</title><p>"+
				html.EscapeString(tr("start.useStartMenu"))+"</p>")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" && o != origin {
				http.Error(w, "not allowed", http.StatusForbidden)
				return
			}
			if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" {
				http.Error(w, "not allowed", http.StatusForbidden)
				return
			}
			ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			switch {
			case r.URL.Path == "/api/bye":
			case r.URL.Path == "/api/import/open" || r.URL.Path == "/api/webmemory":
				if ct != "application/zip" && ct != "application/x-zip-compressed" && ct != "application/octet-stream" {
					http.Error(w, "not allowed", http.StatusUnsupportedMediaType)
					return
				}
			default:
				if ct != "application/json" {
					http.Error(w, "not allowed", http.StatusUnsupportedMediaType)
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
			}
		}
		a.ping.Store(time.Now().UnixMilli())
		next.ServeHTTP(w, r)
	})
}

func readBody(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return say("problem.notFound")
	}
	return nil
}

func relName(base, p string) string {
	r, err := filepath.Rel(base, p)
	if err != nil {
		return filepath.Base(p)
	}
	return filepath.ToSlash(r)
}

// ---- state and settings ----

func (a *App) apiState(w http.ResponseWriter, r *http.Request) (any, error) {
	set, where := a.st.Get()
	counts := map[string]int{}
	idx := a.index()
	ready := idx != nil
	if idx != nil {
		idx.mu.RLock()
		for _, it := range idx.order {
			if placeRank(it.Place) == 0 { // of the chats, only the open ones
				counts[it.Kind]++
			}
		}
		idx.mu.RUnlock()
	}
	return map[string]any{
		"version": version, "settings": set, "where": where, "sharedWritable": a.st.SharedWritable(),
		"sharedFile": a.env.SharedSettings, "userFile": a.env.UserSettings,
		"counts": counts, "ready": ready, "scanning": a.scans.Load() > 0,
		"exportFolder": a.exportFolder(), "claudeFolder": a.env.Claude, "desktopFolders": a.env.DesktopData,
	}, nil
}

func (a *App) apiSettings(w http.ResponseWriter, r *http.Request) (any, error) {
	var in struct {
		Settings Settings `json:"settings"`
		Where    string   `json:"where"`
	}
	if err := readBody(r, &in); err != nil {
		return nil, err
	}
	for _, f := range in.Settings.ExtraFolders {
		if f != "" && !isDir(f) {
			return nil, say("problem.folderNotFound", "folder", f)
		}
	}
	if in.Settings.ExportFolder != "" && !filepath.IsAbs(in.Settings.ExportFolder) {
		return nil, say("problem.exportFolderPath", `example`, `C:\Users\Me\Documents`)
	}
	if in.Settings.ExportFolder != "" && in.Where == "all" && !within(a.env.Home, in.Settings.ExportFolder) {
		return nil, say("problem.exportFolderShared", "folder", a.env.Home)
	}
	if err := a.st.Save(in.Settings, in.Where); err != nil {
		return nil, err
	}
	a.rescan()
	return a.apiState(w, r)
}

// ---- the window's signs of life: the program stops when its window is closed ----

func (a *App) apiPing(w http.ResponseWriter, r *http.Request) (any, error) {
	a.bye.Store(0)
	return map[string]any{"ok": true}, nil
}

func (a *App) apiBye(w http.ResponseWriter, r *http.Request) (any, error) {
	a.bye.Store(time.Now().UnixMilli())
	w.WriteHeader(http.StatusNoContent)
	return nil, nil
}
