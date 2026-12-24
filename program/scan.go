// SPDX-License-Identifier: GPL-3.0-only
// scan.go: finds everything Claude keeps on this PC and sorts it by kind and project.
package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Item is one thing the program shows: a file, a command folder (several files), or a folder to browse.
type Item struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Group   string    `json:"group"`
	Name    string    `json:"name"`
	Sub     string    `json:"sub,omitempty"` // a second line, e.g. the project folder
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	Mod     time.Time `json:"mod"`
	Type    string    `json:"type"`            // text, chat, bundle (folder of a few files), dir (folder to browse)
	Fixed   bool      `json:"fixed,omitempty"` // never changed by this program (plugins, Claude's own files, open chats)
	Note    string    `json:"note,omitempty"`
	Place   string    `json:"place,omitempty"`   // chats: open, archived, automatic, notInApp (chat-places.go)
	Project string    `json:"project,omitempty"` // the project folder (cwd) a chat or note belongs to
	Folder  string    `json:"-"`                 // Claude's folder for that project (projects\<name>)
	Sizing  bool      `json:"sizing,omitempty"`  // size still being counted
	ids     []string
}

type Project struct {
	Folder string `json:"folder"` // name under projects\
	Cwd    string `json:"cwd"`
	Exists bool   `json:"exists"`
	Name   string `json:"name"`
	Chats  int    `json:"chats"`
	Memory int    `json:"memory"`
	Size   int64  `json:"size"`
}

type Index struct {
	mu       sync.RWMutex
	items    map[string]*Item
	order    []*Item
	projects []*Project
	secret   int64 // bytes in secret files (counted, never shown)
	when     time.Time
	gen      int // grows with every scan, so a late size count never lands in a newer index
}

func pathID(p string) string {
	h := sha1.Sum([]byte(strings.ToLower(filepath.Clean(p))))
	return hex.EncodeToString(h[:8])
}

var textExt = map[string]bool{".md": true, ".txt": true, ".json": true, ".jsonl": true, ".js": true, ".mjs": true, ".cjs": true,
	".ts": true, ".ps1": true, ".psm1": true, ".py": true, ".sh": true, ".bat": true, ".cmd": true, ".yml": true, ".yaml": true,
	".toml": true, ".ini": true, ".cfg": true, ".conf": true, ".go": true, ".cs": true, ".html": true, ".htm": true, ".css": true,
	".xml": true, ".csv": true, ".log": true, ".svg": true, ".rb": true, ".lua": true, ".sql": true, ".env.example": true}

// isText: by extension, or by looking at the start of the file for zero bytes.
func isText(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if textExt[ext] {
		return true
	}
	if ext != "" && ext != ".local" && ext != ".lock" {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	for _, c := range buf[:n] {
		if c == 0 {
			return false
		}
	}
	return true
}

type scanner struct {
	app      *App
	env      *Env
	items    map[string]*Item
	order    []*Item
	projects map[string]*Project
	active   map[string]bool    // chat IDs open in Claude right now
	inApp    map[string]appChat // chat IDs the Claude app lists
	secret   int64
	dirs     []*Item
}

func (s *scanner) add(it *Item) *Item {
	it.ID = pathID(it.Path)
	if old, ok := s.items[it.ID]; ok {
		return old
	}
	s.items[it.ID] = it
	s.order = append(s.order, it)
	return it
}

func (s *scanner) fileItem(kind, group, path string) *Item {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || isSecret(path) {
		return nil
	}
	t := "text"
	if !isText(path) {
		t = "file"
	}
	return s.add(&Item{Kind: kind, Group: group, Name: filepath.Base(path), Path: path, Size: fi.Size(), Mod: fi.ModTime(), Type: t})
}

// bundle: a folder of a few files shown as one thing (a command / skill).
func (s *scanner) bundle(kind, group, dir string) *Item {
	var size int64
	var mod time.Time
	n := 0
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || isSecret(p) {
			return nil
		}
		if fi, e := d.Info(); e == nil {
			size += fi.Size()
			if fi.ModTime().After(mod) {
				mod = fi.ModTime()
			}
			n++
		}
		if n > 2000 {
			return fs.SkipAll
		}
		return nil
	})
	return s.add(&Item{Kind: kind, Group: group, Name: filepath.Base(dir), Path: dir, Size: size, Mod: mod, Type: "bundle"})
}

