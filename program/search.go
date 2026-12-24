// SPDX-License-Identifier: GPL-3.0-only
// search.go: searches commands, memory, chats and notes at once.
package main

import (
	"bytes"
	"os"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

type Hit struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Group   string `json:"group"`
	Name    string `json:"name"`
	Snippet string `json:"snippet"`
	// NameOnly: the name holds the words; there is no piece of text to show.
	NameOnly bool `json:"nameOnly"`
	Msg      int  `json:"msg"` // message number in a chat (-1 for files)
	Count    int  `json:"count"`
}

const (
	maxHits     = 400
	maxChatHits = 5 // finds shown per chat; the chat itself shows every place
)

// searchMisses remembers which chats did not hold a word, so searching the same words again (or a longer
// search that starts the same way, like "rel" then "release") skips them. A chat that changes is read again.
type missKey struct {
	mod  int64
	size int64
}

type missList struct {
	mu   sync.Mutex
	word string
	m    map[string]missKey
}

func fileKey(p string) (missKey, bool) {
	fi, err := os.Stat(p)
	if err != nil {
		return missKey{}, false
	}
	return missKey{fi.ModTime().UnixNano(), fi.Size()}, true
}

func (l *missList) has(it *Item) bool {
	now, ok := fileKey(it.Path)
	if !ok {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	k, found := l.m[it.Path]
	return found && k == now
}

// add: remembered with the file as it was before it was searched, so a change made meanwhile is read next time.
func (l *missList) add(it *Item, before missKey) {
	l.mu.Lock()
	l.m[it.Path] = before
	l.mu.Unlock()
}

var lastMisses struct {
	mu   sync.Mutex
	list *missList
}

// searchMisses: the chats known not to hold lq. Kept for the last search only.
func (a *App) searchMisses(lq string) *missList {
	lastMisses.mu.Lock()
	defer lastMisses.mu.Unlock()
	old := lastMisses.list
	l := &missList{word: lq, m: map[string]missKey{}}
	if old != nil && strings.Contains(lq, old.word) {
		old.mu.Lock()
		for k, v := range old.m {
			l.m[k] = v
		}
		old.mu.Unlock()
	}
	lastMisses.list = l
	return l
}

// snippet: the words around a match, on one line.
func snippet(text string, at, n int) string {
	from, to := at-70, at+n+90
	if from < 0 {
		from = 0
	}
	if to > len(text) {
		to = len(text)
	}
	for from > 0 && !utf8.RuneStart(text[from]) {
		from--
	}
	for to < len(text) && !utf8.RuneStart(text[to]) {
		to++
	}
	s := strings.Join(strings.Fields(text[from:to]), " ")
	if from > 0 {
		s = "…" + s
	}
	if to < len(text) {
		s += "…"
	}
	return s
}

// search looks through commands, memory, chats and notes (not "other files", which can be very large).
func (a *App) search(q string) ([]Hit, bool) {
	q = strings.TrimSpace(q)
	if len([]rune(q)) < 2 {
		return []Hit{}, false
	}
	lq := strings.ToLower(q)
	idx := a.index()
	if idx == nil {
		return []Hit{}, false
	}
	var work []*Item
	idx.mu.RLock()
	for _, it := range idx.order {
		if it.Kind != "other" && a.st.Access(it.Kind) != accOff && (it.Type == "text" || it.Type == "chat" || it.Type == "bundle") {
			work = append(work, it)
		}
	}
	idx.mu.RUnlock()
	// Small things first (commands, memory, notes), chats last, so many chat finds never crowd out a command.
	rank := map[string]int{"skills": 0, "memory": 1, "projects": 2, "chats": 3}
	sort.SliceStable(work, func(i, j int) bool { return rank[work[i].Kind] < rank[work[j].Kind] })
	misses := a.searchMisses(lq)
	var mu sync.Mutex
	hits := []Hit{}
	full := false
	jobs := make(chan *Item)
	var wg sync.WaitGroup
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for it := range jobs {
				var before missKey
				if it.Type == "chat" {
					if misses.has(it) {
						continue // this chat did not have these words a moment ago and has not changed since
					}
					before, _ = fileKey(it.Path)
				}
				found := a.searchItem(it, q, lq)
				if len(found) == 0 {
					if it.Type == "chat" && before.size > 0 {
						misses.add(it, before)
					}
					continue
				}
				mu.Lock()
				for _, h := range found {
					if len(hits) >= maxHits {
						full = true
						break
					}
					hits = append(hits, h)
				}
				mu.Unlock()
			}
		}()
	}
	for _, it := range work {
		mu.Lock()
		stop := full
		mu.Unlock()
		if stop {
			break
		}
		jobs <- it
	}
	close(jobs)
	wg.Wait()
	// In each kind: names that match first, then your own things before plugins, then the most finds.
	first := func(h Hit) int {
		n := 0
		if !h.NameOnly {
			n += 2
		}
		if strings.HasPrefix(h.Group, "From plugins") {
			n++
		}
		return n
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Kind != hits[j].Kind {
			return rank[hits[i].Kind] < rank[hits[j].Kind]
		}
		if fi, fj := first(hits[i]), first(hits[j]); fi != fj {
			return fi < fj
		}
		return hits[i].Count > hits[j].Count
	})
	return hits, full
}

