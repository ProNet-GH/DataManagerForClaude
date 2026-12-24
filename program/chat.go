// SPDX-License-Identifier: GPL-3.0-only
// chat.go: reads Claude Code chats (one JSON line per message) and turns them into messages for the screen.
package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// A chat file (.jsonl) has one JSON record per line. Only what a person needs to read is kept.
type Msg struct {
	Role   string `json:"role"` // you, claude, tool, note
	Time   string `json:"time,omitempty"`
	Step   string `json:"step,omitempty"`   // what a tool line or note is: use, result, failed, picture
	Tool   string `json:"tool,omitempty"`   // tool name (step "use")
	Text   string `json:"text,omitempty"`   // shown at once
	Detail string `json:"detail,omitempty"` // shown when opened (tool input or result)
}

type ChatMeta struct {
	Title     string
	Cwd       string
	First     string // time of the first message
	Last      string
	Automatic bool     // started by a program (an automatic check), not by a person
	IDs       []string // account and organization numbers found in the file (left out of readable pages)
}

const (
	maxText   = 20000
	maxDetail = 4000
)

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return s + " […]"
}

type rawLine struct {
	Type        string          `json:"type"`
	Timestamp   string          `json:"timestamp"`
	Cwd         string          `json:"cwd"`
	IsMeta      bool            `json:"isMeta"`
	IsSidechain bool            `json:"isSidechain"`
	Summary     string          `json:"summary"`
	CustomTitle string          `json:"customTitle"`
	AITitle     string          `json:"aiTitle"`
	Message     json.RawMessage `json:"message"`
	Account     string          `json:"account"`
	Org         string          `json:"organization"`
	AccountUUID string          `json:"accountUuid"`
	OrgUUID     string          `json:"organizationUuid"`
	UserID      string          `json:"userID"`
	Entrypoint  string          `json:"entrypoint"` // what started Claude: claude-desktop, cli, sdk-py...
}

type rawMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type rawBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input"`
	Content json.RawMessage `json:"content"`
	IsError bool            `json:"is_error"`
}

// lines calls fn for each line (up to limit bytes of file; 0 = all). Very long lines are read whole.
func eachLine(r io.Reader, fn func([]byte) bool) {
	br := bufio.NewReaderSize(r, 1<<16)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 && !fn(line) {
			return
		}
		if err != nil {
			return
		}
	}
}

const maxTitle = 90

// tidyTitle puts a title on one line and cuts a long one.
func tidyTitle(t string) string {
	t = strings.Join(strings.Fields(t), " ")
	if len(t) > maxTitle {
		t = strings.TrimSuffix(cut(t, maxTitle), " […]") + "…"
	}
	return t
}

// readChatMeta reads the start of a chat for its title and folder, and the whole file for IDs only when asked.
func readChatMeta(path string) ChatMeta {
	var m ChatMeta
	f, err := os.Open(path)
	if err != nil {
		return m
	}
	defer f.Close()
	var firstUser, summary, custom string
	ids := map[string]bool{}
	handle := func(b []byte, head bool) bool {
		var l rawLine
		if json.Unmarshal(b, &l) != nil {
			return true
		}
		for _, v := range []string{l.Account, l.Org, l.AccountUUID, l.OrgUUID, l.UserID} {
			if len(v) >= 8 {
				ids[v] = true
			}
		}
		if m.Cwd == "" && l.Cwd != "" {
			m.Cwd = l.Cwd
		}
		if strings.HasPrefix(l.Entrypoint, "sdk") {
			m.Automatic = true
		}
		// The last title wins: a chat renamed later gets a new title line further down.
		if l.CustomTitle != "" {
			custom = l.CustomTitle
		} else if l.AITitle != "" && custom == "" {
			custom = l.AITitle
		}
		if l.Type == "summary" && l.Summary != "" && summary == "" {
			summary = l.Summary
		}
		if l.Timestamp != "" {
			if m.First == "" {
				m.First = l.Timestamp
			}
			m.Last = l.Timestamp
		}
		if head && firstUser == "" && l.Type == "user" && !l.IsMeta && !l.IsSidechain {
			var rm rawMessage
			if json.Unmarshal(l.Message, &rm) == nil {
				t := strings.TrimSpace(firstText(rm.Content))
				if t != "" && !strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "[Request interrupted") {
					firstUser = t
				}
			}
		}
		return true
	}
	// Only the start and the end of a chat are read: big chats are tens of MB.
	const part = 256 << 10
	eachLine(io.LimitReader(f, part), func(b []byte) bool { return handle(b, true) })
	if fi, err := f.Stat(); err == nil && fi.Size() > 2*part {
		if _, err := f.Seek(fi.Size()-part, io.SeekStart); err == nil {
			first := true
			eachLine(f, func(b []byte) bool {
				if first { // most likely half a line
					first = false
					return true
				}
				return handle(b, false)
			})
		}
	}
	switch {
	case custom != "":
		m.Title = custom
	case summary != "":
		m.Title = summary
	default:
		m.Title = firstUser
	}
	m.Title = tidyTitle(m.Title)
	for k := range ids {
		m.IDs = append(m.IDs, k)
	}
	return m
}

