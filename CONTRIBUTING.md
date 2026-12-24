# Contributing

Thank you for helping. Bugs and ideas go through the [forms on the Issues page](https://github.com/ProNet-GH/DataManagerForClaude/issues/new/choose);
security problems are [reported privately](https://github.com/ProNet-GH/DataManagerForClaude/security/advisories/new).

## Build

Needs Go 1.26 or newer and the C# compiler that comes with Windows (.NET Framework 4) or a .NET SDK.

```powershell
.\build.bat
```

It builds the program, the setup and the uninstaller, and writes `DataManagerForClaudeSetup.exe` to `dist\` (or to
`..\DataManagerForClaude_installer` when that folder exists).

## Test

```powershell
go test ./program
```

Tests use **made-up Claude files only** (`program/made_up_files_test.go`), never the files on your PC. To try the
program by hand on the same made-up files:

```powershell
$env:DMC_DEMO_HOME = "C:\DemoUser"; go test -run TestMakeDemoHome ./program
```

```powershell
go run ./program --home C:\DemoUser
```

## Project layout

| Path | Holds |
|---|---|
| `program/main.go` | Start: flags, one copy running, opening the window, stopping when the last window closes |
| `program/server.go` | The local web server: 127.0.0.1 only, the secret key, safety checks, state and settings |
| `program/server-reading.go` | Answers for the lists, files, folders and chats the screens show |
| `program/server-changing.go` | Answers that save, delete and bring back safety copies (Manage mode only) |
| `program/server-overview.go` | Answers for search, the overview (space used) and leftovers |
| `program/server-export-import.go` | Answers for export, import, web memory and Refresh |
| `program/scan.go` | Finds everything Claude keeps and sorts it by kind and project |
| `program/env.go` | Where Claude's files are, which files are secret, hiding account numbers |
| `program/chat.go` | Reads Claude Code chats into messages |
| `program/chat-places.go` | Which chats are open, archived, automatic or not in the Claude app |
| `program/search.go` | Search across commands, memory, chats and notes |
| `program/copies.go` | Safety copies before every change |
| `program/diff.go` | The before/after view |
| `program/export.go`, `program/import.go` | Export zips and import |
| `program/settings.go` | The settings file |
| `program/windows.go` | Windows-only parts: Recycle Bin, browser window, Save window, file rights |
| `program/texts/` | Every text on screen, one file per language; `en.json` is the master. A new file there is a new language |
| `program/texts.go` | Picks the language and gives the texts by name |
| `program/screens/` | The screens: `index.html`, `app.css`, `icon.svg` and one script per topic (`helpers.js` first, `start.js` last) |
| `program/*_test.go` | Tests by topic; shared helpers in `test-helpers_test.go` |
| `setup/` | The setup and uninstaller (C#): install folder, install steps, setup window, texts |
| `tools/draw-icon/` | Draws the program icon |
| `pictures/` | The program icon |
| `docs/images/` | Pictures for this page (made-up example files only) |
| `build.bat` | Builds everything |

## Rules for changes

- Small files by topic, short functions, no copied code; each file starts with a line saying what it is for.
- Everything from Claude's files is put on screen as plain text, never as HTML.
- Never weaken the safety rules in [SECURITY.md](SECURITY.md): 127.0.0.1 only with the secret key, secret files never
  shown or exported, view only until the user allows more, a copy before every change.
- Tests for every change, on made-up files only. `go vet ./program` and `gofmt` clean.
- Examples in code and docs are made up: no real names, emails, IDs or keys.
- By sending a change you agree that it is published under the [GPL-3.0](LICENSE).
