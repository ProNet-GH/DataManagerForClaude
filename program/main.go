// Data Manager for Claude - see, edit, export and import the files Claude Code and the Claude app keep on this PC.
// SPDX-License-Identifier: GPL-3.0-only
//
// The program is a small web server on 127.0.0.1 that only its own window can use (a secret key that changes every
// start). It runs while its window is open and stops a few seconds after the window is closed.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var version = "dev" // set by build.bat from the VERSION file

type running struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
	Pid   int    `json:"pid"`
}

func main() {
	home := flag.String("home", "", "use made-up Claude files in this folder (for tests)")
	shared := flag.String("shared", "", "shared settings file (for tests)")
	noWindow := flag.Bool("no-window", false, "do not open a window; print the address (for tests)")
	port := flag.Int("port", 0, "port (for tests; 0 = any free one)")
	askSave := flag.Bool("ask-save", false, "with --no-window: still show the Save window on export (for tests)")
	removeMyData := flag.Bool("remove-my-data", false, "used by the uninstaller: remove this account's settings and safety copies")
	flag.Parse()

	env := realEnv()
	if *home != "" {
		sh := *shared
		if sh == "" {
			sh = filepath.Join(*home, "program", "settings.json")
		}
		env = testEnv(*home, sh)
	}
	if *removeMyData {
		removeOwnData(env)
		return
	}
	os.MkdirAll(env.OwnData, 0o700)
	runFile := filepath.Join(env.OwnData, "running.json")

	// One copy per user: a second start shows the window of the one that runs.
	if *home == "" {
		only, _ := singleInstance()
		if !only {
			var r running
			if loadJSON(runFile, &r) == nil && r.Port > 0 && processAlive(r.Pid) {
				set, _ := newSettingsStore(env).Get()
				openWindow(fmt.Sprintf("http://127.0.0.1:%d/?t=%s", r.Port, r.Token), set.Window == "app")
			}
			return
		}
	}

	a := newApp(env)
	if !*noWindow || *askSave {
		a.askSave = saveDialog
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		messageBox(tr("start.failed", "reason", err.Error()))
		os.Exit(1)
	}
	a.port = ln.Addr().(*net.TCPAddr).Port
	b, _ := json.Marshal(running{a.port, a.token, os.Getpid()})
	os.WriteFile(runFile, b, 0o600)
	defer os.Remove(runFile)

	srv := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	go func() {
		a.rescan()
		a.cleanCopies()
		os.RemoveAll(filepath.Join(env.OwnData, "incoming"))
	}()

	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", a.port, a.token)
	start := time.Now()
	if *noWindow {
		fmt.Println(url)
	} else {
		set, _ := a.st.Get()
		openWindow(url, set.Window == "app")
	}

	// Stop when a window says goodbye and no page has asked anything since (an open window checks in every 5
	// seconds, a reloaded one at once), when it has been silent for a long time (a hidden window still checks in once
	// a minute), or when it never showed up.
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for range tick.C {
		if *noWindow {
			continue
		}
		if timeToStop(time.Now().UnixMilli(), a.ping.Load(), a.bye.Load(), time.Since(start)) {
			srv.Close()
			return
		}
	}
}

// timeToStop: now, the last request and the last goodbye are in unix milliseconds.
func timeToStop(now, last, bye int64, running time.Duration) bool {
	switch {
	case bye != 0 && last <= bye && now-bye > 8000:
	case last == 0 && running > 3*time.Minute:
	case last != 0 && now-last > 4*60*1000:
	default:
		return false
	}
	return true
}

// removeOwnData removes what the program keeps for this account (settings, safety copies, opened web memory). It runs
// with this account's rights only (the uninstaller starts it as the signed-in user). Claude's files and exports stay.
func removeOwnData(env *Env) {
	for _, dir := range []string{env.OwnData, filepath.Dir(env.UserSettings)} {
		if filepath.Base(dir) == "DataManagerForClaude" {
			os.RemoveAll(dir)
		}
	}
}