func countAndFirst(text, lq string) (int, int) {
	lt := strings.ToLower(text)
	first := strings.Index(lt, lq)
	if first < 0 {
		return 0, -1
	}
	return strings.Count(lt, lq), first
}

func (a *App) searchItem(it *Item, q, lq string) []Hit {
	base := Hit{ID: it.ID, Kind: it.Kind, Group: it.Group, Name: it.Name, Msg: -1}
	var nameHit []Hit
	if strings.Contains(strings.ToLower(it.Name), lq) {
		h := base
		h.NameOnly = true
		h.Count = 1
		if it.Type != "chat" {
			return []Hit{h}
		}
		nameHit = []Hit{h}
	}
	switch it.Type {
	case "chat":
		// Chats are big: a quick look through the raw file first, and only a chat with the words is read properly.
		if !fileContainsFold(it.Path, lq) {
			return nameHit
		}
		msgs, err := a.chatMsgs(it)
		if err != nil {
			return nameHit
		}
		var out []Hit
		for i, m := range msgs {
			for _, t := range []string{m.Text, m.Detail} {
				if n, at := countAndFirst(t, lq); n > 0 {
					h := base
					h.Msg, h.Count = i, n
					h.Snippet = snippet(t, at, len(q))
					out = append(out, h)
					break
				}
			}
			if len(out) >= maxChatHits {
				break
			}
		}
		if len(out) == 0 {
			return nameHit
		}
		return out
	case "bundle":
		var out []Hit
		for _, p := range filesOf(it) {
			if !isText(p) {
				continue
			}
			b, err := readLimited(p, 8<<20)
			if err != nil {
				continue
			}
			if n, at := countAndFirst(string(b), lq); n > 0 {
				h := base
				h.Count = n
				h.Snippet = relName(it.Path, p) + ": " + snippet(string(b), at, len(q))
				out = append(out, h)
			}
		}
		return out
	default:
		b, err := readLimited(it.Path, 16<<20)
		if err != nil {
			return nil
		}
		text := string(b)
		if isMaskedFile(it.Path) {
			// Searched as shown: with the account's details hidden.
			if text, _ = hideAccountValues(b); text == "" {
				return nil
			}
		}
		if n, at := countAndFirst(text, lq); n > 0 {
			h := base
			h.Count = n
			h.Snippet = snippet(text, at, len(q))
			return []Hit{h}
		}
	}
	return nil
}

// fileContainsFold: does the file contain lq (already lower case), ignoring case? Read in pieces.
func fileContainsFold(p, lq string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	// Plain letters only (the usual case): lowered in place, without copies, which is several times quicker.
	ascii := true
	for i := 0; i < len(lq); i++ {
		if lq[i] >= 0x80 {
			ascii = false
			break
		}
	}
	lqb := []byte(lq)
	buf := make([]byte, 1<<20+len(lq))
	keep := 0
	for {
		n, err := f.Read(buf[keep:])
		if n > 0 {
			chunk := buf[:keep+n]
			if ascii {
				for i, c := range chunk {
					if c >= 'A' && c <= 'Z' {
						chunk[i] = c + 32
					}
				}
				if bytes.Contains(chunk, lqb) {
					return true
				}
			} else if strings.Contains(strings.ToLower(string(chunk)), lq) {
				return true
			}
			// Keep the end, so words cut between two pieces are still found.
			k := len(lq) + 8
			if keep+n < k {
				k = keep + n
			}
			copy(buf, buf[keep+n-k:keep+n])
			keep = k
		}
		if err != nil {
			return false
		}
	}
}

func readLimited(p string, max int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	n := fi.Size()
	if n > max {
		n = max
	}
	b := make([]byte, n)
	m, err := f.Read(b)
	for m < len(b) && err == nil {
		var k int
		k, err = f.Read(b[m:])
		m += k
	}
	return b[:m], nil
}
