// SPDX-License-Identifier: GPL-3.0-only
// env.go: where Claude keeps its files on this PC, which files are secret, and hiding account numbers.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Env holds every place the program reads or writes. Tests point Home at a folder of made-up files.
type Env struct {
	Home           string // the user's profile folder
	Claude         string // Claude Code's folder (~\.claude, or CLAUDE_CONFIG_DIR)
	ClaudeJSON     string // ~\.claude.json (Claude Code's own live settings; view only)
	DesktopData    []string
	OwnData        string   // %LOCALAPPDATA%\DataManagerForClaude: copies, imports, web memory (private to the user)
	Languages      []string // the languages of this Windows account, the preferred one first
	UserSettings   string   // %APPDATA%\DataManagerForClaude\settings.json ("Only for my account")
	SharedSettings string   // <program folder>\settings.json ("For all users of this PC")
	Documents      string
}

func realEnv() *Env {
	home, _ := os.UserHomeDir()
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		local = filepath.Join(home, "AppData", "Local")
	}
	roaming := os.Getenv("APPDATA")
	if roaming == "" {
		roaming = filepath.Join(home, "AppData", "Roaming")
	}
	claude := filepath.Join(home, ".claude")
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" && filepath.IsAbs(d) {
		claude = d
	}
	exe, _ := os.Executable()
	e := &Env{
		Home:           home,
		Claude:         claude,
		ClaudeJSON:     filepath.Join(home, ".claude.json"),
		OwnData:        filepath.Join(local, "DataManagerForClaude"),
		UserSettings:   filepath.Join(roaming, "DataManagerForClaude", "settings.json"),
		SharedSettings: filepath.Join(filepath.Dir(exe), "settings.json"),
		Documents:      filepath.Join(home, "Documents"),
		Languages:      windowsLanguages(),
	}
	for _, d := range []string{filepath.Join(local, "Claude-Data"), filepath.Join(roaming, "Claude")} {
		if isDir(d) {
			e.DesktopData = append(e.DesktopData, d)
		}
	}
	return e
}

// testEnv: everything below one folder (used by --home and the tests).
func testEnv(home, shared string) *Env {
	e := &Env{
		Home:           home,
		Claude:         filepath.Join(home, ".claude"),
		ClaudeJSON:     filepath.Join(home, ".claude.json"),
		OwnData:        filepath.Join(home, "AppData", "Local", "DataManagerForClaude"),
		UserSettings:   filepath.Join(home, "AppData", "Roaming", "DataManagerForClaude", "settings.json"),
		SharedSettings: shared,
		Documents:      filepath.Join(home, "Documents"),
	}
	if d := filepath.Join(home, "AppData", "Local", "Claude-Data"); isDir(d) {
		e.DesktopData = append(e.DesktopData, d)
	}
	return e
}

// isAccountFile: Claude Code's own settings file (.claude.json) and its backups. They hold the account's email
// and numbers: shown with those values hidden, and never exported.
func isAccountFile(p string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.Base(p)), ".claude.json")
}

// isDesktopConfig: the Claude desktop app's settings file. It holds the organization's number and can hold keys for
// tools (MCP): shown and exported with those values hidden.
func isDesktopConfig(p string) bool {
	if !strings.EqualFold(filepath.Base(p), "claude_desktop_config.json") {
		return false
	}
	for _, d := range desktopRoots {
		if within(d, p) {
			return true
		}
	}
	return false
}

// isMaskedFile: files shown (and, for the desktop app's settings, exported) with account values hidden.
func isMaskedFile(p string) bool { return isAccountFile(p) || isDesktopConfig(p) }

// isPrivateNote: files in a ".claude\private" folder (lists of real names, private copies). Shown, never exported
// or imported.
func isPrivateNote(p string) bool {
	parts := strings.Split(strings.ToLower(filepath.ToSlash(filepath.Clean(p))), "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == ".claude" && parts[i+1] == "private" {
			return true
		}
	}
	return false
}

var hiddenKeyWords = []string{"oauth", "account", "email", "userid", "apikey", "api_key", "token", "secret", "password",
	"credential", "organization", "orguuid", "orgid", "org_id"}

const (
	hiddenValue = "(hidden by Data Manager for Claude)"
	hiddenID    = "(hidden number)"
)

