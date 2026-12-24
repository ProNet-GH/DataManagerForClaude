// SPDX-License-Identifier: GPL-3.0-only
// texts.go: every text the program shows, in every language. The code holds only the names of the texts.
//
// texts/en.json is the master. A new language is one more file there: it is found by its name (sv.json), and the
// choice in Settings is made from the files. A text missing in a language is shown in English.
package main

import (
	"embed"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync/atomic"
)

//go:embed texts/*.json
var textFiles embed.FS

var allTexts = readTexts() // language code -> text name -> text

var chosen atomic.Value // the language code in use

func readTexts() map[string]map[string]string {
	all := map[string]map[string]string{}
	files, _ := textFiles.ReadDir("texts")
	for _, f := range files {
		b, err := textFiles.ReadFile("texts/" + f.Name())
		texts := map[string]string{}
		if err == nil && json.Unmarshal(b, &texts) == nil {
			all[strings.TrimSuffix(f.Name(), ".json")] = texts
		}
	}
	return all
}

// setLanguage: the user's own choice, or the first language of the computer the program has; else English.
func setLanguage(own string, computer []string) {
	if _, ok := allTexts[own]; ok {
		chosen.Store(own)
		return
	}
	for _, want := range computer {
		if code := findLanguage(want); code != "" {
			chosen.Store(code)
			return
		}
	}
	chosen.Store("en")
}

// findLanguage: sv-SE gives sv, and pt-PT gives pt-BR (the same language from another country). "" = not there.
func findLanguage(want string) string {
	if _, ok := allTexts[want]; ok {
		return want
	}
	base := strings.ToLower(strings.SplitN(want, "-", 2)[0])
	for code := range allTexts {
		if strings.SplitN(code, "-", 2)[0] == base {
			return code
		}
	}
	return ""
}

func languageNow() string {
	if code, ok := chosen.Load().(string); ok {
		return code
	}
	return "en"
}

// textDirection: ltr, or rtl for languages written from right to left.
func textDirection() string {
	if tr("languageDirection") == "rtl" {
		return "rtl"
	}
	return "ltr"
}

// tr gives a text in the chosen language. Its {places} are filled from pairs: name, value, name, value...
func tr(key string, fill ...string) string {
	t := allTexts[languageNow()][key]
	if t == "" {
		t = allTexts["en"][key]
	}
	if t == "" {
		return key
	}
	if len(fill) == 0 {
		return t
	}
	pairs := make([]string, 0, len(fill))
	for i := 0; i+1 < len(fill); i += 2 {
		pairs = append(pairs, "{"+fill[i]+"}", own(fill[i+1]))
	}
	return strings.NewReplacer(pairs...).Replace(t)
}

// own: a name, path or date in our letters keeps its own direction inside a text written from right to left.
func own(value string) string {
	if textDirection() == "rtl" && strings.ContainsAny(strings.ToLower(value), "abcdefghijklmnopqrstuvwxyz-:") {
		return "\u2068" + value + "\u2069"
	}
	return value
}

// say makes an error the user sees: a text by its name, put in the chosen language when it is shown.
func say(key string, fill ...string) error { return textError{key, fill} }

type textError struct {
	key  string
	fill []string
}

func (e textError) Error() string { return tr(e.key, e.fill...) }

// apiTexts sends the window its texts, and the languages there are, each with its English and its own name,
// A to Z by the English one.
func (a *App) apiTexts(w http.ResponseWriter, r *http.Request) (any, error) {
	type language struct {
		Code    string `json:"code"`
		Name    string `json:"name"`
		English string `json:"english"`
	}
	list := []language{}
	for code, texts := range allTexts {
		list = append(list, language{code, texts["languageName"], texts["languageNameInEnglish"]})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].English < list[j].English })
	texts := map[string]string{}
	for _, code := range []string{"en", languageNow()} {
		for key, t := range allTexts[code] {
			if t != "" && !strings.HasPrefix(key, "setup.") {
				texts[key] = t
			}
		}
	}
	return map[string]any{"language": languageNow(), "rightToLeft": textDirection() == "rtl", "languages": list, "texts": texts}, nil
}
