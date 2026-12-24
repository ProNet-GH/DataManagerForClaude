// SPDX-License-Identifier: GPL-3.0-only
// import.go: opens an export zip, shows what it holds, and puts the ticked files back in place.
package main

import (
	"archive/zip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Import reads an export zip, shows what is in it and where each file would go, and writes only what the user ticks.
// The zip is not trusted: every place is worked out again here, and only places the program may manage are allowed.

type ImportEntry struct {
	I      int    `json:"i"`
	Kind   string `json:"kind"`
	Name   string `json:"name"` // the item it belongs to
	File   string `json:"file"` // where it goes on this PC
	Size   int64  `json:"size"`
	Status string `json:"status"` // new, same, changed, blocked
	Why    string `json:"why,omitempty"`
	Risky  bool   `json:"risky,omitempty"` // can make Claude run programs: never ticked for the user
	// Compare: for a file that can't be imported yet (Manage is off), how it compares with the one here: new, same
	// or changed.
	Compare string `json:"compare,omitempty"`
	zip     string
	sha     string
}

type importSession struct {
	ID      string        `json:"id"`
	Created string        `json:"created"`
	App     string        `json:"app"`
	Entries []ImportEntry `json:"entries"`
	zipPath string
}

const (
	maxImportFiles    = 200000
	maxManifestSize   = 64 << 20
	maxImportFileSize = 4 << 30
)

func randomID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// receiveZip stores an uploaded zip in the program's own folder.
func (a *App) receiveZip(r io.Reader, limit int64) (string, error) {
	dir := filepath.Join(a.env.OwnData, "incoming")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "zip-*.zip")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(r, limit+1))
	f.Close()
	if err == nil && n > limit {
		err = say("zip.tooBig")
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// kindOfTarget: which kind a place belongs to, judged from the place only.
func (a *App) kindOfTarget(p string) string {
	if within(a.env.Claude, p) {
		rel, _ := filepath.Rel(a.env.Claude, p)
		parts := strings.Split(strings.ToLower(filepath.ToSlash(rel)), "/")
		switch {
		case len(parts) >= 2 && (parts[0] == "skills" || parts[0] == "commands" || parts[0] == "agents"):
			return "skills"
		case len(parts) == 4 && parts[0] == "projects" && parts[2] == "memory":
			return "memory"
		case len(parts) == 3 && parts[0] == "projects" && strings.HasSuffix(parts[2], ".jsonl"):
			return "chats"
		case len(parts) >= 4 && parts[0] == "projects" && parts[2] != "memory":
			return "chats" // the folder that goes with a chat
		case len(parts) == 1 && (parts[0] == "claude.md" || parts[0] == "settings.json" || parts[0] == "settings.local.json" || parts[0] == "keybindings.json"):
			return "projects"
		case len(parts) >= 2 && parts[0] == "hooks":
			return "projects"
		}
		return "other"
	}
	low := strings.ToLower(filepath.ToSlash(p))
	if strings.Contains(low, "/.claude/skills/") {
		return "skills"
	}
	base := strings.ToLower(filepath.Base(p))
	if base == "claude.md" || base == "claude.local.md" || base == ".mcp.json" || strings.Contains(low, "/.claude/") {
		return "projects"
	}
	return "other"
}

var scriptExt = map[string]bool{".ps1": true, ".psm1": true, ".py": true, ".sh": true, ".bat": true, ".cmd": true, ".js": true,
	".mjs": true, ".cjs": true, ".ts": true, ".exe": true, ".dll": true, ".vbs": true, ".rb": true, ".lua": true, ".jar": true}

// runsPrograms: files that can make Claude start programs by themselves or on a command: settings (they can hold
// hooks), hooks, MCP lists (tools Claude connects to), every file of a command, skill or agent (they can tell
// Claude to run things when used), and scripts anywhere.
func (a *App) runsPrograms(p string) bool {
	low := strings.ToLower(filepath.ToSlash(p))
	base := path.Base(low)
	rel := ""
	if within(a.env.Claude, p) {
		r, _ := filepath.Rel(a.env.Claude, p)
		rel = strings.ToLower(filepath.ToSlash(r))
	} else if i := strings.Index(low, "/.claude/"); i >= 0 {
		rel = low[i+len("/.claude/"):]
	}
	switch strings.SplitN(rel, "/", 2)[0] {
	case "skills", "commands", "agents", "hooks":
		return true
	}
	switch {
	case base == "settings.json" || base == "settings.local.json" || base == ".mcp.json":
		return true
	case within(filepath.Join(a.env.Claude, "hooks"), p) || strings.Contains(low, "/.claude/hooks/"):
		return true
	case scriptExt[path.Ext(base)]:
		return true
	}
	return false
}

var shortName = regexp.MustCompile(`~[0-9]`)

// trickyName: a file or folder name that Windows would read as another name or as a device: a dot or space at the
// end (Windows drops it), a second stream ("name:stream"), a short name ("SETTIN~1.JSO"), signs Windows does not
// allow, or a device name (CON, NUL, COM1...).
func trickyName(part string) bool {
	if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || strings.ContainsAny(part, `:*?"<>|`) || shortName.MatchString(part) {
		return true
	}
	for _, r := range part {
		if r < 32 {
			return true
		}
	}
	dev := strings.ToUpper(strings.TrimSpace(strings.SplitN(part, ".", 2)[0]))
	switch dev {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if len(dev) == 4 && (strings.HasPrefix(dev, "COM") || strings.HasPrefix(dev, "LPT")) && dev[3] >= '0' && dev[3] <= '9' {
		return true
	}
	return false
}

// knownProject: a project folder that Claude already has on this PC.
func (a *App) knownProject(dir string) bool {
	idx := a.index()
	if idx == nil {
		return false
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	for _, p := range idx.projects {
		if p.Exists && strings.EqualFold(filepath.Clean(p.Cwd), filepath.Clean(dir)) {
			return true
		}
	}
	return false
}

// resolve: the place on this PC for a target from the zip, or why it is not allowed.
func (a *App) resolve(target string) (string, string) {
	i := strings.Index(target, "}/")
	if !strings.HasPrefix(target, "{") || i < 0 {
		return "", tr("zip.unknownPlace")
	}
	root, rest := target[1:i], target[i+2:]
	if rest == "" || strings.Contains(rest, "\\") || strings.Contains(rest, "\x00") {
		return "", tr("zip.unknownPlace")
	}
	for i, part := range strings.Split(rest, "/") {
		if part == ".." || part == "." || part == "" && root != "PATH" {
			return "", tr("zip.unknownPlace")
		}
		if root == "PATH" && i == 0 && len(part) == 2 && part[1] == ':' {
			continue // the drive, like C:
		}
		if part != "" && trickyName(part) {
			return "", tr("zip.unknownPlace")
		}
	}
	var p string
	switch root {
	case "CLAUDE":
		p = filepath.Join(a.env.Claude, filepath.FromSlash(rest))
		if !within(a.env.Claude, p) {
			return "", tr("zip.unknownPlace")
		}
	case "HOME":
		p = filepath.Join(a.env.Home, filepath.FromSlash(rest))
		if !within(a.env.Home, p) {
			return "", tr("zip.unknownPlace")
		}
	case "PATH":
		p = filepath.Clean(filepath.FromSlash(rest))
		if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) || filepath.ToSlash(p) != path.Clean(rest) {
			return "", tr("zip.unknownPlace")
		}
	case "WEBMEMORY", "DESKTOP":
		return "", tr("zip.readingOnly")
	default:
		return "", tr("zip.unknownPlace")
	}
	// Windows must read the place exactly as it is written; otherwise a check could see one name and Windows write another.
	if abs, err := filepath.Abs(p); err != nil || !strings.EqualFold(abs, p) {
		return "", tr("zip.unknownPlace")
	}
	if isSecret(p) {
		return "", tr("zip.secretFile")
	}
	if isPrivateNote(p) {
		return p, tr("zip.privateNever")
	}
	low := strings.ToLower(filepath.ToSlash(p))
	if strings.EqualFold(p, a.env.ClaudeJSON) {
		return p, tr("zip.liveNever")
	}
	if within(filepath.Join(a.env.Claude, "plugins"), p) || within(filepath.Join(a.env.Claude, "sessions"), p) {
		return p, tr("zip.claudeNever")
	}
	if !within(a.env.Claude, p) {
		// Outside Claude's folder only project notes, into a project folder that Claude already knows on this PC.
		base := strings.ToLower(filepath.Base(p))
		var project string
		if i := strings.Index(low, "/.claude/"); i > 0 {
			project = p[:i]
		} else if base == "claude.md" || base == "claude.local.md" || base == ".mcp.json" {
			project = filepath.Dir(p)
		} else {
			return p, tr("zip.notClaude")
		}
		if !a.knownProject(project) {
			return p, tr("zip.unknownProject")
		}
	}
	return p, ""
}

func fileSHA(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

func readManifest(zr *zip.Reader) (*Manifest, map[string]*zip.File, error) {
	files := map[string]*zip.File{}
	var mf *zip.File
	for _, f := range zr.File {
		files[f.Name] = f
		if f.Name == "manifest.json" {
			mf = f
		}
	}
	if mf == nil {
		return nil, nil, say("zip.noManifest")
	}
	if mf.UncompressedSize64 > maxManifestSize {
		return nil, nil, say("zip.manifestTooBig")
	}
	rc, err := mf.Open()
	if err != nil {
		return nil, nil, err
	}
	defer rc.Close()
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(rc, maxManifestSize)).Decode(&m); err != nil {
		return nil, nil, say("zip.manifestBad", "reason", err.Error())
	}
	if m.Format != exportFormat || m.FormatVersion != 1 {
		return nil, nil, say("zip.newerProgram")
	}
	return &m, files, nil
}

// openImport looks at a zip and says, for every file, what would happen.
func (a *App) openImport(zipPath string) (*importSession, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, say("zip.notReadable")
	}
	defer zr.Close()
	m, files, err := readManifest(&zr.Reader)
	if err != nil {
		return nil, err
	}
	s := &importSession{ID: randomID(), Created: m.Created, App: m.App, zipPath: zipPath}
	n := 0
	for _, it := range m.Items {
		for _, f := range it.Files {
			n++
			if n > maxImportFiles {
				return nil, say("zip.tooMany")
			}
			e := ImportEntry{I: len(s.Entries), Name: it.Name, Size: f.Size, zip: f.Zip, sha: strings.ToLower(f.SHA256)}
			zf := files[f.Zip]
			p, why := a.resolve(f.Target)
			e.File = p
			if p == "" {
				e.File = f.Target
			}
			e.Kind = a.kindOfTarget(p)
			switch {
			case zf == nil || strings.Contains(f.Zip, "..") || zf.UncompressedSize64 != uint64(f.Size) || f.Size > maxImportFileSize || len(e.sha) != 64:
				e.Status, e.Why = "blocked", tr("zip.damaged")
			case why != "":
				e.Status, e.Why = "blocked", why
			case e.Kind == "other":
				e.Status, e.Why = "blocked", tr("zip.viewOnly")
			default:
				// How the file compares with the one here is worked out first, so the preview says it even when the
				// file can't be imported yet.
				cmp := "new"
				if fi, err := os.Stat(p); err == nil {
					if fi.IsDir() {
						e.Status, e.Why = "blocked", tr("zip.isFolder")
						break
					} else if fileSHA(p) == e.sha {
						cmp = "same"
					} else {
						cmp = "changed"
					}
				}
				if a.st.Access(e.Kind) != accManage {
					e.Status, e.Why, e.Compare = "blocked", tr("problem.turnOnManage", "kind", kindName(e.Kind)), cmp
				} else {
					e.Status = cmp
				}
				if e.Kind == "chats" && e.Status == "changed" {
					if it, _ := a.item(pathID(p)); it != nil && it.Fixed {
						e.Status, e.Why = "blocked", tr("zip.chatOpen")
					}
				}
				if e.Status != "blocked" && e.Status != "same" && a.runsPrograms(p) {
					e.Risky = true
					e.Why = tr("zip.risky")
				}
			}
			s.Entries = append(s.Entries, e)
		}
	}
	a.mu.Lock()
	if old := a.imp; old != nil {
		os.Remove(old.zipPath)
	}
	a.imp = s
	a.mu.Unlock()
	return s, nil
}

func kindName(k string) string {
	if k == "other" {
		k = "otherFiles"
	}
	return tr("kind." + k)
}

type ImportPick struct {
	I       int  `json:"i"`
	Replace bool `json:"replace"`
	// RunsPrograms: the user ticked, on purpose, that files which can make Claude run programs may come in.
	RunsPrograms bool `json:"runsPrograms"`
}

type ImportResult struct {
	Written  int      `json:"written"`
	Replaced int      `json:"replaced"`
	Skipped  int      `json:"skipped"`
	Problems []string `json:"problems"`
}

// applyImport writes the ticked files. A file that is already there is replaced only when the user said so,
// and its old version is kept as a copy first.
func (a *App) applyImport(id string, picks []ImportPick) (*ImportResult, error) {
	a.mu.Lock()
	s := a.imp
	a.mu.Unlock()
	if s == nil || s.ID != id {
		return nil, say("zip.openAgain")
	}
	zr, err := zip.OpenReader(s.zipPath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	res := &ImportResult{Problems: []string{}}
	for _, pk := range picks {
		if pk.I < 0 || pk.I >= len(s.Entries) {
			continue
		}
		e := s.Entries[pk.I]
		// Checked again: the settings or the files may have changed since the zip was opened.
		p, why := a.resolve(targetAgain(a, e))
		if why != "" || p == "" || !strings.EqualFold(p, e.File) || a.kindOfTarget(p) != e.Kind || a.st.Access(e.Kind) != accManage {
			res.Skipped++
			continue
		}
		if it, _ := a.item(pathID(p)); it != nil && it.Fixed {
			res.Skipped++
			continue
		}
		exists := isFile(p)
		if e.Status == "blocked" || e.Status == "same" || exists && !pk.Replace || a.runsPrograms(p) && !pk.RunsPrograms {
			res.Skipped++
			continue
		}
		if err := a.writeFromZip(files[e.zip], e, p); err != nil {
			res.Problems = append(res.Problems, fmt.Sprintf("%s: %v", p, err))
			continue
		}
		if exists {
			res.Replaced++
		} else {
			res.Written++
		}
	}
	return res, nil
}

// targetAgain: the target as it was written in the zip, rebuilt from the resolved place (both must agree).
func targetAgain(a *App, e ImportEntry) string { return a.target(e.File) }

func (a *App) writeFromZip(zf *zip.File, e ImportEntry, p string) error {
	if zf == nil || zf.UncompressedSize64 != uint64(e.Size) {
		return say("zip.damaged")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	tmp, err := os.CreateTemp(filepath.Dir(p), ".dmc-import-*.tmp")
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(rc, e.Size+1))
	tmp.Close()
	if err == nil && (n != e.Size || hex.EncodeToString(h.Sum(nil)) != e.sha) {
		err = say("zip.wrongCheck")
	}
	if err == nil {
		err = a.keepCopy(p)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// openWebMemory unpacks the memory zip from Claude's settings, for reading. The last one opened replaces the one before.
func (a *App) openWebMemory(zipPath string) (int, error) {
	defer os.Remove(zipPath)
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, say("zip.notReadable")
	}
	defer zr.Close()
	if _, _, err := readManifest(&zr.Reader); err == nil {
		return 0, say("zip.isExport")
	}
	dest := filepath.Join(a.env.OwnData, "web-memory")
	tmp := dest + ".new"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return 0, err
	}
	n := 0
	var total uint64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		ext := strings.ToLower(path.Ext(f.Name))
		if ext != ".md" && ext != ".txt" && ext != ".json" {
			continue
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		ok := !strings.HasPrefix(name, "/") && !strings.Contains(name, ":")
		for _, part := range strings.Split(name, "/") {
			if part == ".." || part == "." || part == "" {
				ok = false
			}
		}
		total += f.UncompressedSize64
		if !ok || isSecret(name) || n >= 20000 || total > 512<<20 {
			continue
		}
		p := filepath.Join(tmp, filepath.FromSlash(name))
		if !within(tmp, p) {
			continue
		}
		os.MkdirAll(filepath.Dir(p), 0o700)
		rc, err := f.Open()
		if err != nil {
			continue
		}
		out, err := os.Create(p)
		if err == nil {
			_, err = io.Copy(out, io.LimitReader(rc, int64(f.UncompressedSize64)))
			out.Close()
		}
		rc.Close()
		if err == nil {
			n++
		}
	}
	if n == 0 {
		os.RemoveAll(tmp)
		return 0, say("zip.noMemory")
	}
	os.RemoveAll(dest)
	if err := os.Rename(tmp, dest); err != nil {
		return 0, err
	}
	return n, nil
}
