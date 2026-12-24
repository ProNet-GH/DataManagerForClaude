// SPDX-License-Identifier: GPL-3.0-only
// reading_test.go: tests for finding, listing, searching and reading.
package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanFindsEverythingAndHidesSecrets(t *testing.T) {
	ta := newTestApp(t)
	sk := ta.listItems("skills")
	for _, want := range []string{"hello-world", "tidy", "review.md", "helper.md", "demo-skill", "water"} {
		if !strings.Contains(names(sk), want) {
			t.Errorf("skills missing %s: %s", want, names(sk))
		}
	}
	if it := ta.find(t, "skills", "demo-skill"); !it.Fixed || it.Access != accView {
		t.Error("plugin skill must be view only")
	}
	// The plugin catalog (plugins that are not installed, and copies of those that are) is not listed.
	n := 0
	for _, it := range sk {
		if it.Name == "demo-skill" {
			n++
		}
		if it.Name == "catalog-skill" || strings.Contains(it.Path, "marketplaces") {
			t.Errorf("catalog listed: %s", it.Path)
		}
	}
	if n != 1 {
		t.Errorf("demo-skill listed %d times", n)
	}
	// Search: a command whose name matches comes first, then your own commands, then plugins.
	hits, _ := ta.search("garden")
	if len(hits) < 3 || hits[0].Name != "garden" || hits[0].Kind != "skills" {
		t.Fatalf("search order: %+v", hits)
	}
	seen := map[string]bool{}
	plugin := false
	for _, h := range hits {
		if h.Kind != "skills" {
			continue
		}
		if seen[h.ID+h.Snippet] {
			t.Errorf("twice: %+v", h)
		}
		seen[h.ID+h.Snippet] = true
		isPlugin := strings.HasPrefix(h.Group, "From plugins")
		if plugin && !isPlugin && !h.NameOnly {
			t.Errorf("own command after a plugin: %+v", h)
		}
		plugin = plugin || isPlugin && !h.NameOnly
	}
	if it := ta.find(t, "chats", "Planting tomatoes"); it.Group != "Garden" || it.Access != accView {
		t.Errorf("chat group/access wrong: %q %q", it.Group, it.Access)
	}
	old := ta.find(t, "chats", "Old project")
	if !strings.Contains(old.Note, "folderGone") {
		t.Error("leftover chat not marked")
	}
	mem := names(ta.listItems("memory"))
	if !strings.Contains(mem, "soil.md") || !strings.Contains(mem, "old.md") {
		t.Errorf("memory: %s", mem)
	}
	pr := names(ta.listItems("projects"))
	for _, want := range []string{"CLAUDE.md", "settings.json", ".claude.json", ".claude/project.md", "check.mjs"} {
		if !strings.Contains(pr, want) {
			t.Errorf("projects missing %s: %s", want, pr)
		}
	}
	if strings.Contains(pr, "settings.local.json") == false {
		t.Errorf("project settings.local.json missing: %s", pr)
	}
	// No secret anywhere, not even inside a folder to browse.
	idx := ta.index()
	for _, it := range idx.order {
		if isSecret(it.Path) {
			t.Errorf("secret listed: %s", it.Path)
		}
		for _, p := range filesOf(it) {
			if isSecret(p) {
				t.Errorf("secret in files of %s: %s", it.Name, p)
			}
			if b, _ := os.ReadFile(p); bytes.Contains(b, []byte("SECRET")) && !isDesktopConfig(p) { // that one goes out with its keys hidden
				t.Errorf("secret content reachable: %s", p)
			}
		}
	}
	var left int
	for _, p := range idx.projects {
		if !p.Exists {
			left++
		}
	}
	if left != 1 {
		t.Errorf("leftovers = %d, want 1", left)
	}
}

func TestKindOffIsNotRead(t *testing.T) {
	ta := newTestApp(t)
	s, _ := ta.st.Get()
	s.Kinds["chats"] = accOff
	ta.st.Save(s, "account")
	ta.scan()
	if n := len(ta.listItems("chats")); n != 0 {
		t.Errorf("chats switched off but %d listed", n)
	}
	for _, it := range ta.index().order {
		if it.Kind == "chats" {
			t.Error("chat in index while off")
		}
	}
}