// accountNumber: the long numbers (UUIDs) Claude uses for accounts, organizations and devices.
var accountNumber = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// hideAccountValues: the JSON again, with every value whose name speaks of an account, email or key hidden.
// A file that is not valid JSON is not shown at all (false).
func hideAccountValues(b []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return "", false
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	n := 0
	if enc.Encode(hideIn(v, &n)) != nil {
		return "", false
	}
	return out.String(), true
}

// hideIn: values whose name speaks of an account, email or key are hidden, and so is every account number, also
// where a number is used as a name (each such name gets its own count, so names stay apart).
func hideIn(v any, n *int) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			lk := strings.ToLower(k)
			hide := lk == "org" || strings.HasSuffix(lk, "byorg")
			for _, w := range hiddenKeyWords {
				if strings.Contains(lk, w) {
					hide = true
					break
				}
			}
			if accountNumber.MatchString(k) {
				*n++
				k = accountNumber.ReplaceAllString(k, fmt.Sprintf("(hidden number %d)", *n))
			}
			if hide {
				out[k] = hiddenValue
			} else {
				out[k] = hideIn(x, n)
			}
		}
		return out
	case []any:
		for i := range t {
			t[i] = hideIn(t[i], n)
		}
	case string:
		return accountNumber.ReplaceAllString(t, hiddenID)
	}
	return v
}

func isDir(p string) bool  { fi, err := os.Stat(p); return err == nil && fi.IsDir() }
func isFile(p string) bool { fi, err := os.Stat(p); return err == nil && fi.Mode().IsRegular() }

// within: true when p is base itself or inside it (both cleaned, case-insensitive like Windows).
func within(base, p string) bool {
	if base == "" {
		return false
	}
	b := strings.ToLower(filepath.Clean(base))
	q := strings.ToLower(filepath.Clean(p))
	return q == b || strings.HasPrefix(q, strings.TrimRight(b, `\/`)+string(filepath.Separator))
}

// desktopRoots: the Claude desktop app's folders (set when the program starts), where some plainly named files hold
// the app's sign-in or device numbers.
var desktopRoots []string

// Folders where a browser (and so the Claude desktop app) keeps sign-ins and page data, and Claude Code folders
// that can hold copies of the shell's settings and its secret values. Nothing inside them is ever shown.
var secretFolders = map[string]bool{"local storage": true, "session storage": true, "indexeddb": true, "blob_storage": true,
	"webstorage": true, "shared_proto_db": true, "service worker": true, "shell-snapshots": true, "session-env": true}

// isSecret: files that hold sign-ins or keys. They are never listed, shown, exported or imported.
func isSecret(name string) bool {
	clean := filepath.Clean(name)
	for _, part := range strings.Split(strings.ToLower(filepath.ToSlash(clean)), "/") {
		if secretFolders[part] {
			return true
		}
	}
	n := strings.ToLower(filepath.Base(name))
	for _, d := range desktopRoots {
		if within(d, clean) {
			switch n {
			case "config.json", "ant-did", "ant-device-registry.json":
				return true
			}
		}
	}
	switch n {
	case ".credentials.json", "credentials.json", "local state", "cookies", "cookies-journal", "login data",
		"login data-journal", "login data for account", "web data", "web data-journal", "trust tokens",
		"trust tokens-journal", ".netrc", ".npmrc", ".pypirc", "id_rsa", "id_ed25519", "id_ecdsa":
		return true
	}
	for _, ext := range []string{".key", ".pem", ".pfx", ".p12", ".jks", ".keystore", ".gpg", ".kdbx"} {
		if strings.HasSuffix(n, ext) {
			return true
		}
	}
	if n == ".env" || strings.HasPrefix(n, ".env.") {
		return true
	}
	// Words in the name count only for data files, so a note such as "save-tokens.md" or a script stays visible.
	switch filepath.Ext(n) {
	case "", ".json", ".dat", ".bin", ".db", ".sqlite", ".txt", ".cfg", ".conf", ".ini", ".yaml", ".yml", ".toml", ".xml":
		for _, w := range []string{"credential", "secret", "token", "password", "oauth", "apikey", "api_key", "api-key"} {
			if strings.Contains(n, w) {
				return true
			}
		}
	}
	return false
}
