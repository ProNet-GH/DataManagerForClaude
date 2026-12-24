// SPDX-License-Identifier: GPL-3.0-only
// chat-places.go: where a chat stands: open or archived in the Claude app, an automatic check, or not in the app.
package main

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// The places a chat can have. "" = not known (no Claude app on this PC): shown like an open chat.
const (
	placeOpen      = "open"
	placeArchived  = "archived"
	placeAutomatic = "automatic"
	placeNotInApp  = "notInApp"
)

// The Claude app keeps one small file per chat: <app folder>\claude-code-sessions\<numbers>\local_<number>.json.
const (
	appChatFolder = "claude-code-sessions"
	appChatDepth  = 4 // folders deep at most
)

// appChat is what the Claude app says about one of its chats. Nothing else in the app's file is read.
type appChat struct {
	SessionID string `json:"cliSessionId"` // the name of the chat's file, without .jsonl
	Title     string `json:"title"`
	Archived  bool   `json:"isArchived"`
}

// appChats reads the Claude app's own list of chats. That list is not an official format: a file that is missing,
// damaged or different is skipped, and with no list at all every chat is simply listed.
func appChats(env *Env) map[string]appChat {
	out := map[string]appChat{}
	for _, data := range env.DesktopData {
		roots := []string{filepath.Join(data, appChatFolder)}
		for _, e := range readDirSafe(data) { // newer versions of the app keep it one folder deeper
			if e.IsDir() {
				roots = append(roots, filepath.Join(data, e.Name(), appChatFolder))
			}
		}
		for _, root := range roots {
			readAppChats(root, out)
		}
	}
	return out
}

func readAppChats(root string, out map[string]appChat) {
	depth := strings.Count(root, string(filepath.Separator))
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.Count(p, string(filepath.Separator))-depth > appChatDepth {
				return filepath.SkipDir
			}
			return nil
		}
		name := strings.ToLower(d.Name())
		if !strings.HasPrefix(name, "local_") || !strings.HasSuffix(name, ".json") {
			return nil
		}
		var c appChat
		if loadJSON(p, &c) != nil || c.SessionID == "" {
			return nil
		}
		id := strings.ToLower(c.SessionID)
		if had, ok := out[id]; ok && !had.Archived { // listed twice: open wins
			return nil
		}
		out[id] = c
		return nil
	})
}

// chatPlace says where a chat stands. inUse: Claude has it open right now, so it is never called archived.
func chatPlace(list map[string]appChat, id string, meta ChatMeta, inUse bool) string {
	c, listed := list[strings.ToLower(id)]
	switch {
	case listed && c.Archived && !inUse:
		return placeArchived
	case listed:
		return placeOpen
	case meta.Automatic:
		return placeAutomatic
	case inUse:
		return placeOpen
	case len(list) > 0:
		return placeNotInApp
	}
	return ""
}

// placeRank: the order of the groups in the list of chats.
func placeRank(place string) int {
	switch place {
	case placeArchived:
		return 1
	case placeAutomatic:
		return 2
	case placeNotInApp:
		return 3
	}
	return 0
}

// countPlaces counts the chats that stand somewhere else than among the open ones.
func countPlaces(items []*Item) map[string]int {
	out := map[string]int{}
	for _, it := range items {
		if placeRank(it.Place) > 0 {
			out[it.Place]++
		}
	}
	return out
}