// Claude names its folder after the project folder; that name wins over a chat that names another folder,
// so a project that is still here is never called a leftover.
func TestProjectFolderFromClaudeName(t *testing.T) {
	ta := newTestApp(t)
	real := filepath.Join(ta.home, "Projects", "Wall And-Lock")
	write(t, filepath.Join(real, "CLAUDE.md"), "# Wall\n")
	folder := claudeFolderName(real)
	if strings.ContainsAny(folder, `:\ `) {
		t.Fatalf("folder name %q", folder)
	}
	if found, _ := findProjectFolder(folder); !strings.EqualFold(found, real) {
		t.Errorf("found %q, want %q", found, real)
	}
	moved := filepath.Join(ta.home, "Projects", "Gone", "Elsewhere")
	write(t, filepath.Join(ta.home, ".claude", "projects", folder, "c.jsonl"), chatLines(moved, "Wall chat", "hello", "hi"))
	ta.scan()
	for _, p := range ta.index().projects {
		if p.Folder == folder && (!p.Exists || !strings.EqualFold(p.Cwd, real) || p.Name != "Wall And-Lock") {
			t.Errorf("project: %+v", p)
		}
	}
	if !strings.Contains(names(ta.listItems("projects")), "CLAUDE.md") {
		t.Error("its notes are not listed")
	}
	// A folder that is gone gets a short readable name, and memory counts in its size.
	gone := claudeFolderName(filepath.Join(ta.home, "Projects", "scratch-workspaces", "1111", "scratch-2026-11-10-abc"))
	write(t, filepath.Join(ta.home, ".claude", "projects", gone, "memory", "m.md"), "note\n")
	ta.scan()
	for _, p := range ta.index().projects {
		if p.Folder == gone && (p.Exists || len(p.Name) > 41 || p.Size == 0) {
			t.Errorf("gone project: %+v", p)
		}
	}
	if n := projectName(`C:\x\`+strings.Repeat("ab-", 30)+"end", ""); len([]rune(n)) > 41 || !strings.HasSuffix(n, "end") {
		t.Errorf("long name %q", n)
	}
}

// Many chat finds never crowd out commands and memory, and a chat gives a few finds only.
func TestSearchSmallThingsFirst(t *testing.T) {
	ta := newTestApp(t)
	gp := filepath.Join(ta.home, ".claude", "projects", "C--Fake-Garden")
	msgs := []string{}
	for i := 0; i < 20; i++ {
		msgs = append(msgs, "compost again "+strings.Repeat("x", i))
	}
	for i := 0; i < 90; i++ {
		write(t, filepath.Join(gp, "many-"+strings.Repeat("a", 1)+string(rune('a'+i%26))+string(rune('a'+i/26))+".jsonl"), chatLines(filepath.Join(ta.home, "Projects", "Garden"), "Compost talk", msgs...))
	}
	ta.scan()
	hits, full := ta.search("compost")
	if !full {
		t.Fatalf("expected a full list, got %d", len(hits))
	}
	if hits[0].Kind != "memory" || hits[0].Name != "soil.md" {
		t.Errorf("memory not first: %+v", hits[0])
	}
	per := map[string]int{}
	for _, h := range hits {
		per[h.ID]++
	}
	for id, n := range per {
		if n > maxChatHits {
			t.Errorf("%s: %d finds", id, n)
		}
	}
	// A second, longer search skips the chats that did not hold the shorter words, and still finds the rest.
	if hits, _ := ta.search("compost again"); len(hits) == 0 {
		t.Error("longer search found nothing")
	}
	if hits, _ := ta.search("sunflower"); len(hits) == 0 {
		t.Error("sunflower not found after other searches")
	}
	// A chat's name counts even when its text does not hold the word.
	if hits, _ := ta.search("watering"); len(hits) != 1 || !hits[0].NameOnly {
		t.Errorf("chat name: %+v", hits)
	}
}

func TestSearch(t *testing.T) {
	ta := newTestApp(t)
	hits, _ := ta.search("SUNFLOWER")
	var chats int
	for _, h := range hits {
		if h.Kind == "chats" && h.Msg >= 0 {
			chats++
		}
	}
	if chats != 2 {
		t.Errorf("chat hits = %d: %+v", chats, hits)
	}
	hits, _ = ta.search("compost")
	if len(hits) != 1 || hits[0].Kind != "memory" {
		t.Errorf("memory hit: %+v", hits)
	}
	if hits, _ := ta.search("SECRET"); len(hits) != 0 {
		t.Errorf("secret found by search: %+v", hits)
	}
}

func TestChatReading(t *testing.T) {
	ta := newTestApp(t)
	it := ta.find(t, "chats", "Planting tomatoes")
	msgs, ids, err := readChat(it.Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) < 6 || msgs[0].Role != "you" || msgs[1].Role != "claude" || msgs[2].Role != "tool" {
		t.Errorf("messages: %+v", msgs)
	}
	page := chatHTML(it.Name, it.Group, it.Mod, msgs, ids)
	if strings.Contains(page, fakeAccount) {
		t.Error("account number not left out")
	}
}

func TestDiff(t *testing.T) {
	d := diffLines("a\nb\nc\nd\n", "a\nc\nd\ne\n")
	var ops string
	for _, l := range d {
		ops += l.Op
	}
	if ops != "=-==+" {
		t.Errorf("ops %s", ops)
	}
	if d := diffLines("", "x\n"); len(d) != 1 || d[0].Op != "+" {
		t.Errorf("%+v", d)
	}
	if d := diffLines("same\n", "same\n"); len(d) != 1 || d[0].Op != "=" {
		t.Errorf("%+v", d)
	}
}

// A tool step that failed is marked, so the folded line in the chat can say so.
func TestChatMarksFailedToolSteps(t *testing.T) {
	p := filepath.Join(t.TempDir(), "chat.jsonl")
	lines := `{"type":"assistant","timestamp":"2026-12-01T11:00:00Z","message":{"role":"assistant","content":[{"type":"tool_use","name":"Bash","input":{"command":"dir"}}]}}
{"type":"user","timestamp":"2026-12-01T11:00:01Z","message":{"role":"user","content":[{"type":"tool_result","content":"not found","is_error":true}]}}
{"type":"user","timestamp":"2026-12-01T11:00:02Z","message":{"role":"user","content":[{"type":"tool_result","content":"ok"}]}}
`
	if err := os.WriteFile(p, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	msgs, _, err := readChat(p)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, m := range msgs {
		titles = append(titles, stepTitle(m))
	}
	if got := strings.Join(titles, ","); got != "Used Bash,Result (failed),Result" {
		t.Errorf("titles: %s", got)
	}
}
