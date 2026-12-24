// SPDX-License-Identifier: GPL-3.0-only
// server-reading.go: answers for the lists, files, folders and chats the screens show.
package main

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---- lists and reading ----

func (a *App) apiItems(w http.ResponseWriter, r *http.Request) (any, error) {
	kind := r.URL.Query().Get("kind")
	if !contains(kinds, kind) {
		return nil, say("problem.notFound")
	}
	return map[string]any{"items": a.listItems(kind), "access": a.st.Access(kind)}, nil
}

func (a *App) getItem(r *http.Request) (*Item, string, error) {
	it, acc := a.item(r.URL.Query().Get("id"))
	if it == nil {
		return nil, "", say("problem.itemGone")
	}
	return it, acc, nil
}

// sub: a file or folder inside an item, never outside it and never a secret file.
func sub(it *Item, f string) (string, error) {
	if f == "" || it.Type == "text" || it.Type == "file" || it.Type == "chat" {
		if f != "" {
			return "", say("problem.notFound")
		}
		return it.Path, nil
	}
	p := filepath.Join(it.Path, filepath.FromSlash(f))
	if !within(it.Path, p) || isSecret(p) {
		return "", say("problem.notFound")
	}
	// A link inside the folder must not lead outside it.
	if rp, err := filepath.EvalSymlinks(p); err == nil {
		if rb, err := filepath.EvalSymlinks(it.Path); err == nil && !within(rb, rp) {
			return "", say("problem.notFound")
		}
	}
	return p, nil
}

type fileEntry struct {
	Name string    `json:"name"`
	Rel  string    `json:"rel"`
	Dir  bool      `json:"dir"`
	Size int64     `json:"size"`
	Mod  time.Time `json:"mod"`
	Text bool      `json:"text"`
}

func (a *App) apiItem(w http.ResponseWriter, r *http.Request) (any, error) {
	it, acc, err := a.getItem(r)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"item": jsonItem{it, acc}}
	if it.Type == "bundle" {
		var files []fileEntry
		for _, p := range filesOf(it) {
			fi, err := os.Stat(p)
			if err != nil {
				continue
			}
			files = append(files, fileEntry{Name: filepath.Base(p), Rel: relName(it.Path, p), Size: fi.Size(), Mod: fi.ModTime(), Text: isText(p)})
		}
		sort.SliceStable(files, func(i, j int) bool {
			ri, rj := strings.EqualFold(files[i].Rel, "SKILL.md"), strings.EqualFold(files[j].Rel, "SKILL.md")
			if ri != rj {
				return ri
			}
			return files[i].Rel < files[j].Rel
		})
		out["files"] = files
	}
	return out, nil
}

const maxView = 5 << 20

func (a *App) apiFile(w http.ResponseWriter, r *http.Request) (any, error) {
	it, acc, err := a.getItem(r)
	if err != nil {
		return nil, err
	}
	p, err := sub(it, r.URL.Query().Get("f"))
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, say("problem.fileGone")
	}
	text := isText(p)
	out := map[string]any{"size": fi.Size(), "mod": strconv.FormatInt(fi.ModTime().UnixNano(), 10), "text": text,
		"modTime": fi.ModTime(), "copies": len(a.listCopies(p)), "rel": relName(it.Path, p)}
	if !text {
		return out, nil
	}
	b, err := readLimited(p, maxView)
	if err != nil {
		return nil, err
	}
	if isMaskedFile(p) {
		// The account's email, numbers and keys are never shown; the file stays view only.
		shown, ok := hideAccountValues(b)
		if !ok || fi.Size() > maxView {
			shown = tr("hidden.notShown")
		}
		out["content"] = shown
		out["truncated"] = false
		out["editable"] = false
		if isAccountFile(p) {
			out["hidden"] = tr("hidden.account")
		} else {
			out["hidden"] = tr("hidden.keys")
		}
		return out, nil
	}
	if isPrivateNote(p) {
		out["hidden"] = tr("hidden.private")
	}
	out["content"] = string(b)
	out["truncated"] = fi.Size() > maxView
	out["editable"] = acc == accManage && fi.Size() <= maxView && (it.Type == "text" || it.Type == "bundle")
	return out, nil
}

func (a *App) apiDir(w http.ResponseWriter, r *http.Request) (any, error) {
	it, _, err := a.getItem(r)
	if err != nil {
		return nil, err
	}
	if it.Type != "dir" {
		return nil, say("problem.notFound")
	}
	f := r.URL.Query().Get("f")
	p := it.Path
	if f != "" {
		if p, err = sub(it, f); err != nil {
			return nil, err
		}
	}
	list := []fileEntry{}
	for _, e := range readDirSafe(p) {
		q := filepath.Join(p, e.Name())
		if isSecret(q) {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		fe := fileEntry{Name: e.Name(), Rel: relName(it.Path, q), Dir: e.IsDir(), Mod: fi.ModTime()}
		if !e.IsDir() {
			fe.Size = fi.Size()
			fe.Text = fi.Size() < 64<<20 && isText(q)
		}
		list = append(list, fe)
		if len(list) >= 3000 {
			break
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Dir != list[j].Dir {
			return list[i].Dir
		}
		return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
	})
	return map[string]any{"entries": list, "rel": relName(it.Path, p)}, nil
}

func (a *App) apiChat(w http.ResponseWriter, r *http.Request) (any, error) {
	it, acc, err := a.getItem(r)
	if err != nil {
		return nil, err
	}
	if it.Type != "chat" {
		return nil, say("problem.notFound")
	}
	msgs, err := a.chatMsgs(it)
	if err != nil {
		return nil, err
	}
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	n, _ := strconv.Atoi(r.URL.Query().Get("n"))
	if n <= 0 || n > 2000 {
		n = 400
	}
	if from < 0 || from > len(msgs) {
		from = 0
	}
	to := from + n
	if to > len(msgs) {
		to = len(msgs)
	}
	return map[string]any{"item": jsonItem{it, acc}, "msgs": msgs[from:to], "from": from, "total": len(msgs)}, nil
}