func firstText(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var blocks []rawBlock
	if json.Unmarshal(content, &blocks) == nil {
		for _, b := range blocks {
			if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
				return b.Text
			}
		}
	}
	return ""
}

func resultText(c json.RawMessage) string {
	var s string
	if json.Unmarshal(c, &s) == nil {
		return s
	}
	var blocks []rawBlock
	if json.Unmarshal(c, &blocks) == nil {
		var parts []string
		for _, b := range blocks {
			switch b.Type {
			case "text":
				parts = append(parts, b.Text)
			case "image":
				parts = append(parts, "[picture]")
			}
		}
		return strings.Join(parts, "\n")
	}
	return string(c)
}

// readChat turns a chat file into messages. It also returns IDs to leave out of readable pages.
func readChat(path string) ([]Msg, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	var out []Msg
	ids := map[string]bool{}
	eachLine(f, func(b []byte) bool {
		var l rawLine
		if json.Unmarshal(b, &l) != nil {
			return true
		}
		for _, v := range []string{l.Account, l.Org, l.AccountUUID, l.OrgUUID, l.UserID} {
			if len(v) >= 8 {
				ids[v] = true
			}
		}
		if (l.Type != "user" && l.Type != "assistant") || l.IsSidechain {
			return true
		}
		var rm rawMessage
		if json.Unmarshal(l.Message, &rm) != nil {
			return true
		}
		var s string
		if json.Unmarshal(rm.Content, &s) == nil {
			if strings.TrimSpace(s) == "" {
				return true
			}
			role := "you"
			if l.Type == "assistant" {
				role = "claude"
			}
			if l.IsMeta || strings.HasPrefix(strings.TrimSpace(s), "<") {
				role = "note"
			}
			out = append(out, Msg{Role: role, Time: l.Timestamp, Text: cut(s, maxText)})
			return true
		}
		var blocks []rawBlock
		if json.Unmarshal(rm.Content, &blocks) != nil {
			return true
		}
		for _, bl := range blocks {
			switch bl.Type {
			case "text":
				if strings.TrimSpace(bl.Text) == "" {
					continue
				}
				role := "you"
				if l.Type == "assistant" {
					role = "claude"
				} else if l.IsMeta || strings.HasPrefix(strings.TrimSpace(bl.Text), "<") {
					role = "note"
				}
				out = append(out, Msg{Role: role, Time: l.Timestamp, Text: cut(bl.Text, maxText)})
			case "tool_use":
				out = append(out, Msg{Role: "tool", Time: l.Timestamp, Step: "use", Tool: bl.Name, Detail: cut(prettyJSON(bl.Input), maxDetail)})
			case "tool_result":
				step := "result"
				if bl.IsError {
					step = "failed"
				}
				out = append(out, Msg{Role: "tool", Time: l.Timestamp, Step: step, Detail: cut(resultText(bl.Content), maxDetail)})
			case "image":
				out = append(out, Msg{Role: "note", Time: l.Timestamp, Step: "picture"})
			}
		}
		return true
	})
	var list []string
	for k := range ids {
		list = append(list, k)
	}
	return out, list, nil
}

// stepTitle: the heading of a tool step on a readable page.
func stepTitle(m Msg) string {
	switch m.Step {
	case "use":
		return tr("chat.used", "name", m.Tool)
	case "failed":
		return tr("chat.resultFailed")
	}
	return tr("chat.result")
}

func prettyJSON(r json.RawMessage) string {
	var v any
	if json.Unmarshal(r, &v) != nil {
		return string(r)
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// scrub replaces account and organization numbers in text that leaves the program as a readable page.
func scrub(s string, ids []string) string {
	for _, id := range ids {
		if id != "" {
			s = strings.ReplaceAll(s, id, tr("page.numberLeftOut"))
		}
	}
	return s
}
