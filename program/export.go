// SPDX-License-Identifier: GPL-3.0-only
// export.go: makes an export zip of the ticked items, with readable chat pages if wanted.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// An export is one zip: manifest.json (what each file is and where it belongs), files\ (the files exactly as
// Claude saved them, for import on any PC) and readable\ (chats as pages for any browser).

const exportFormat = "DataManagerForClaude-export"

type Manifest struct {
	Format        string  `json:"format"`
	FormatVersion int     `json:"formatVersion"`
	App           string  `json:"app"`
	Created       string  `json:"created"`
	Items         []MItem `json:"items"`
}

type MItem struct {
	Kind  string  `json:"kind"`
	Group string  `json:"group"`
	Name  string  `json:"name"`
	Files []MFile `json:"files"`
}

type MFile struct {
	Zip    string `json:"zip"`
	Target string `json:"target"` // {CLAUDE}/..., {HOME}/..., {PATH}/C:/..., {WEBMEMORY}/..., {DESKTOP}/...
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Mod    string `json:"mod"`
}

// target: where a file belongs, written so that it fits any PC.
func (a *App) target(p string) string {
	rel := func(base string) string {
		r, _ := filepath.Rel(base, p)
		return filepath.ToSlash(r)
	}
	switch {
	case within(a.env.Claude, p):
		return "{CLAUDE}/" + rel(a.env.Claude)
	case within(filepath.Join(a.env.OwnData, "web-memory"), p):
		return "{WEBMEMORY}/" + rel(filepath.Join(a.env.OwnData, "web-memory"))
	}
	for _, d := range a.env.DesktopData {
		if within(d, p) {
			return "{DESKTOP}/" + rel(d)
		}
	}
	if within(a.env.Home, p) {
		return "{HOME}/" + rel(a.env.Home)
	}
	return "{PATH}/" + filepath.ToSlash(filepath.Clean(p))
}

func zipNameFor(target string) string {
	t := strings.NewReplacer("{", "", "}", "", ":", "").Replace(target)
	return "files/" + t
}

// filesOf: every file an item stands for (secret files never).
func filesOf(it *Item) []string {
	var out []string
	add := func(p string) {
		if !isSecret(p) && !isAccountFile(p) && !isPrivateNote(p) {
			out = append(out, p)
		}
	}
	switch it.Type {
	case "bundle", "dir":
		filepath.WalkDir(it.Path, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				add(p)
			}
			return nil
		})
	case "chat":
		add(it.Path)
		// A chat may have a folder of the same name (helper chats, long tool results).
		side := strings.TrimSuffix(it.Path, filepath.Ext(it.Path))
		filepath.WalkDir(side, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				add(p)
			}
			return nil
		})
	default:
		add(it.Path)
	}
	return out
}

var unsafeName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

func safeFileName(s string, max int) string {
	s = strings.TrimSpace(unsafeName.ReplaceAllString(s, " "))
	s = strings.Join(strings.Fields(s), " ")
	s = strings.Trim(s, ". ")
	if len(s) > max {
		s = strings.TrimSpace(cut(s, max))
		s = strings.TrimSuffix(s, " […]")
	}
	if s == "" {
		s = "untitled"
	}
	return s
}

type ExportResult struct {
	Path  string `json:"path"`
	Files int    `json:"files"`
	Size  int64  `json:"size"`
	Chats int    `json:"chats"`
}

func (a *App) exportFolder() string {
	set, _ := a.st.Get()
	// A folder from the settings for all users is used only inside this account's own folder, so another account
	// can never send this account's chats somewhere it can read them.
	if set.ExportFolder != "" && (a.st.OwnFile() || within(a.env.Home, set.ExportFolder)) {
		return set.ExportFolder
	}
	return filepath.Join(a.env.Documents, exportsFolderName)
}

// errCancelled: the user closed the Save window without saving.
var errCancelled = errors.New("cancelled")

// lastFolderFile keeps the folder the last export was saved in, so the Save window starts there next time.
func (a *App) lastFolderFile() string { return filepath.Join(a.env.OwnData, "last-export-folder.txt") }

