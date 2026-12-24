// SPDX-License-Identifier: GPL-3.0-only
// chat-places_test.go: open, archived and automatic chats, their order and their count.
package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// writeAppChat makes one of the Claude app's own small files about a chat.
func writeAppChat(t testing.TB, home, chat, title string, archived bool) {
	flag := "false"
	if archived {
		flag = "true"
	}
	write(t, filepath.Join(home, "AppData", "Local", "Claude-Data", "claude_abcdefgh12345", appChatFolder, "one", "two", "local_"+chat+".json"),
		`{"cliSessionId":"`+chat+`","title":"`+title+`","isArchived":`+flag+`,"cwd":"C:\\Fake","other":{"x":[1]}}`)
}

// addPlacedChats adds a chat of every kind to the made-up files.
func addPlacedChats(t testing.TB, home string) {
	garden := filepath.Join(home, "Projects", "Garden")
	chats := filepath.Join(home, ".claude", "projects", "C--Fake-Garden")
	writeAppChat(t, home, "chat-one", "Tomatoes   in the app", false)
	writeAppChat(t, home, "chat-two", "", true)
	automatic := `{"type":"user","entrypoint":"sdk-py","cwd":"` + filepath.ToSlash(garden) + `","message":{"role":"user","content":"Review this change"}}` + "\n"
	write(t, filepath.Join(chats, "chat-check.jsonl"), automatic)
	write(t, filepath.Join(chats, "chat-check-2.jsonl"), automatic)
}

func placesByName(a *App) map[string]string {
	out := map[string]string{}
	for _, it := range a.listItems("chats") {
		out[filepath.Base(it.Path)] = it.Place
	}
	return out
}

func TestChatPlaces(t *testing.T) {
	a := newTestApp(t)
	home := a.home
	addPlacedChats(t, home)
	folder := filepath.Join(home, "AppData", "Local", "Claude-Data", "claude_abcdefgh12345", appChatFolder)
	write(t, filepath.Join(folder, "local_broken.json"), `{"cliSessionId":`)
	write(t, filepath.Join(folder, "local_other.json"), `{"cliSessionId":7,"isArchived":"maybe"}`)
	a.scan()
	want := map[string]string{"chat-one.jsonl": placeOpen, "chat-two.jsonl": placeArchived, "chat-old.jsonl": placeNotInApp,
		"chat-check.jsonl": placeAutomatic, "chat-check-2.jsonl": placeAutomatic}
	got := placesByName(a.App)
	for name, place := range want {
		if got[name] != place {
			t.Errorf("%s: place %q, want %q", name, got[name], place)
		}
	}
	list := a.listItems("chats")
	for i := 1; i < len(list); i++ {
		if placeRank(list[i-1].Place) > placeRank(list[i].Place) {
			t.Errorf("order: %q stands before %q", list[i-1].Place, list[i].Place)
		}
	}
	if list[0].Name != "Tomatoes in the app" {
		t.Errorf("the open chat should have the title of the Claude app, got %q", list[0].Name)
	}
	var overview struct {
		Kinds []struct {
			Kind   string
			Count  int
			Others map[string]int
		}
	}
	doJSON(t, a.handler(), "GET", "/api/overview", nil, 200, &overview)
	for _, k := range overview.Kinds {
		if k.Kind == "chats" && (k.Count != 1 || k.Others[placeArchived] != 1 || k.Others[placeAutomatic] != 2 || k.Others[placeNotInApp] != 1) {
			t.Errorf("the Overview should count only the open chat and name the others: %+v", k)
		}
	}
	var state struct{ Counts map[string]int }
	doJSON(t, a.handler(), "GET", "/api/state", nil, 200, &state)
	if state.Counts["chats"] != 1 {
		t.Errorf("the menu should count only the open chat: %v", state.Counts)
	}
}

// Without the Claude app, or when its list can't be read, every chat is simply listed.
func TestChatPlacesWithoutTheApp(t *testing.T) {
	for name, place := range placesByName(newTestApp(t).App) {
		if place != "" {
			t.Errorf("%s: place %q, want none", name, place)
		}
	}
}

// A chat in use is never called archived, even when the app's list still says so.
func TestChatInUseIsOpen(t *testing.T) {
	a := newTestApp(t)
	home := a.home
	addPlacedChats(t, home)
	now := time.Now()
	for _, name := range []string{"chat-two.jsonl", "chat-check.jsonl"} {
		if err := os.Chtimes(filepath.Join(home, ".claude", "projects", "C--Fake-Garden", name), now, now); err != nil {
			t.Fatal(err)
		}
	}
	a.scan()
	got := placesByName(a.App)
	if got["chat-two.jsonl"] != placeOpen || got["chat-check.jsonl"] != placeAutomatic {
		t.Errorf("in use: %v", got)
	}
}