// dirItem: a folder to browse; its size is counted afterwards.
func (s *scanner) dirItem(kind, group, dir string) *Item {
	fi, err := os.Stat(dir)
	if err != nil || isSecret(dir) {
		return nil
	}
	it := s.add(&Item{Kind: kind, Group: group, Name: filepath.Base(dir), Path: dir, Mod: fi.ModTime(), Type: "dir", Fixed: true, Sizing: true})
	s.dirs = append(s.dirs, it)
	return it
}

func readDirSafe(p string) []os.DirEntry {
	e, _ := os.ReadDir(p)
	return e
}

// claudeFolderName: the name Claude Code gives its folder for a project: every sign that is not a plain letter or
// digit becomes "-" (C:\AI-Projects\My App -> C--AI-Projects-My-App).
func claudeFolderName(p string) string {
	var b strings.Builder
	for _, r := range p {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r > 0xFFFF:
			b.WriteString("--") // two signs in Claude's own counting
		default:
			b.WriteByte('-')
		}
	}
	return b.String()
}

// findProjectFolder works Claude's folder name back to the project folder on this PC. found is the folder when it
// is here; guess is the best reading of the name when it is not (the deepest folder that is here, then the rest).
func findProjectFolder(folder string) (found, guess string) {
	if len(folder) < 3 || folder[1:3] != "--" || !(folder[0] >= 'a' && folder[0] <= 'z' || folder[0] >= 'A' && folder[0] <= 'Z') {
		return "", ""
	}
	root := strings.ToUpper(folder[:1]) + `:\`
	rest := folder[3:]
	if rest == "" {
		if isDir(root) {
			return root, root
		}
		return "", root
	}
	deepest, left, depth := root, rest, 0
	var walk func(dir, rest string, d int) string
	walk = func(dir, rest string, d int) string {
		if d > 40 {
			return ""
		}
		if d > depth {
			deepest, left, depth = dir, rest, d
		}
		for _, e := range readDirSafe(dir) {
			p := filepath.Join(dir, e.Name())
			if !e.IsDir() && !(e.Type()&fs.ModeSymlink != 0 && isDir(p)) {
				continue
			}
			enc := claudeFolderName(e.Name())
			if strings.EqualFold(enc, rest) {
				return p
			}
			if len(rest) > len(enc)+1 && strings.EqualFold(rest[:len(enc)+1], enc+"-") {
				if f := walk(p, rest[len(enc)+1:], d+1); f != "" {
					return f
				}
			}
		}
		return ""
	}
	if f := walk(root, rest, 0); f != "" {
		return f, f
	}
	return "", filepath.Join(deepest, left)
}

// resolveProject finds the project folder of one of Claude's folders. Claude names its folder after the folder the
// project was started in, so that name wins over what single chats say (a chat can name a different folder).
// A project counts as gone only when no folder that belongs to it is on this PC.
func resolveProject(p *Project, seen []string) {
	defer func() { p.Name = projectName(p.Cwd, p.Folder) }()
	for _, c := range seen {
		if strings.EqualFold(claudeFolderName(c), p.Folder) && isDir(c) {
			p.Cwd, p.Exists = c, true
			return
		}
	}
	found, guess := findProjectFolder(p.Folder)
	if found != "" {
		p.Cwd, p.Exists = found, true
		return
	}
	for _, c := range seen {
		if isDir(c) {
			p.Cwd, p.Exists = c, true
			return
		}
	}
	for _, c := range seen {
		if strings.EqualFold(claudeFolderName(c), p.Folder) {
			p.Cwd = c
			return
		}
	}
	// A chat's folder whose last name ends Claude's folder name reads better than a guess.
	for _, c := range seen {
		if strings.HasSuffix(strings.ToLower(p.Folder), "-"+strings.ToLower(claudeFolderName(filepath.Base(c)))) {
			p.Cwd = c
			return
		}
	}
	switch {
	case guess != "":
		p.Cwd = guess
	case len(seen) > 0:
		p.Cwd = seen[0]
	}
}

// projectName: the project's last folder name, kept short enough to read.
func projectName(cwd, folder string) string {
	n := folder
	if cwd != "" {
		n = cwd
		if b := filepath.Base(cwd); b != "." && b != string(filepath.Separator) {
			n = b
		}
	}
	if len(n) > 40 {
		tail := n[len(n)-40:]
		if i := strings.IndexAny(tail, `-_ `); i >= 0 && i < len(tail)-1 {
			tail = tail[i+1:]
		}
		n = "…" + tail
	}
	return n
}

// activeChats: chats that Claude has open right now, from Claude's own list of running sessions.
func activeChats(env *Env) map[string]bool {
	out := map[string]bool{}
	for _, e := range readDirSafe(filepath.Join(env.Claude, "sessions")) {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		var v struct {
			Pid       int    `json:"pid"`
			SessionID string `json:"sessionId"`
		}
		if loadJSON(filepath.Join(env.Claude, "sessions", e.Name()), &v) == nil && v.SessionID != "" && processAlive(v.Pid) {
			out[strings.ToLower(v.SessionID)] = true
		}
	}
	return out
}

// readProjects: every folder under projects\, with its real folder taken from the chats inside, and its chats and memory.
func (s *scanner) readProjects(on func(string) bool) {
	pdir := filepath.Join(s.env.Claude, "projects")
	metaCache := s.app.chatMetaCache()
	seen := map[string][]string{} // project folder -> the work folders its chats name
	for _, e := range readDirSafe(pdir) {
		if !e.IsDir() {
			continue
		}
		folder := e.Name()
		p := &Project{Folder: folder}
		s.projects[folder] = p
		dir := filepath.Join(pdir, folder)
		for _, c := range readDirSafe(dir) {
			name := c.Name()
			if c.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".jsonl") {
				continue
			}
			fi, err := c.Info()
			if err != nil {
				continue
			}
			p.Chats++
			p.Size += fi.Size()
			path := filepath.Join(dir, name)
			meta := metaCache.get(path, fi)
			if meta.Cwd != "" && !contains(seen[folder], meta.Cwd) {
				seen[folder] = append(seen[folder], meta.Cwd)
			}
			if !on("chats") {
				continue
			}
			s.addChat(path, folder, fi, meta)
		}
		for _, m := range readDirSafe(filepath.Join(dir, "memory")) {
			if m.IsDir() {
				continue
			}
			p.Memory++
			if fi, err := m.Info(); err == nil {
				p.Size += fi.Size()
			}
			if on("memory") {
				if it := s.fileItem("memory", "", filepath.Join(dir, "memory", m.Name())); it != nil {
					it.Folder = folder
				}
			}
		}
	}
	for _, p := range s.projects {
		resolveProject(p, seen[p.Folder])
	}
	for _, it := range s.order {
		if p := s.projects[it.Folder]; p != nil {
			it.Group = p.Name
			it.Project = p.Cwd
			it.Sub = p.Cwd
			if !p.Exists {
				it.Note = strings.TrimSpace(it.Note + " folderGone")
			}
		}
	}
}

// addChat lists one chat, with the title and the place it has in the Claude app.
func (s *scanner) addChat(path, folder string, fi os.FileInfo, meta ChatMeta) {
	id := strings.TrimSuffix(fi.Name(), filepath.Ext(fi.Name()))
	title := meta.Title
	if t := tidyTitle(s.inApp[strings.ToLower(id)].Title); t != "" {
		title = t
	}
	if title == "" {
		title = tr("chat.noTitle")
	}
	inUse := s.active[strings.ToLower(id)] || time.Since(fi.ModTime()) < 2*time.Minute
	it := s.add(&Item{Kind: "chats", Name: title, Path: path, Size: fi.Size(), Mod: fi.ModTime(), Type: "chat", Folder: folder,
		Place: chatPlace(s.inApp, id, meta, inUse), ids: meta.IDs})
	if inUse {
		it.Fixed = true
		it.Note = "openNow"
	}
}

// scan builds a new index. Kinds switched off are not read at all.
func (a *App) scan() {
	set, _ := a.st.Get()
	env := a.env
	s := &scanner{app: a, env: env, items: map[string]*Item{}, projects: map[string]*Project{}, active: activeChats(env)}
	on := func(k string) bool { return set.Kinds[k] != accOff }

	if on("chats") {
		s.inApp = appChats(env)
	}
	s.readProjects(on)

	// Commands (skills), old-style commands, agents; plugins are shown but never changed.
	if on("skills") {
		for _, e := range readDirSafe(filepath.Join(env.Claude, "skills")) {
			if e.IsDir() {
				s.bundle("skills", "Your commands (skills)", filepath.Join(env.Claude, "skills", e.Name()))
			}
		}
		for _, sub := range []struct{ dir, group string }{{"commands", "Your slash commands"}, {"agents", "Your agents"}} {
			filepath.WalkDir(filepath.Join(env.Claude, sub.dir), func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					s.fileItem("skills", sub.group, p)
				}
				return nil
			})
		}
		s.pluginSkills(filepath.Join(env.Claude, "plugins"))
		for _, p := range s.projects {
			if !p.Exists {
				continue
			}
			for _, e := range readDirSafe(filepath.Join(p.Cwd, ".claude", "skills")) {
				if e.IsDir() {
					if it := s.bundle("skills", "Project "+p.Name, filepath.Join(p.Cwd, ".claude", "skills", e.Name())); it != nil {
						it.Project, it.Sub = p.Cwd, p.Cwd
					}
				}
			}
		}
	}

	// Project notes and settings, global and per project.
	if on("projects") {
		for _, n := range []string{"CLAUDE.md", "settings.json", "settings.local.json", "keybindings.json"} {
			s.fileItem("projects", "Global", filepath.Join(env.Claude, n))
		}
		if it := s.fileItem("projects", "Global", env.ClaudeJSON); it != nil {
			it.Fixed = true
			it.Note = "liveSettings"
		}
		filepath.WalkDir(filepath.Join(env.Claude, "hooks"), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				s.fileItem("projects", "Global hooks", p)
			}
			return nil
		})
		for _, p := range s.sortedProjects() {
			if !p.Exists {
				continue
			}
			for _, n := range []string{"CLAUDE.md", "CLAUDE.local.md", ".mcp.json"} {
				s.projectFile(p, filepath.Join(p.Cwd, n))
			}
			cd := filepath.Join(p.Cwd, ".claude")
			filepath.WalkDir(cd, func(q string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					rel, _ := filepath.Rel(cd, q)
					if strings.Count(rel, string(filepath.Separator)) >= 2 || strings.EqualFold(d.Name(), "skills") ||
						strings.EqualFold(d.Name(), "worktrees") || strings.HasPrefix(d.Name(), ".") && q != cd {
						return filepath.SkipDir
					}
					return nil
				}
				ext := strings.ToLower(filepath.Ext(q))
				if ext == ".md" || ext == ".json" || ext == ".txt" || ext == ".yml" || ext == ".yaml" {
					s.projectFile(p, q)
				}
				return nil
			})
		}
	}

	// Other files: the rest of Claude's folder, the desktop app's folder and extra folders: view only.
	if on("other") {
		covered := map[string]bool{"projects": true, "skills": true, "commands": true, "agents": true, "plugins": true, "hooks": true,
			"claude.md": true, "settings.json": true, "settings.local.json": true, "keybindings.json": true}
		for _, e := range readDirSafe(env.Claude) {
			n := strings.ToLower(e.Name())
			if covered[n] {
				continue
			}
			p := filepath.Join(env.Claude, e.Name())
			if e.IsDir() {
				s.dirItem("other", "Claude Code folder", p)
			} else if it := s.fileItem("other", "Claude Code folder", p); it != nil {
				it.Fixed = true
			}
		}
		if it := s.dirItem("other", "Claude Code folder", filepath.Join(env.Claude, "plugins")); it != nil {
			it.Name = "plugins"
		}
		for _, d := range env.DesktopData {
			for _, e := range readDirSafe(d) {
				p := filepath.Join(d, e.Name())
				if e.IsDir() {
					if it := s.dirItem("other", "Claude desktop app", p); it != nil {
						it.Note = "appFiles"
					}
				} else if it := s.fileItem("other", "Claude desktop app", p); it != nil {
					it.Fixed = true
					it.Note = "appFiles"
				}
			}
		}
		for _, d := range set.ExtraFolders {
			if isDir(d) {
				if it := s.dirItem("other", "Extra folders", d); it != nil {
					it.Name = d
				}
			}
		}
	}

	// Web memory (from the zip of Settings > Your Claude > Export memory): view only.
	if on("memory") {
		wm := filepath.Join(env.OwnData, "web-memory")
		filepath.WalkDir(wm, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if it := s.fileItem("memory", "Web memory (from zip)", p); it != nil {
					it.Fixed = true
					rel, _ := filepath.Rel(wm, p)
					it.Name = filepath.ToSlash(rel)
					it.Note = "anthropic"
				}
			}
			return nil
		})
	}

	// Secret files: counted for "space used", never listed.
	filepath.WalkDir(filepath.Join(env.Claude, "sessions"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && isSecret(p) {
			if fi, e := d.Info(); e == nil {
				s.secret += fi.Size()
			}
		}
		return nil
	})

	idx := &Index{items: s.items, order: s.order, secret: s.secret, when: time.Now()}
	for _, p := range s.sortedProjects() {
		idx.projects = append(idx.projects, p)
	}
	a.idxMu.Lock()
	if a.idx != nil {
		idx.gen = a.idx.gen + 1
	}
	a.idx = idx
	a.idxMu.Unlock()
	go a.countSizes(idx, s.dirs)
}

func (s *scanner) projectFile(p *Project, path string) {
	if it := s.fileItem("projects", "Project "+p.Name, path); it != nil {
		it.Project, it.Sub = p.Cwd, p.Cwd
		if rel, err := filepath.Rel(p.Cwd, path); err == nil {
			it.Name = filepath.ToSlash(rel)
		}
	}
}

func (s *scanner) sortedProjects() []*Project {
	var list []*Project
	for _, p := range s.projects {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	return list
}

// pluginSkills: skills that come with plugins (a folder with SKILL.md inside a "skills" folder).
func (s *scanner) pluginSkills(root string) {
	depth := strings.Count(filepath.Clean(root), string(filepath.Separator))
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if strings.Count(p, string(filepath.Separator))-depth > 9 || d.Name() == "node_modules" || d.Name() == ".git" {
			return filepath.SkipDir
		}
		// The plugin catalog (plugins\marketplaces) holds every plugin that can be installed, not the ones that are:
		// left out, so only installed plugins are listed and searched. Its size still counts under Other files.
		if filepath.Dir(p) == filepath.Clean(root) && strings.EqualFold(d.Name(), "marketplaces") {
			return filepath.SkipDir
		}
		if isFile(filepath.Join(p, "SKILL.md")) && strings.EqualFold(filepath.Base(filepath.Dir(p)), "skills") {
			rel, _ := filepath.Rel(root, p)
			parts := strings.Split(rel, string(filepath.Separator))
			plugin := parts[0]
			for i, x := range parts {
				if strings.EqualFold(x, "skills") && i > 0 {
					plugin = parts[i-1]
				}
			}
			if it := s.bundle("skills", "From plugins", p); it != nil {
				it.Fixed = true
				it.Sub = "plugin " + plugin
				it.Note = "plugin"
			}
			return filepath.SkipDir
		}
		return nil
	})
}

// countSizes adds up the folders to browse, a few at a time, after the list is shown.
func (a *App) countSizes(idx *Index, dirs []*Item) {
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, it := range dirs {
		wg.Add(1)
		sem <- struct{}{}
		go func(it *Item) {
			defer wg.Done()
			defer func() { <-sem }()
			var size int64
			filepath.WalkDir(it.Path, func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					if fi, e := d.Info(); e == nil {
						size += fi.Size()
					}
				}
				return nil
			})
			idx.mu.Lock()
			it.Size = size
			it.Sizing = false
			idx.mu.Unlock()
		}(it)
	}
	wg.Wait()
}

// chat titles are kept between scans while the file is unchanged.
type metaCache struct {
	mu sync.Mutex
	m  map[string]metaEntry
}
type metaEntry struct {
	size int64
	mod  time.Time
	meta ChatMeta
}

func (a *App) chatMetaCache() *metaCache {
	a.idxMu.Lock()
	defer a.idxMu.Unlock()
	if a.metas == nil {
		a.metas = &metaCache{m: map[string]metaEntry{}}
	}
	return a.metas
}

func (c *metaCache) get(path string, fi os.FileInfo) ChatMeta {
	c.mu.Lock()
	e, ok := c.m[path]
	c.mu.Unlock()
	if ok && e.size == fi.Size() && e.mod.Equal(fi.ModTime()) {
		return e.meta
	}
	m := readChatMeta(path)
	c.mu.Lock()
	c.m[path] = metaEntry{fi.Size(), fi.ModTime(), m}
	c.mu.Unlock()
	return m
}

// view returns the item with this program's access to it under the current settings ("" = not shown).
func (a *App) item(id string) (*Item, string) {
	a.idxMu.RLock()
	idx := a.idx
	a.idxMu.RUnlock()
	if idx == nil {
		return nil, ""
	}
	idx.mu.RLock()
	it := idx.items[id]
	idx.mu.RUnlock()
	if it == nil {
		return nil, ""
	}
	acc := a.st.Access(it.Kind)
	if acc == accOff {
		return nil, ""
	}
	if it.Fixed && acc == accManage {
		acc = accView
	}
	return it, acc
}

func (a *App) index() *Index {
	a.idxMu.RLock()
	defer a.idxMu.RUnlock()
	return a.idx
}

// jsonItem is an item as the screens get it, with its access.
type jsonItem struct {
	*Item
	Access string `json:"access"`
}

func (a *App) listItems(kind string) []jsonItem {
	idx := a.index()
	if idx == nil {
		return nil
	}
	acc := a.st.Access(kind)
	if acc == accOff {
		return []jsonItem{}
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	out := []jsonItem{}
	for _, it := range idx.order {
		if it.Kind != kind {
			continue
		}
		c := *it
		ac := acc
		if c.Fixed && ac == accManage {
			ac = accView
		}
		out = append(out, jsonItem{&c, ac})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ri, rj := placeRank(out[i].Place), placeRank(out[j].Place); ri != rj {
			return ri < rj
		} else if ri > 0 { // the other groups of chats: newest first, all projects together
			return out[i].Mod.After(out[j].Mod)
		}
		if out[i].Group != out[j].Group {
			return groupRank(out[i].Group) < groupRank(out[j].Group) ||
				groupRank(out[i].Group) == groupRank(out[j].Group) && strings.ToLower(out[i].Group) < strings.ToLower(out[j].Group)
		}
		if kind == "chats" {
			return out[i].Mod.After(out[j].Mod)
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func groupRank(g string) int {
	switch {
	case strings.HasPrefix(g, "Your") || g == "Global":
		return 0
	case g == "Global hooks" || g == "Claude Code folder":
		return 1
	case strings.HasPrefix(g, "From plugins") || g == "Claude desktop app":
		return 3
	case g == "Web memory (from zip)" || g == "Extra folders":
		return 4
	}
	return 2
}

var _ = json.Marshal