// exportTarget: where the zip goes. With a window, the user chooses in the Windows Save window; it starts in the
// folder used last (or the export folder).
func (a *App) exportTarget() (string, error) {
	name := "Claude data " + time.Now().Format("2006-01-02 150405") + ".zip"
	dir := a.exportFolder()
	if a.askSave == nil {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		return filepath.Join(dir, name), nil
	}
	if b, err := os.ReadFile(a.lastFolderFile()); err == nil {
		if last := strings.TrimSpace(string(b)); filepath.IsAbs(last) && isDir(last) {
			dir = last
		}
	}
	// No folder is made before the user clicks Save: the Save window starts in a folder that is already there.
	for _, d := range []string{dir, a.env.Documents, a.env.Home} {
		if isDir(d) {
			dir = d
			break
		}
	}
	if !a.saving.TryLock() {
		return "", say("problem.saveWindowOpen")
	}
	defer a.saving.Unlock()
	p, ok, err := a.askSave(dir, name)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errCancelled
	}
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) || !isDir(filepath.Dir(p)) {
		return "", say("problem.folderNotUsable")
	}
	if !strings.EqualFold(filepath.Ext(p), ".zip") {
		p += ".zip"
	}
	chosen := filepath.Dir(p)
	os.MkdirAll(a.env.OwnData, 0o700)
	os.WriteFile(a.lastFolderFile(), []byte(chosen), 0o600)
	// Now that Save is clicked: the zip goes into an exports folder in the chosen place (made if needed), unless the
	// chosen folder is one already. A zip of the same name is never overwritten.
	if !strings.EqualFold(filepath.Base(chosen), exportsFolderName) {
		chosen = filepath.Join(chosen, exportsFolderName)
		if err := os.MkdirAll(chosen, 0o700); err != nil {
			return "", say("problem.folderNotMade", "reason", err.Error())
		}
	}
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	p = filepath.Join(chosen, base+".zip")
	for n := 2; fileExists(p); n++ {
		p = filepath.Join(chosen, fmt.Sprintf("%s (%d).zip", base, n))
	}
	return p, nil
}

const exportsFolderName = "Data Manager for Claude exports"

func fileExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// export writes the chosen items to one zip, where the user chooses (or in the export folder).
func (a *App) export(ids []string, readable bool) (*ExportResult, error) {
	var items []*Item
	for _, id := range ids {
		if it, acc := a.item(id); it != nil && acc != accOff {
			items = append(items, it)
		}
	}
	if len(items) == 0 {
		return nil, say("problem.nothingChosen")
	}
	final, err := a.exportTarget()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(final)
	tmp, err := os.CreateTemp(dir, ".export-*.tmp")
	if err != nil {
		return nil, err
	}
	// Chats and memory are private: only this account may open the zip, before anything is written into it.
	if err := makePrivate(tmp.Name()); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return nil, say("problem.zipNotPrivate", "reason", err.Error())
	}
	res := &ExportResult{Path: final}
	err = func() error {
		zw := zip.NewWriter(tmp)
		man := Manifest{Format: exportFormat, FormatVersion: 1, App: "Data Manager for Claude " + version, Created: time.Now().Format(time.RFC3339)}
		seen := map[string]bool{}
		type page struct{ project, title, file, when string }
		var pages []page
		for _, it := range items {
			mi := MItem{Kind: it.Kind, Group: it.Group, Name: it.Name}
			for _, p := range filesOf(it) {
				t := a.target(p)
				zn := zipNameFor(t)
				if seen[strings.ToLower(zn)] {
					continue
				}
				seen[strings.ToLower(zn)] = true
				mf, err := addFile(zw, zn, p)
				if err == errSkip {
					continue
				}
				if err != nil {
					return fmt.Errorf("%s: %w", p, err)
				}
				mf.Target = t
				mi.Files = append(mi.Files, *mf)
				res.Files++
				res.Size += mf.Size
			}
			if len(mi.Files) > 0 {
				man.Items = append(man.Items, mi)
			}
			if readable && it.Type == "chat" {
				msgs, ids, err := readChat(it.Path)
				if err != nil {
					continue
				}
				ids = append(ids, it.ids...)
				when := it.Mod.Format("2006-01-02")
				fn := "readable/" + safeFileName(it.Group, 60) + "/" + when + " " + safeFileName(it.Name, 70) + ".html"
				for n := 2; seen[strings.ToLower(fn)]; n++ {
					fn = "readable/" + safeFileName(it.Group, 60) + "/" + when + " " + safeFileName(it.Name, 70) + fmt.Sprintf(" (%d).html", n)
				}
				seen[strings.ToLower(fn)] = true
				w, err := zw.Create(fn)
				if err != nil {
					return err
				}
				io.WriteString(w, chatHTML(it.Name, it.Group, it.Mod, msgs, ids))
				pages = append(pages, page{it.Group, it.Name, fn, when})
				res.Chats++
			}
		}
		if len(pages) > 0 {
			sort.Slice(pages, func(i, j int) bool {
				if pages[i].project != pages[j].project {
					return pages[i].project < pages[j].project
				}
				return pages[i].when > pages[j].when
			})
			var b strings.Builder
			b.WriteString(pageHead(tr("page.chats")))
			b.WriteString("<h1>" + html.EscapeString(tr("page.chats")) + "</h1><p class=meta>" +
				html.EscapeString(tr("page.exported", "date", time.Now().Format("2006-01-02"))) + "</p>")
			last := "\x00"
			for _, p := range pages {
				if p.project != last {
					if last != "\x00" {
						b.WriteString("</ul>")
					}
					b.WriteString("<h2><bdi>" + html.EscapeString(p.project) + "</bdi></h2><ul>")
					last = p.project
				}
				b.WriteString(`<li><a href="` + html.EscapeString(strings.TrimPrefix(p.file, "readable/")) + `">` + p.when + " – <bdi>" + html.EscapeString(p.title) + "</bdi></a></li>")
			}
			b.WriteString("</ul></body></html>")
			w, _ := zw.Create("readable/index.html")
			io.WriteString(w, b.String())
		}
		mb, _ := json.MarshalIndent(man, "", " ")
		w, err := zw.Create("manifest.json")
		if err != nil {
			return err
		}
		if _, err := w.Write(mb); err != nil {
			return err
		}
		w, _ = zw.Create("READ ME.txt")
		readMe := tr("page.readMe", "pages", `readable\index.html`, "files", `files\`)
		io.WriteString(w, "\uFEFF"+strings.ReplaceAll(readMe, "\n", "\r\n")+"\r\n")
		return zw.Close()
	}()
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return nil, err
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		os.Remove(tmp.Name())
		return nil, err
	}
	a.mu.Lock()
	a.made[strings.ToLower(final)] = true
	a.mu.Unlock()
	return res, nil
}

// errSkip: a file left out of the zip on purpose (a settings file that could not be read to hide its values).
var errSkip = errors.New("left out")

func addFile(zw *zip.Writer, name, path string) (*MFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var src io.Reader = f
	if isDesktopConfig(path) {
		// The desktop app's settings go into the zip with the account's numbers and any keys hidden.
		b, err := readLimited(path, maxView)
		if err != nil {
			return nil, err
		}
		shown, ok := hideAccountValues(b)
		if !ok {
			return nil, errSkip
		}
		src = strings.NewReader(shown)
	}
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: fi.ModTime()}
	w, err := zw.CreateHeader(h)
	if err != nil {
		return nil, err
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, sum), src)
	if err != nil {
		return nil, err
	}
	return &MFile{Zip: name, Size: n, SHA256: hex.EncodeToString(sum.Sum(nil)), Mod: fi.ModTime().Format(time.RFC3339)}, nil
}

func pageHead(title string) string {
	return `<!DOCTYPE html><html lang="` + languageNow() + `" dir="` + textDirection() + `"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` +
		`<title>` + html.EscapeString(title) + `</title><style>` + readableCSS + `</style></head><body>`
}

const readableCSS = `body{font:15px/1.55 "Segoe UI",system-ui,sans-serif;max-width:860px;margin:0 auto;padding:24px;color:#1d2330;background:#f6f7f9}
h1{font-size:22px;margin:0 0 4px}h2{font-size:17px;margin:26px 0 8px}.meta{color:#667;margin:0 0 20px}
.m{background:#fff;border:1px solid #e2e5ea;border-radius:10px;padding:10px 14px;margin:10px 0;white-space:pre-wrap;overflow-wrap:anywhere}
.you{background:#eaf2ff;border-color:#cfe0ff}.who{font-size:12px;color:#667;margin-bottom:4px}
.note{color:#667;font-size:13px;background:#f1f2f4}details{margin:6px 0;font-size:13px;color:#445}
details pre{direction:ltr;unicode-bidi:plaintext;white-space:pre-wrap;overflow-wrap:anywhere;background:#fff;border:1px solid #e2e5ea;border-radius:8px;padding:8px;margin:6px 0}
a{color:#2457c5}@media(prefers-color-scheme:dark){body{background:#16181d;color:#e3e6ea}.m,details pre{background:#1f232a;border-color:#30353e}
.you{background:#1d2c45;border-color:#2c4469}.note{background:#1b1e24}.meta,.who,details{color:#9aa3ad}a{color:#8fb3ff}}`

// chatHTML: a chat as a page with no scripts. Account numbers are left out.
func chatHTML(title, project string, when time.Time, msgs []Msg, ids []string) string {
	var b strings.Builder
	b.WriteString(pageHead(title))
	b.WriteString("<h1><bdi>" + html.EscapeString(scrub(title, ids)) + "</bdi></h1>")
	b.WriteString("<p class=meta><bdi>" + html.EscapeString(project) + "</bdi> · " +
		html.EscapeString(tr("page.lastChange", "date", when.Format("2006-01-02 15:04"))) + "</p>")
	for _, m := range msgs {
		switch m.Role {
		case "tool":
			b.WriteString("<details><summary>" + html.EscapeString(stepTitle(m)) + "</summary><pre>" + html.EscapeString(scrub(m.Detail, ids)) + "</pre></details>")
		case "note":
			note := m.Text
			if m.Step == "picture" {
				note = tr("chat.picture")
			}
			b.WriteString(`<div dir=auto class="m note">` + html.EscapeString(scrub(note, ids)) + "</div>")
		default:
			who := "Claude"
			cls := "m"
			if m.Role == "you" {
				who, cls = html.EscapeString(tr("chat.you")), "m you"
			}
			t := ""
			if tm, err := time.Parse(time.RFC3339, m.Time); err == nil {
				t = " · " + tm.Local().Format("2006-01-02 15:04")
			}
			b.WriteString(`<div dir=auto class="` + cls + `"><div class=who dir=` + textDirection() + `>` + who + t + "</div>" + html.EscapeString(scrub(m.Text, ids)) + "</div>")
		}
	}
	b.WriteString("</body></html>")
	return b.String()
}
