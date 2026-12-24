// SPDX-License-Identifier: GPL-3.0-only
// export-import_test.go: tests for export, the Save window and import.
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// With the settings for all users, the export folder is only used inside the account's own folder.
func TestExportFolderFromSharedFile(t *testing.T) {
	ta := newTestApp(t)
	elsewhere := filepath.Join(filepath.Dir(ta.home), "shared-drop")
	write(t, ta.env.SharedSettings, `{"location":"all","exportFolder":"`+strings.ReplaceAll(elsewhere, `\`, `\\`)+`"}`)
	ta.st.reload()
	if got := ta.exportFolder(); within(elsewhere, got) || !within(ta.home, got) {
		t.Errorf("shared export folder used: %s", got)
	}
	inside := filepath.Join(ta.home, "Exports")
	write(t, ta.env.SharedSettings, `{"location":"all","exportFolder":"`+strings.ReplaceAll(inside, `\`, `\\`)+`"}`)
	ta.st.reload()
	if got := ta.exportFolder(); got != inside {
		t.Errorf("folder in the own profile refused: %s", got)
	}
	s, _ := ta.st.Get()
	s.ExportFolder = elsewhere
	if err := ta.st.Save(s, "account"); err != nil {
		t.Fatal(err)
	}
	if got := ta.exportFolder(); got != elsewhere {
		t.Errorf("own choice not used: %s", got)
	}
	h := ta.handler()
	doJSON(t, h, "POST", "/api/settings", map[string]any{"settings": s, "where": "all"}, 400, nil)
	// The zip itself: only this account (and Windows) may open it.
	it := ta.find(t, "memory", "soil.md")
	res, err := ta.export([]string{it.ID}, false)
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetNamedSecurityInfo(res.Path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if s := sd.String(); !strings.HasPrefix(s, "D:P") || strings.Contains(s, ";BU)") || strings.Contains(s, ";WD)") || strings.Contains(s, ";AU)") {
		t.Errorf("zip not private: %s", s)
	}
}

// With a window, the user chooses where the zip goes; the next Save window starts in that folder. Cancel saves nothing.
func TestExportAsksWhereToSave(t *testing.T) {
	ta := newTestApp(t)
	it := ta.find(t, "memory", "soil.md")
	chosen := filepath.Join(ta.home, "My exports")
	os.MkdirAll(chosen, 0o700)
	var startedIn []string
	ta.askSave = func(dir, name string) (string, bool, error) {
		startedIn = append(startedIn, dir)
		if !strings.HasPrefix(name, "Claude data ") || !strings.HasSuffix(name, ".zip") {
			t.Errorf("suggested name %q", name)
		}
		return filepath.Join(chosen, "garden backup"), true, nil
	}
	os.MkdirAll(ta.env.Documents, 0o700)
	// Cancel: nothing saved, and no folder made anywhere.
	ta.askSave = func(dir, name string) (string, bool, error) {
		startedIn = append(startedIn, dir)
		return "", false, nil
	}
	var out map[string]any
	doJSON(t, ta.handler(), "POST", "/api/export", map[string]any{"ids": []string{it.ID}}, 200, &out)
	if out["cancelled"] != true {
		t.Errorf("cancel: %v", out)
	}
	if isDir(ta.exportFolder()) {
		t.Error("a folder was made before Save was clicked")
	}
	ta.askSave = func(dir, name string) (string, bool, error) {
		startedIn = append(startedIn, dir)
		if !strings.HasPrefix(name, "Claude data ") || !strings.HasSuffix(name, ".zip") {
			t.Errorf("suggested name %q", name)
		}
		return filepath.Join(chosen, "garden backup"), true, nil
	}
	// Save: the zip goes into an exports folder made in the chosen place; a second one of the same name gets (2).
	inFolder := filepath.Join(chosen, exportsFolderName)
	for _, want := range []string{"garden backup.zip", "garden backup (2).zip"} {
		res, err := ta.export([]string{it.ID}, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Path != filepath.Join(inFolder, want) || !isFile(res.Path) {
			t.Errorf("saved at %s", res.Path)
		}
	}
	if len(startedIn) != 3 || startedIn[0] != ta.env.Documents || startedIn[1] != ta.env.Documents || startedIn[2] != chosen {
		t.Errorf("Save window started in %v", startedIn)
	}
	// Chosen inside an exports folder: no second one inside it.
	ta.askSave = func(dir, name string) (string, bool, error) { return filepath.Join(inFolder, "again.zip"), true, nil }
	if res, err := ta.export([]string{it.ID}, false); err != nil || res.Path != filepath.Join(inFolder, "again.zip") {
		t.Errorf("saved at %v (%v)", res, err)
	}
}

// In view only mode, Import still says how each file compares with the one here.
func TestImportPreviewComparesInViewOnly(t *testing.T) {
	ta := newTestApp(t)
	soil := ta.find(t, "memory", "soil.md")
	tidy := ta.find(t, "skills", "tidy")
	res, err := ta.export([]string{soil.ID, tidy.ID}, false)
	if err != nil {
		t.Fatal(err)
	}
	write(t, soil.Path, "Changed soil note.\n")
	s, err := ta.openImport(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range s.Entries {
		if e.Status != "blocked" || !strings.Contains(e.Why, "Manage") {
			t.Errorf("%s: %s %s", e.File, e.Status, e.Why)
		}
		got[filepath.Base(e.File)] = e.Compare
	}
	if got["soil.md"] != "changed" || got["SKILL.md"] != "same" || got["run.ps1"] != "same" {
		t.Errorf("compare: %v", got)
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	ta := newTestApp(t)
	var ids []string
	for _, k := range kinds {
		for _, it := range ta.listItems(k) {
			if k != "other" {
				ids = append(ids, it.ID)
			}
		}
	}
	res, err := ta.export(ids, true)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	var sawReadable, sawManifest bool
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if bytes.Contains(b, []byte("SECRET")) {
			t.Errorf("secret in export: %s", f.Name)
		}
		if strings.HasPrefix(f.Name, "readable/") && strings.HasSuffix(f.Name, ".html") && f.Name != "readable/index.html" {
			sawReadable = true
			if bytes.Contains(b, []byte(fakeAccount)) || bytes.Contains(b, []byte(fakeOrg)) {
				t.Errorf("account number in readable page %s", f.Name)
			}
			if bytes.Contains(b, []byte("<script")) {
				t.Error("script in readable page")
			}
		}
		if f.Name == "manifest.json" {
			sawManifest = true
		}
	}
	zr.Close()
	if !sawReadable || !sawManifest {
		t.Fatal("readable pages or manifest missing")
	}

	// Import on "another PC": a new user folder with no Claude files yet, but the same project folder.
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "Projects", "Garden"), 0o755)
	b := newApp(testEnv(other, filepath.Join(other, "program", "settings.json")))
	b.scan()
	z, _ := os.Open(res.Path)
	zp, _ := b.receiveZip(z, 1<<30)
	z.Close()
	s, err := b.openImport(zp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.Entries {
		if e.Status != "blocked" || !strings.Contains(e.Why, "Manage") && !strings.Contains(e.Why, "never") && !strings.Contains(e.Why, "Claude knows") {
			t.Errorf("view only mode must block import: %+v", e)
		}
	}
	set, _ := b.st.Get()
	for _, k := range []string{"skills", "memory", "chats", "projects"} {
		set.Kinds[k] = accManage
	}
	b.st.Save(set, "account")
	s, err = b.openImport(zp)
	if err != nil {
		t.Fatal(err)
	}
	var picks []ImportPick
	for _, e := range s.Entries {
		if strings.HasSuffix(e.File, ".claude.json") && e.Status != "blocked" {
			t.Error(".claude.json must never be imported")
		}
		if strings.Contains(e.File, "plugins") && e.Status != "blocked" {
			t.Error("plugin files must never be imported")
		}
		// Chats and memory of a project that is gone may come back (they live in Claude's folder);
		// only notes inside a project folder need that folder to be there.
		if e.Status == "new" {
			picks = append(picks, ImportPick{I: e.I})
		}
	}
	// Files that can make Claude run programs: marked, and skipped unless ticked on purpose.
	script := filepath.Join(other, ".claude", "skills", "tidy", "scripts", "run.ps1")
	var risky []string
	for _, e := range s.Entries {
		if e.Risky {
			risky = append(risky, filepath.Base(e.File))
		}
	}
	if !strings.Contains(strings.Join(risky, ","), "run.ps1") || !strings.Contains(strings.Join(risky, ","), "settings.json") {
		t.Errorf("risky files not marked: %v", risky)
	}
	r, err := b.applyImport(s.ID, picks)
	if err != nil || len(r.Problems) > 0 {
		t.Fatalf("apply: %v %v", err, r)
	}
	if isFile(script) {
		t.Fatal("a script came in without the tick")
	}
	for i := range picks {
		picks[i].RunsPrograms = true
	}
	r, err = b.applyImport(s.ID, picks)
	if err != nil || len(r.Problems) > 0 {
		t.Fatalf("apply: %v %v", err, r)
	}
	for _, p := range []string{
		filepath.Join(other, ".claude", "skills", "tidy", "scripts", "run.ps1"),
		filepath.Join(other, ".claude", "projects", "C--Fake-Garden", "memory", "soil.md"),
		filepath.Join(other, ".claude", "projects", "C--Fake-Garden", "chat-one.jsonl"),
		filepath.Join(other, ".claude", "projects", "C--Fake-Garden", "chat-two", "subagents", "agent-1.jsonl"),
	} {
		if !isFile(p) {
			t.Errorf("not imported: %s", p)
		}
	}
	// Once more: everything is the same now; a changed file is only replaced when ticked, with a copy kept.
	soil := filepath.Join(other, ".claude", "projects", "C--Fake-Garden", "memory", "soil.md")
	os.WriteFile(soil, []byte("changed here"), 0o644)
	z, _ = os.Open(res.Path)
	zp, _ = b.receiveZip(z, 1<<30)
	z.Close()
	s, _ = b.openImport(zp)
	var soilEntry ImportEntry
	for _, e := range s.Entries {
		if e.File == soil {
			soilEntry = e
		}
	}
	if soilEntry.Status != "changed" {
		t.Fatalf("soil.md status %q", soilEntry.Status)
	}
	r, _ = b.applyImport(s.ID, []ImportPick{{I: soilEntry.I, Replace: false}})
	if got, _ := os.ReadFile(soil); string(got) != "changed here" || r.Skipped != 1 {
		t.Error("replaced without the tick")
	}
	r, _ = b.applyImport(s.ID, []ImportPick{{I: soilEntry.I, Replace: true}})
	if got, _ := os.ReadFile(soil); !strings.Contains(string(got), "sandy") || r.Replaced != 1 || len(b.listCopies(soil)) != 1 {
		t.Error("replace with tick failed or no copy kept")
	}
}

// A zip made by someone else must not be able to write outside Claude's places.
func TestImportRefusesBadPlaces(t *testing.T) {
	ta := newTestApp(t)
	ta.setManage(t)
	for target, want := range map[string]string{
		"{CLAUDE}/../evil.txt":                    "unknown place",
		"{CLAUDE}/skills/../../evil.md":           "unknown place",
		"{CLAUDE}/.credentials.json":              "secret file",
		"{CLAUDE}/plugins/x/SKILL.md":             "never replaced",
		"{CLAUDE}/sessions/1.json":                "never replaced",
		"{HOME}/.claude.json":                     "never replaced",
		"{PATH}/C:/Windows/System32/evil.dll":     "not a Claude file",
		"{PATH}/C:/Windows/../Windows/CLAUDE.md":  "unknown place",
		"{PATH}/\\\\server\\share\\CLAUDE.md":     "unknown place",
		"{WEBMEMORY}/a.md":                        "reading only",
		"{NOPE}/a.md":                             "unknown place",
		"{CLAUDE}/file-history/s1/a.txt":          "",
		"{HOME}/Documents/CLAUDE.md":              "not a project folder Claude knows",
		"{HOME}/AppData/.claude/settings.json":    "not a project folder Claude knows",
		"{PATH}/C:/Windows/.claude/settings.json": "not a project folder Claude knows",
	} {
		p, why := ta.resolve(target)
		if want == "" {
			if why != "" || ta.kindOfTarget(p) != "other" {
				t.Errorf("%s: %q kind %s", target, why, ta.kindOfTarget(p))
			}
			continue
		}
		if !strings.Contains(why, want) {
			t.Errorf("%s: got %q, want %q", target, why, want)
		}
	}
	if _, why := ta.resolve("{HOME}/Projects/Garden/.claude/private/names.txt"); why != "private files are never imported" {
		t.Errorf("private file: %q", why)
	}
	// Names Windows would read as another name, a stream or a device are refused.
	for _, target := range []string{"{CLAUDE}/settings.json.", "{CLAUDE}/settings.json ", "{CLAUDE}/settings.json::$DATA",
		"{CLAUDE}/SETTIN~1.JSO", "{CLAUDE}/skills/NUL/x.md", "{CLAUDE}/con.txt", "{CLAUDE}/projects/x/memory/a.md.",
		"{PATH}/C:/Windows/.claude./settings.json", "{HOME}/Projects/Garden/CLAUDE.md:x"} {
		if _, why := ta.resolve(target); why != "unknown place" {
			t.Errorf("%s: got %q", target, why)
		}
	}
	// Every file of a command, skill, agent or hook can make Claude run things: marked as such.
	for _, p := range []string{filepath.Join(ta.home, ".claude", "commands", "review.md"), filepath.Join(ta.home, ".claude", "skills", "tidy", "SKILL.md"),
		filepath.Join(ta.home, ".claude", "agents", "helper.md"), filepath.Join(ta.home, "Projects", "Garden", ".claude", "skills", "water", "SKILL.md"),
		filepath.Join(ta.home, ".claude", "settings.json"), filepath.Join(ta.home, "Projects", "Garden", ".mcp.json")} {
		if !ta.runsPrograms(p) {
			t.Errorf("not marked: %s", p)
		}
	}
	for _, p := range []string{filepath.Join(ta.home, ".claude", "projects", "C--Fake-Garden", "memory", "soil.md"), filepath.Join(ta.home, ".claude", "CLAUDE.md")} {
		if ta.runsPrograms(p) {
			t.Errorf("marked: %s", p)
		}
	}
	// Notes go into a project folder Claude knows.
	if p, why := ta.resolve("{HOME}/Projects/Garden/CLAUDE.md"); why != "" || p == "" {
		t.Errorf("known project refused: %q", why)
	}
	// A whole zip with a path trick in the manifest.
	zp := filepath.Join(t.TempDir(), "evil.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	w, _ := zw.Create("files/x")
	w.Write([]byte("hi"))
	m := Manifest{Format: exportFormat, FormatVersion: 1, Items: []MItem{{Kind: "memory", Name: "x", Files: []MFile{
		{Zip: "files/x", Target: "{CLAUDE}/../../evil.txt", Size: 2, SHA256: strings.Repeat("a", 64)},
		{Zip: "files/x", Target: "{CLAUDE}/settings.json", Size: 2, SHA256: strings.Repeat("a", 64)},
	}}}}
	mb, _ := json.Marshal(m)
	w, _ = zw.Create("manifest.json")
	w.Write(mb)
	zw.Close()
	f.Close()
	s, err := ta.openImport(zp)
	if err != nil {
		t.Fatal(err)
	}
	if s.Entries[0].Status != "blocked" {
		t.Error("path trick not blocked")
	}
	// Wrong check number: refused when written.
	r, _ := ta.applyImport(s.ID, []ImportPick{{I: 1, Replace: true, RunsPrograms: true}})
	if len(r.Problems) != 1 {
		t.Errorf("bad check number accepted: %+v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(ta.home, ".claude", "settings.json")); !strings.Contains(string(b), "theme") {
		t.Error("settings.json was overwritten by a damaged file")
	}
}

// TestRevealByHand opens File Explorer at a made-up zip in a folder with spaces (set DMC_TRY_REVEAL to run it).
func TestRevealByHand(t *testing.T) {
	dir := os.Getenv("DMC_TRY_REVEAL")
	if dir == "" {
		t.Skip("set DMC_TRY_REVEAL to a folder to try it")
	}
	p := filepath.Join(dir, exportsFolderName, "Claude data test.zip")
	write(t, p, "made-up zip")
	reveal(p)
}
