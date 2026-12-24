// SPDX-License-Identifier: GPL-3.0-only
// server-and-window_test.go: tests for the web server's safety checks and when the program stops.
package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGuard(t *testing.T) {
	ta := newTestApp(t)
	h := ta.handler()
	req := func(method, path, host, cookie, origin, ct string) int {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Host = host
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "dmc", Value: cookie})
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if ct != "" {
			r.Header.Set("Content-Type", ct)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	good := "127.0.0.1:50505"
	tok := ta.App.token
	if c := req("GET", "/api/state", "evil.example:50505", tok, "", ""); c != 403 {
		t.Errorf("other host: %d", c)
	}
	if c := req("GET", "/api/state", good, "", "", ""); c != 403 {
		t.Errorf("no key: %d", c)
	}
	if c := req("GET", "/api/state", good, "wrong", "", ""); c != 403 {
		t.Errorf("wrong key: %d", c)
	}
	if c := req("GET", "/api/state", good, tok, "", ""); c != 200 {
		t.Errorf("good: %d", c)
	}
	if c := req("GET", "/?t="+tok, good, "", "", ""); c != 303 {
		t.Errorf("key in address: %d", c)
	}
	if c := req("POST", "/api/refresh", good, tok, "http://evil.example", "application/json"); c != 403 {
		t.Errorf("other origin: %d", c)
	}
	if c := req("POST", "/api/refresh", good, tok, "", "text/plain"); c != 415 {
		t.Errorf("form-like post: %d", c)
	}
	if c := req("POST", "/api/refresh", good, tok, "http://127.0.0.1:50505", "application/json"); c != 200 {
		t.Errorf("own page post: %d", c)
	}
}

// The program stops after its last window closes, but not while another window is open or a page reloads.
func TestStopsOnlyWhenNoWindowIsLeft(t *testing.T) {
	min := time.Minute
	cases := []struct {
		name           string
		now, last, bye int64
		running        time.Duration
		want           bool
	}{
		{"window closed, nothing since", 20000, 10000, 10000, min, true},
		{"window closed a moment ago", 12000, 10000, 10000, min, false},
		{"reloaded page asked something since", 20000, 10500, 10000, min, false},
		{"other window still checks in", 20000, 15000, 10000, min, false},
		{"open and checking in", 20000, 19000, 0, min, false},
		{"silent for 5 minutes", 400000, 10000, 0, 10 * min, true},
		{"window never showed up", 0, 0, 0, 4 * min, true},
	}
	for _, c := range cases {
		if got := timeToStop(c.now, c.last, c.bye, c.running); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
