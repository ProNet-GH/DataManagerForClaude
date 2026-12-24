// SPDX-License-Identifier: GPL-3.0-only
// made_up_files_test.go: writes the made-up Claude files every test uses (never real ones).
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Made-up Claude files for the tests. Nothing here is real data.
const (
	fakeAccount = "11111111-2222-3333-4444-555555555555"
	fakeOrg     = "99999999-8888-7777-6666-555555555555"
)

func write(t testing.TB, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	// Old enough that no chat counts as "open in Claude right now".
	old := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)
	os.Chtimes(path, old, old)
}

func chatLines(cwd, title string, msgs ...string) string {
	q := func(s string) string { return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) }
	var b strings.Builder
	b.WriteString(`{"type":"curious-sprout","sessionId":"x","account":"` + fakeAccount + `","organization":"` + fakeOrg + `"}` + "\n")
	b.WriteString(`{"type":"custom-title","customTitle":"` + q(title) + `"}` + "\n")
	for i, m := range msgs {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		ts := time.Date(2026, 12, 1, 10, i, 0, 0, time.UTC).Format(time.RFC3339)
		if role == "user" {
			b.WriteString(`{"type":"user","timestamp":"` + ts + `","cwd":"` + q(cwd) + `","message":{"role":"user","content":"` + q(m) + `"}}` + "\n")
		} else {
			b.WriteString(`{"type":"assistant","timestamp":"` + ts + `","cwd":"` + q(cwd) + `","message":{"role":"assistant","content":[{"type":"text","text":"` + q(m) +
				`"},{"type":"tool_use","name":"Read","input":{"file_path":"notes.md"}}]}}` + "\n")
			b.WriteString(`{"type":"user","timestamp":"` + ts + `","cwd":"` + q(cwd) + `","message":{"role":"user","content":[{"type":"tool_result","content":"file text for ` + fakeAccount + `"}]}}` + "\n")
		}
	}
	return b.String()
}

