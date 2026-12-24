// SPDX-License-Identifier: GPL-3.0-only
// settings.go: the settings file: defaults, where it is kept, and saving it safely.
package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// The kinds of Claude data, in the order the program shows them.
var kinds = []string{"skills", "memory", "chats", "projects", "other"}

// Access per kind: "off" (not read at all), "view", or "manage" (edit and delete). "other" is never more than view.
const (
	accOff    = "off"
	accView   = "view"
	accManage = "manage"
)

type Settings struct {
	SettingsVersion int               `json:"settingsVersion"`
	Location        string            `json:"location,omitempty"` // shared file only: "all" or "account" (default for accounts without their own file)
	Kinds           map[string]string `json:"kinds"`
	ExtraFolders    []string          `json:"extraFolders"`
	KeepCopiesDays  int               `json:"keepCopiesDays"`
	ExportFolder    string            `json:"exportFolder"`
	ReadablePages   bool              `json:"readablePages"`
	Language        string            `json:"language"` // "" = the same as the computer, else a code like sv
	Theme           string            `json:"theme"`    // system, light, dark
	Window          string            `json:"window"`   // app (own window) or tab
}

func defaultSettings() Settings {
	s := Settings{SettingsVersion: 1, Kinds: map[string]string{}, KeepCopiesDays: 30, ReadablePages: true, Theme: "system", Window: "app",
		ExtraFolders: []string{}}
	for _, k := range kinds {
		s.Kinds[k] = accView // view only at first
	}
	return s
}

// clean fixes anything missing or out of range, so a hand-edited file never breaks the program.
func (s *Settings) clean() {
	d := defaultSettings()
	if s.Kinds == nil {
		s.Kinds = map[string]string{}
	}
	for _, k := range kinds {
		switch s.Kinds[k] {
		case accOff, accView, accManage:
		default:
			s.Kinds[k] = d.Kinds[k]
		}
	}
	if s.Kinds["other"] == accManage {
		s.Kinds["other"] = accView
	}
	for k := range s.Kinds {
		if !contains(kinds, k) {
			delete(s.Kinds, k)
		}
	}
	if s.KeepCopiesDays < 1 || s.KeepCopiesDays > 3650 {
		s.KeepCopiesDays = d.KeepCopiesDays
	}
	if _, ok := allTexts[s.Language]; !ok {
		s.Language = ""
	}
	if s.Theme != "light" && s.Theme != "dark" {
		s.Theme = "system"
	}
	if s.Window != "tab" {
		s.Window = "app"
	}
	var ex []string
	for _, f := range s.ExtraFolders {
		if f != "" && filepath.IsAbs(f) && len(ex) < 50 {
			ex = append(ex, filepath.Clean(f))
		}
	}
	s.ExtraFolders = ex
	if s.ExtraFolders == nil {
		s.ExtraFolders = []string{}
	}
	if s.ExportFolder != "" && !filepath.IsAbs(s.ExportFolder) {
		s.ExportFolder = ""
	}
	s.SettingsVersion = 1
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// SettingsStore: the user's own file wins; otherwise the shared file in the program folder.
type SettingsStore struct {
	mu  sync.Mutex
	env *Env
	cur Settings
	// where: "account" when the user's own file is used, "all" when the shared one is.
	where string
	own   bool // the values come from the user's own file (not from the shared one, which other accounts can change)
}

// OwnFile: do the settings come from this account's own file?
func (st *SettingsStore) OwnFile() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.own
}

func loadJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(b) > 1<<20 {
		return errors.New("settings file too big")
	}
	return json.Unmarshal(b, v)
}

func newSettingsStore(env *Env) *SettingsStore {
	st := &SettingsStore{env: env}
	st.reload()
	return st
}

func (st *SettingsStore) reload() {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := defaultSettings()
	shared := defaultSettings() // values missing from the file keep their defaults
	sharedOK := loadJSON(st.env.SharedSettings, &shared) == nil
	st.own = false
	if loadJSON(st.env.UserSettings, &s) == nil {
		st.where = "account"
		st.own = true
	} else if sharedOK && shared.Location == "account" {
		// Setup chose "Only for my account": start from the shared values; the first save makes the user's own file.
		s = shared
		st.where = "account"
	} else if sharedOK {
		s = shared
		st.where = "all"
	} else {
		// No shared file (the setup makes one): settings go in the user's own folder.
		st.where = "account"
	}
	s.Location = ""
	s.clean()
	st.cur = s
	setLanguage(s.Language, st.env.Languages)
}

func (st *SettingsStore) Get() (Settings, string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	c := st.cur
	c.Kinds = map[string]string{}
	for k, v := range st.cur.Kinds {
		c.Kinds[k] = v
	}
	c.ExtraFolders = append([]string{}, st.cur.ExtraFolders...)
	return c, st.where
}

func (st *SettingsStore) Access(kind string) string {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.cur.Kinds[kind]
}

// Save writes the settings where the user chose. Moving to "all" removes the user's own file;
// moving to "account" writes the user's own file and leaves the shared one for other accounts.
func (st *SettingsStore) Save(s Settings, where string) error {
	s.clean()
	s.Location = ""
	if where != "all" {
		where = "account"
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	if where == "account" {
		if err := os.MkdirAll(filepath.Dir(st.env.UserSettings), 0o700); err != nil {
			return err
		}
		if err := writeFileAtomic(st.env.UserSettings, b); err != nil {
			return err
		}
	} else {
		s2 := s
		s2.Location = "all"
		b2, _ := json.MarshalIndent(s2, "", "  ")
		// Written in place: normal accounts may change this one file, not create files in the program folder.
		if err := os.WriteFile(st.env.SharedSettings, b2, 0o644); err != nil {
			return say("problem.sharedNotSaved", "reason", err.Error())
		}
		_ = os.Remove(st.env.UserSettings)
	}
	st.mu.Lock()
	st.cur = s
	st.where = where
	st.own = where == "account"
	st.mu.Unlock()
	setLanguage(s.Language, st.env.Languages)
	return nil
}

// SharedWritable: can this account change the shared file? (The setup allows it for normal accounts.)
func (st *SettingsStore) SharedWritable() bool {
	f, err := os.OpenFile(st.env.SharedSettings, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// writeFileAtomic writes next to the target, then swaps it in, so a crash never leaves half a file.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".dmc-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
