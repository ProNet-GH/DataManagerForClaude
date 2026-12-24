// SPDX-License-Identifier: GPL-3.0-only
// texts_test.go: every text the code asks for is there, none is left over, and the language choice works.
package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// readAll joins the code files that match the patterns (without the tests).
func readAll(t *testing.T, patterns ...string) string {
	t.Helper()
	var b strings.Builder
	for _, p := range patterns {
		files, _ := filepath.Glob(p)
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			c, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(c)
		}
	}
	return b.String()
}

func TestEveryTextIsThere(t *testing.T) {
	code := readAll(t, "*.go", "screens/*.js", "screens/*.html", "../setup/*.cs")
	english := allTexts["en"]
	has := func(key string) bool { return english[key] != "" || english[key+".other"] != "" }
	for _, re := range []string{`\btr[nx]?\('([\w.]+)'[,)]`, `\b(?:tr|say)\("([\w.]+)"[,)]`, `data-(?:text|title)="([\w.]+)"`, `"(setup\.\w+)"`} {
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(code, -1) {
			if !has(m[1]) {
				t.Errorf("the code asks for a text that is not in en.json: %s", m[1])
			}
		}
	}
	// Names the code puts together: 'group.' + word.
	made := []string{"kind.", "group.", "note.", "big.", "unit.", "place.", "folder."}
	for key := range english {
		base := regexp.MustCompile(`\.(one|other)$`).ReplaceAllString(key, "")
		if strings.Contains(code, "'"+base+"'") || strings.Contains(code, `"`+base+`"`) {
			continue
		}
		found := false
		for _, m := range made {
			word := strings.TrimSuffix(strings.TrimPrefix(base, m), "Hint")
			found = found || strings.HasPrefix(base, m) && (strings.Contains(code, "'"+word+"'") || strings.Contains(code, `"`+word+`"`) || strings.Contains(code, word+":"))
		}
		if !found {
			t.Errorf("this text is not used any more: %s", key)
		}
	}
}

func TestLanguageChoice(t *testing.T) {
	defer setLanguage("en", nil)
	allTexts["xx-BR"] = map[string]string{"nav.settings": "Xsettings", "zip.manifestBad": "bad: {reason}"}
	defer delete(allTexts, "xx-BR")
	for _, c := range []struct {
		own      string
		computer []string
		want     string
	}{
		{"xx-BR", []string{"en-GB"}, "xx-BR"},
		{"", []string{"xx-PT", "en-US"}, "xx-BR"},
		{"", []string{"en-US", "xx-BR"}, "en"},
		{"", []string{"zz", "xx-BR"}, "xx-BR"},
		{"gone", nil, "en"},
	} {
		setLanguage(c.own, c.computer)
		if got := languageNow(); got != c.want {
			t.Errorf("own %q, computer %v: %s, not %s", c.own, c.computer, got, c.want)
		}
	}
	setLanguage("xx-BR", nil)
	if got := tr("nav.settings"); got != "Xsettings" {
		t.Errorf("translated: %s", got)
	}
	if got := tr("nav.overview"); got != "Overview" {
		t.Errorf("a missing text must be shown in English: %s", got)
	}
	// What is filled in is never filled in again.
	if got := say("zip.manifestBad", "reason", "{reason} x").Error(); got != "bad: {reason} x" {
		t.Errorf("filled in: %s", got)
	}
}

func TestEveryLanguageHasItsName(t *testing.T) {
	names := map[string]string{}
	for code, texts := range allTexts {
		name := texts["languageName"]
		if name == "" || names[name] != "" {
			t.Errorf("%s: name %q (also %q)", code, name, names[name])
		}
		names[name] = code
		if english := texts["languageNameInEnglish"]; english == "" || code != "en" && english == "English" {
			t.Errorf("%s: English name %q", code, english)
		}
	}
	if allTexts["en"] == nil {
		t.Fatal("no English texts")
	}
}

func TestSavedLanguage(t *testing.T) {
	defer setLanguage("en", nil)
	allTexts["xx"] = map[string]string{"languageName": "Xx"}
	defer delete(allTexts, "xx")
	home := t.TempDir()
	env := testEnv(home, filepath.Join(home, "program", "settings.json"))
	st := newSettingsStore(env)
	s, _ := st.Get()
	s.Language = "xx"
	if err := st.Save(s, "account"); err != nil {
		t.Fatal(err)
	}
	setLanguage("en", nil)
	if again, _ := newSettingsStore(env).Get(); again.Language != "xx" || languageNow() != "xx" {
		t.Errorf("after a new start: %q, in use %s", again.Language, languageNow())
	}
	s.Language = "../en"
	st.Save(s, "account")
	if got, _ := st.Get(); got.Language != "" || languageNow() != "en" {
		t.Errorf("an unknown language: %q, in use %s", got.Language, languageNow())
	}
}

func TestRightToLeft(t *testing.T) {
	defer setLanguage("en", nil)
	for _, code := range []string{"ar", "fa"} {
		setLanguage(code, nil)
		page := chatHTML("Planting tomatoes", "Garden", time.Now(), []Msg{{Role: "you", Text: "How deep?"}}, nil)
		for _, want := range []string{`dir="rtl"`, "<bdi>Planting tomatoes</bdi>", "<bdi>Garden</bdi>", "<div dir=auto class="} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: the exported chat page has no %s", code, want)
			}
		}
		if own(`C:\Garden`) != "\u2068C:\\Garden\u2069" || own("2026-12-23") != "\u20682026-12-23\u2069" || own("12") != "12" {
			t.Errorf("%s: names do not keep their own direction", code)
		}
	}
	setLanguage("en", nil)
	if own("Garden") != "Garden" {
		t.Error("English: names must stay as they are")
	}
}
