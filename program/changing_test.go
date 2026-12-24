// SPDX-License-Identifier: GPL-3.0-only
// changing_test.go: tests for settings, editing with safety copies, and deleting.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingsPlaces(t *testing.T) {
	ta := newTestApp(t)
	if _, where := ta.st.Get(); where != "all" {
		t.Errorf("default place = %s, want all", where)
	}
	if _, where := newSettingsStore(testEnv(ta.home, filepath.Join(ta.home, "nothing", "settings.json"))).Get(); where != "account" {
		t.Errorf("without a shared file the place must be the account, got %s", where)
	}
	s, _ := ta.st.Get()
	for _, v := range s.Kinds {
		if v != accView {
			t.Error("must start view only")
		}
	}
	s.KeepCopiesDays = 7
	if err := ta.st.Save(s, "all"); err != nil {
		t.Fatal(err)
	}
	if !isFile(ta.env.SharedSettings) || isFile(ta.env.UserSettings) {
		t.Error("all users: shared file only")
	}
	s.KeepCopiesDays = 9
	if err := ta.st.Save(s, "account"); err != nil {
		t.Fatal(err)
	}
	if !isFile(ta.env.UserSettings) {
		t.Error("account file missing")
	}
	st2 := newSettingsStore(ta.env)
	if got, where := st2.Get(); got.KeepCopiesDays != 9 || where != "account" {
		t.Errorf("own file must win: %d %s", got.KeepCopiesDays, where)
	}
	// The setup's choice "Only for my account" in the shared file.
	os.Remove(ta.env.UserSettings)
	write(t, ta.env.SharedSettings, `{"location":"account","keepCopiesDays":5}`)
	if got, where := newSettingsStore(ta.env).Get(); where != "account" || got.KeepCopiesDays != 5 {
		t.Errorf("setup choice not followed: %s %d", where, got.KeepCopiesDays)
	}
	// A broken file falls back to safe values: view only.
	write(t, ta.env.UserSettings, `{"kinds":{"chats":"delete-all","other":"manage"},"keepCopiesDays":-4}`)
	got, _ := newSettingsStore(ta.env).Get()
	if got.Kinds["chats"] != accView || got.Kinds["other"] != accView || got.KeepCopiesDays != 30 {
		t.Errorf("bad values not cleaned: %+v", got)
	}
}

func TestEditKeepsCopyAndChecks(t *testing.T) {
	ta := newTestApp(t)
	h := ta.handler()
	it := ta.find(t, "memory", "soil.md")
	file := func() map[string]any {
		var m map[string]any
		doJSON(t, h, "GET", "/api/file?id="+it.ID, nil, 200, &m)
		return m
	}
	f := file()
	if f["editable"] == true {
		t.Fatal("editable in view only mode")
	}
	doJSON(t, h, "POST", "/api/save", map[string]any{"id": it.ID, "content": "x", "mod": f["mod"]}, 400, nil)
	ta.setManage(t)
	f = file()
	if f["editable"] != true {
		t.Fatal("not editable with Manage on")
	}
	doJSON(t, h, "POST", "/api/save", map[string]any{"id": it.ID, "content": "New text.\n", "mod": "123"}, 400, nil) // changed meanwhile
	var res map[string]any
	doJSON(t, h, "POST", "/api/save", map[string]any{"id": it.ID, "content": "New text.\n", "mod": f["mod"]}, 200, &res)
	if b, _ := os.ReadFile(it.Path); string(b) != "New text.\n" {
		t.Errorf("not saved: %q", b)
	}
	copies := ta.listCopies(it.Path)
	if len(copies) != 1 {
		t.Fatalf("copies = %d", len(copies))
	}
	var cmp struct {
		Diff []DiffLine
	}
	doJSON(t, h, "GET", "/api/compare?id="+it.ID+"&c="+copies[0].Name, nil, 200, &cmp)
	if len(cmp.Diff) != 2 || cmp.Diff[0].Op != "-" || cmp.Diff[1].Op != "+" {
		t.Errorf("diff: %+v", cmp.Diff)
	}
	doJSON(t, h, "POST", "/api/restore", map[string]any{"id": it.ID, "c": copies[0].Name}, 200, nil)
	if b, _ := os.ReadFile(it.Path); !strings.Contains(string(b), "sandy") {
		t.Error("restore did not bring back the old text")
	}
	if len(ta.listCopies(it.Path)) != 2 {
		t.Error("restore must keep a copy of the text it replaced")
	}
	// JSON that Claude could not read is refused.
	js := ta.find(t, "projects", "settings.json")
	var jf map[string]any
	doJSON(t, h, "GET", "/api/file?id="+js.ID, nil, 200, &jf)
	doJSON(t, h, "POST", "/api/save", map[string]any{"id": js.ID, "content": "{broken", "mod": jf["mod"]}, 400, nil)
	// A path outside the item is refused.
	sk := ta.find(t, "skills", "tidy")
	doJSON(t, h, "GET", "/api/file?id="+sk.ID+"&f=../hello-world/SKILL.md", nil, 400, nil)
	doJSON(t, h, "GET", "/api/file?id="+sk.ID+"&f=scripts/run.ps1", nil, 200, nil)
	// Claude's own live settings stay view only.
	cj := ta.find(t, "projects", ".claude.json")
	var cf map[string]any
	doJSON(t, h, "GET", "/api/file?id="+cj.ID, nil, 200, &cf)
	if cf["editable"] == true {
		t.Error(".claude.json must not be editable")
	}
	// ...and the account's email, numbers and keys in it are never shown; the rest is.
	content, _ := cf["content"].(string)
	for _, bad := range []string{"user@example.com", fakeAccount, "SECRET"} {
		if strings.Contains(content, bad) {
			t.Errorf(".claude.json shows %s", bad)
		}
	}
	if !strings.Contains(content, hiddenValue) || !strings.Contains(content, "garden.exe") || cf["hidden"] == nil {
		t.Errorf(".claude.json not shown with the details hidden: %s", content)
	}
}

func TestDeleteGoesToRecycleBin(t *testing.T) {
	ta := newTestApp(t)
	h := ta.handler()
	chat := ta.find(t, "chats", "Watering plan")
	doJSON(t, h, "POST", "/api/delete", map[string]any{"ids": []string{chat.ID}}, 400, nil) // view only
	ta.setManage(t)
	plug := ta.find(t, "skills", "demo-skill")
	doJSON(t, h, "POST", "/api/delete", map[string]any{"ids": []string{chat.ID, plug.ID}}, 200, nil)
	joined := strings.Join(ta.recycled, "|")
	if !strings.Contains(joined, "chat-two.jsonl") || !strings.Contains(joined, filepath.Join("C--Fake-Garden", "chat-two")+"|") && !strings.HasSuffix(joined, filepath.Join("C--Fake-Garden", "chat-two")) {
		t.Errorf("chat and its folder not recycled: %s", joined)
	}
	if strings.Contains(joined, "demo-skill") {
		t.Error("plugin skill must not be deleted")
	}
}