// makeFakeHome builds a user folder with Claude Code and Claude app files in it.
func makeFakeHome(t testing.TB, home string) {
	c := filepath.Join(home, ".claude")
	garden := filepath.Join(home, "Projects", "Garden")
	old := filepath.Join(home, "Projects", "OldThing") // not made: a leftover
	write(t, filepath.Join(c, "skills", "hello-world", "SKILL.md"), "---\nname: hello-world\ndescription: Says hello\n---\n\n# Hello\nSay hello to the garden.\n")
	write(t, filepath.Join(c, "skills", "tidy", "SKILL.md"), "---\nname: tidy\n---\nTidy the beds.\n")
	write(t, filepath.Join(c, "skills", "tidy", "scripts", "run.ps1"), "Write-Output 'tidy'\n")
	write(t, filepath.Join(c, "commands", "review.md"), "Review the change.\n")
	write(t, filepath.Join(c, "agents", "helper.md"), "A helper agent.\n")
	write(t, filepath.Join(c, "plugins", "cache", "demo", "demo-plugin", "1.0.0", "skills", "demo-skill", "SKILL.md"), "Plugin skill about the garden.\n")
	// The plugin catalog: a copy of the installed plugin and one that is not installed. Neither is listed.
	write(t, filepath.Join(c, "plugins", "marketplaces", "demo", "plugins", "demo-plugin", "skills", "demo-skill", "SKILL.md"), "Plugin skill about the garden.\n")
	write(t, filepath.Join(c, "plugins", "marketplaces", "demo", "plugins", "other-plugin", "skills", "catalog-skill", "SKILL.md"), "Not installed.\n")
	// A command named like a search word, and a plugin that uses the word many times.
	write(t, filepath.Join(c, "skills", "garden", "SKILL.md"), "Look after the plants.\n")
	write(t, filepath.Join(c, "plugins", "cache", "demo", "demo-plugin", "1.0.0", "skills", "many-gardens", "SKILL.md"), "garden garden garden garden garden\n")
	write(t, filepath.Join(c, "CLAUDE.md"), "# Rules\nBe kind to tomatoes.\n")
	write(t, filepath.Join(c, "settings.json"), "{\n  \"theme\": \"dark\"\n}\n")
	write(t, filepath.Join(c, "hooks", "check.mjs"), "console.log('ok')\n")
	write(t, filepath.Join(c, "sessions", "1234.json"), `{"pid":999999,"sessionId":"aaaa"}`)
	write(t, filepath.Join(c, "sessions", "1234.abcdef.key"), "SECRET-KEY-DO-NOT-SHOW")
	write(t, filepath.Join(c, ".credentials.json"), `{"token":"SECRET-TOKEN"}`)
	write(t, filepath.Join(c, "file-history", "s1", "a.txt"), "older text\n")
	write(t, filepath.Join(c, "plans", "plan.md"), "# A plan\n")
	gp := filepath.Join(c, "projects", "C--Fake-Garden")
	write(t, filepath.Join(gp, "chat-one.jsonl"), chatLines(garden, "Planting tomatoes", "How deep do I plant tomatoes?", "About 10 cm deep, sunflower style.", "Thanks!", "You're welcome."))
	write(t, filepath.Join(gp, "chat-two.jsonl"), chatLines(garden, "Watering plan", "When should I water?", "In the morning."))
	write(t, filepath.Join(gp, "chat-two", "subagents", "agent-1.jsonl"), chatLines(garden, "helper", "sub question", "sub answer"))
	write(t, filepath.Join(gp, "memory", "MEMORY.md"), "- [Soil](soil.md)\n")
	write(t, filepath.Join(gp, "memory", "soil.md"), "The soil is sandy. Add compost.\n")
	op := filepath.Join(c, "projects", "C--Fake-OldThing")
	write(t, filepath.Join(op, "chat-old.jsonl"), chatLines(old, "Old project", "Old question about sunflower", "Old answer."))
	write(t, filepath.Join(op, "memory", "old.md"), "An old note.\n")
	write(t, filepath.Join(garden, "CLAUDE.md"), "# Garden\nNotes for the garden project.\n")
	write(t, filepath.Join(garden, ".claude", "project.md"), "# Garden - project notes\n")
	write(t, filepath.Join(garden, ".claude", "settings.local.json"), "{}\n")
	write(t, filepath.Join(garden, ".claude", "skills", "water", "SKILL.md"), "Water the garden.\n")
	write(t, filepath.Join(garden, ".claude", "private", "names.txt"), "PRIVATE-NAME-LIST\n")
	write(t, filepath.Join(home, ".claude.json"), `{"numStartups":3,"oauthAccount":{"emailAddress":"user@example.com","accountUuid":"`+
		fakeAccount+`"},"userID":"SECRET-USER-NUMBER","mcpServers":{"garden":{"command":"garden.exe","env":{"GARDEN_API_KEY":"SECRET-MCP-KEY"}}},`+
		`"cache":{"slot":{"org":"`+fakeOrg+`"}},"seenAt":{"`+fakeOrg+`":1,"`+fakeAccount+`":2},"passesLastSeenByOrg":{"x":1}}`)
	write(t, filepath.Join(home, "AppData", "Local", "Claude-Data", "claude_desktop_config.json"), `{"preferences":{"keptLaunchLatchedOrganization":"`+
		fakeOrg+`","theme":"dark","lastFolder":"C:\\Fake\\`+fakeAccount+`"},"mcpServers":{"garden":{"command":"garden.exe","env":{"GARDEN_API_KEY":"SECRET-DESKTOP-MCP-KEY"}}}}`)
	write(t, filepath.Join(c, "backups", ".claude.json.backup.1"), `{"userID":"SECRET-BACKUP"}`)
	write(t, filepath.Join(c, "shell-snapshots", "snapshot-bash-1.sh"), "export GARDEN_PASS=SECRET-SHELL\n")
	write(t, filepath.Join(home, "AppData", "Local", "Claude-Data", "logs", "main.log"), "app log line\n")
	write(t, filepath.Join(home, "AppData", "Local", "Claude-Data", "Local State"), "SECRET-APP-KEY")
	write(t, filepath.Join(home, "AppData", "Local", "Claude-Data", "config.json"), `{"oauth:tokenCache":"SECRET-DESKTOP-SIGN-IN"}`)
	write(t, filepath.Join(home, "AppData", "Local", "Claude-Data", "Local Storage", "leveldb", "000003.log"), "SECRET-PAGE-DATA")
}

// TestMakeDemoHome writes the made-up files into DMC_DEMO_HOME, to try the program by hand on them.
func TestMakeDemoHome(t *testing.T) {
	dir := os.Getenv("DMC_DEMO_HOME")
	if dir == "" {
		t.Skip("set DMC_DEMO_HOME to make a demo folder")
	}
	makeFakeHome(t, dir)
	addPlacedChats(t, dir)
}
