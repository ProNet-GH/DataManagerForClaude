// SPDX-License-Identifier: GPL-3.0-only
// test-helpers_test.go: shared helpers for the tests: a test program on made-up files.
package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var testToken string

type testApp struct {
	*App
	home     string
	recycled []string
}

func newTestApp(t *testing.T) *testApp {
	home := t.TempDir()
	makeFakeHome(t, home)
	prog := filepath.Join(home, "program")
	os.MkdirAll(prog, 0o755)
	write(t, filepath.Join(prog, "settings.json"), `{"location":"all"}`) // as the setup leaves it
	a := newApp(testEnv(home, filepath.Join(prog, "settings.json")))
	ta := &testApp{App: a, home: home}
	a.recycle = func(p []string) error {
		ta.recycled = append(ta.recycled, p...)
		for _, x := range p {
			os.RemoveAll(x)
		}
		return nil
	}
	a.port = 50505
	testToken = a.token
	a.scan()
	return ta
}

func (ta *testApp) setManage(t *testing.T) {
	s, _ := ta.st.Get()
	for _, k := range []string{"skills", "memory", "chats", "projects"} {
		s.Kinds[k] = accManage
	}
	if err := ta.st.Save(s, "account"); err != nil {
		t.Fatal(err)
	}
	ta.scan()
}

func (ta *testApp) find(t *testing.T, kind, name string) jsonItem {
	t.Helper()
	for _, it := range ta.listItems(kind) {
		if it.Name == name {
			return it
		}
	}
	t.Fatalf("%s %q not found", kind, name)
	return jsonItem{}
}

func names(list []jsonItem) string {
	var n []string
	for _, it := range list {
		n = append(n, it.Name)
	}
	return strings.Join(n, ", ")
}

// ---- the web server's guard ----

func doJSON(t *testing.T, h http.Handler, method, path string, body any, want int, out any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r := httptest.NewRequest(method, path, rd)
	r.Host = "127.0.0.1:50505"
	r.AddCookie(&http.Cookie{Name: "dmc", Value: testToken})
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: %d %s (want %d)", method, path, w.Code, w.Body.String(), want)
	}
	if out != nil {
		json.Unmarshal(w.Body.Bytes(), out)
	}
}
