// SPDX-License-Identifier: GPL-3.0-only
// privacy_test.go: tests that secret files and account numbers stay hidden.
package main

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

// The Claude app's sign-ins, page data and copies of the shell's settings are never listed, opened or exported.
func TestSignInDataHidden(t *testing.T) {
	ta := newTestApp(t)
	for _, it := range ta.index().order {
		low := strings.ToLower(it.Path)
		if strings.Contains(low, "local storage") || strings.Contains(low, "shell-snapshots") || filepath.Base(low) == "config.json" {
			t.Errorf("listed: %s", it.Path)
		}
	}
	ta.find(t, "other", "logs") // the app's other folders are still shown
	desk := filepath.Join(ta.home, "AppData", "Local", "Claude-Data")
	for _, p := range []string{filepath.Join(desk, "config.json"), filepath.Join(desk, "Local Storage", "leveldb", "000003.log"),
		filepath.Join(ta.home, ".claude", "shell-snapshots", "snapshot-bash-1.sh")} {
		if !isSecret(p) {
			t.Errorf("not secret: %s", p)
		}
	}
	// Export everything that can be exported: no secret in the zip, and no account file.
	var ids []string
	for _, k := range kinds {
		for _, it := range ta.listItems(k) {
			ids = append(ids, it.ID)
		}
	}
	res, err := ta.export(ids, false)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	deskInZip := false
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if bytes.Contains(b, []byte("SECRET")) || bytes.Contains(b, []byte("PRIVATE-NAME-LIST")) || strings.Contains(f.Name, ".claude.json") ||
			strings.Contains(f.Name, "/private/") {
			t.Errorf("in the export: %s", f.Name)
		}
		if strings.HasSuffix(f.Name, "claude_desktop_config.json") {
			deskInZip = true
			if bytes.Contains(b, []byte(fakeOrg)) || bytes.Contains(b, []byte(fakeAccount)) || !bytes.Contains(b, []byte(`"theme": "dark"`)) {
				t.Errorf("desktop settings in the zip: %s", b)
			}
		}
	}
	if !deskInZip {
		t.Error("the desktop app's settings are not in the export")
	}
	// The files are shown with every account number hidden, also numbers used as names.
	h := ta.handler()
	for _, name := range []string{".claude.json", "claude_desktop_config.json"} {
		var kind string
		var id string
		for _, k := range kinds {
			for _, it := range ta.listItems(k) {
				if it.Name == name {
					kind, id = k, it.ID
				}
			}
		}
		if id == "" {
			t.Fatalf("%s not listed", name)
		}
		var f map[string]any
		doJSON(t, h, "GET", "/api/file?id="+id, nil, 200, &f)
		c, _ := f["content"].(string)
		if c == "" || strings.Contains(c, fakeOrg) || strings.Contains(c, fakeAccount) || strings.Contains(c, "SECRET") || f["hidden"] == nil || f["editable"] == true {
			t.Errorf("%s (%s) shown as: %v", name, kind, f)
		}
		if name == ".claude.json" && (!strings.Contains(c, "(hidden number 1)") || !strings.Contains(c, "(hidden number 2)") || !strings.Contains(c, `"numStartups": 3`)) {
			t.Errorf("numbers used as names not hidden apart: %s", c)
		}
	}
	// A private file is shown, with a note.
	var pf map[string]any
	pid := ""
	for _, it := range ta.listItems("projects") {
		if strings.HasSuffix(it.Path, `private\names.txt`) {
			pid = it.ID
		}
	}
	if pid == "" {
		t.Fatalf("private file not listed: %s", names(ta.listItems("projects")))
	}
	doJSON(t, h, "GET", "/api/file?id="+pid, nil, 200, &pf)
	if pf["content"] != "PRIVATE-NAME-LIST\n" || pf["hidden"] == nil {
		t.Errorf("private file: %v", pf)
	}
	// Search never finds what is hidden.
	for _, q := range []string{"user@example.com", "SECRET", fakeOrg} {
		if hits, _ := ta.search(q); len(hits) != 0 {
			t.Errorf("search %q found %+v", q, hits)
		}
	}
}

func TestSecretNames(t *testing.T) {
	for _, n := range []string{".credentials.json", "1234.abcdef.key", "Local State", "Cookies", ".env", "api_token.json", "server.pem"} {
		if !isSecret(n) {
			t.Errorf("%s should be secret", n)
		}
	}
	for _, n := range []string{"feedback_save_tokens.md", "SKILL.md", "settings.json", "token-counter.ps1", "MEMORY.md"} {
		if isSecret(n) {
			t.Errorf("%s should not be secret", n)
		}
	}
}
