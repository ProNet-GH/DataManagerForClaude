<div align="center">

<img src="docs/images/logo.svg" width="96" alt="Data Manager for Claude icon">

<h1>Data Manager for Claude</h1>

**See, search, export, import and edit everything Claude Code and the Claude desktop app keep on your Windows PC:<br>
skills and commands, memory, chats, project notes and settings, in one place.**

[![Latest release](https://img.shields.io/github/v/release/ProNet-GH/DataManagerForClaude?style=flat-square&label=release&color=f97316)](https://github.com/ProNet-GH/DataManagerForClaude/releases/latest)
[![This version downloads](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/ProNet-GH/DataManagerForClaude/download-counts/latest.json&style=flat-square&color=f97316&label=this%20version%20downloads)](https://github.com/ProNet-GH/DataManagerForClaude/releases)
[![Total downloads](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/ProNet-GH/DataManagerForClaude/download-counts/total.json&style=flat-square&color=f97316&label=total%20downloads)](https://github.com/ProNet-GH/DataManagerForClaude/releases)
[![License: GPL-3.0](https://img.shields.io/badge/license-GPL--3.0-f97316?style=flat-square)](LICENSE)
[![Windows 10 and 11, 64-bit](https://img.shields.io/badge/Windows-10%20%7C%2011%20(64--bit)-f97316?style=flat-square)](#-requirements)

[**Download**](https://github.com/ProNet-GH/DataManagerForClaude/releases/latest/download/DataManagerForClaudeSetup.exe) ·
[Report a problem](https://github.com/ProNet-GH/DataManagerForClaude/issues/new/choose)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.png">
    <img src="docs/images/overview-light.png" width="860" alt="The Overview screen: how many commands, memory files, chats and project settings Claude keeps on the PC, and the biggest items">
  </picture>
</p>

> Not made by or connected to Anthropic. "Claude" is used only to say which files this program works with.

[What it is](#-what-it-is) · [Features](#-features) · [Screenshots](#-screenshots) · [Install](#%EF%B8%8F-install) ·
[Quick start](#-quick-start) · [How it works](#-how-it-works) · [Settings](#%EF%B8%8F-settings) ·
[Privacy and security](#-privacy-and-security) · [Requirements](#-requirements) · [Questions](#-questions) ·
[Feedback](#-feedback) · [Project layout](#%EF%B8%8F-project-layout) · [Build and publish](#%EF%B8%8F-build-and-publish)

## 💡 What it is

Data Manager for Claude is a free Windows program. It shows the files Claude keeps on your PC in one window, and lets
you search, export, import and edit them.

### Why it exists

Claude Code and the Claude desktop app save a lot on your PC: your own commands (skills), what Claude remembers per
project, every chat, project notes, settings and caches. They live in many hidden folders with long, coded names.

| Without it | With Data Manager for Claude |
|---|---|
| Open hidden folders one by one and read raw JSON files | Everything sorted by kind, in one window |
| Chats are long lines of JSON | Chats read like a conversation |
| Moving to a new PC means finding every file by hand | Tick what you want, export one zip, import it on the new PC |
| An edit by hand can break a file, with no way back | A copy is kept before every change; one click brings it back |
| Old project folders leave chats and memory behind | **Leftovers** shows them |

## ✨ Features

### 🔎 See and find
- **Everything in one place**, sorted by kind: commands, memory, chats, projects & settings, other files.
- **Search** through commands, memory, chats and notes at once; name matches and your own commands come first.
- **Chats** read as a conversation, with the names you know from the Claude app. Open chats come first, per project;
  archived chats and automatic checks are kept apart. Chats are never edited, only read, exported or deleted.
- **Plain names** for Claude's technical folders ("Undo history" for `file-history`), with the real name under it.
- **Space used** per kind, and the biggest items.
- **Leftovers**: chats and memory of project folders that no longer exist.
- **21 languages**: English, Swedish, German, French, Spanish, Portuguese (Brazil), Italian, Polish, Turkish,
  Indonesian, Vietnamese, Russian, Ukrainian, Hindi, Bengali, Thai, Chinese (simplified), Japanese, Korean, Arabic and
  Persian. Only the program is translated; your files stay as they are.

### ✏️ Change safely
- **View only** at first. Editing is turned on per kind, in Settings.
- **A copy before every change**, a before/after view, and one click to bring an older copy back.
- **Delete** moves files to the Windows Recycle Bin.

### 📦 Move and back up
- **Export** what you tick into one zip file. You choose where in the Windows Save window. Chats can also be added as
  readable pages for any browser.
- **Import** that zip on this PC or a new one: files go back where Claude expects them. You see everything first, with
  how many are new, different or the same as yours. A file that is already there is only replaced when you tick it.
- **Web memory**: open the zip from Claude's *Settings > Export memory* to read and search it.

### 🔒 Private by design
- No internet, no account, no statistics, no update check.
- Sign-in keys and secret files are never shown, searched or exported; account numbers are hidden.

## 📸 Screenshots

<table>
  <tr>
    <td width="50%"><a href="docs/images/chat-reading.png"><img src="docs/images/chat-reading.png" alt="A chat shown as a conversation, with the chats of each project in a list"></a><br><sub><b>Chats</b>, read like a conversation</sub></td>
    <td width="50%"><a href="docs/images/search-results.png"><img src="docs/images/search-results.png" alt="Search results for the word garden across commands and project settings"></a><br><sub><b>Search</b> everything at once</sub></td>
  </tr>
  <tr>
    <td><a href="docs/images/commands-list.png"><img src="docs/images/commands-list.png" alt="The list of commands: your skills, slash commands, agents, project commands and skills from plugins"></a><br><sub><b>Commands</b>, yours and from plugins</sub></td>
    <td><a href="docs/images/export-and-import.png"><img src="docs/images/export-and-import.png" alt="The Export and import screen"></a><br><sub><b>Export & import</b> with one zip</sub></td>
  </tr>
  <tr>
    <td><a href="docs/images/settings-view-or-manage.png"><img src="docs/images/settings-view-or-manage.png" alt="Settings: Off, View or Manage for each kind of file"></a><br><sub><b>Settings</b>: Off, View or Manage per kind</sub></td>
    <td><a href="docs/images/overview-dark.png"><img src="docs/images/overview-dark.png" alt="The Overview screen in dark mode"></a><br><sub>Follows the Windows <b>light or dark</b> mode</sub></td>
  </tr>
</table>

<sub>All pictures show made-up example files.</sub>

## ⬇️ Install

### Setup (easiest)
1. Download [**DataManagerForClaudeSetup.exe**](https://github.com/ProNet-GH/DataManagerForClaude/releases/latest/download/DataManagerForClaudeSetup.exe).
2. Open it and allow it to make changes (it installs into `C:\Program Files`).

The setup is not signed with a paid certificate, so Windows may show *"Windows protected your PC"*. Click
**More info**, then **Run anyway**. You can check the file first: its SHA-256 is in the
[release notes](https://github.com/ProNet-GH/DataManagerForClaude/releases/latest).

### PowerShell (checks the file before it opens)
Downloads the setup, compares its SHA-256 with the one GitHub gives for it, and opens it only when they match:

```powershell
$a = (Invoke-RestMethod https://api.github.com/repos/ProNet-GH/DataManagerForClaude/releases/latest).assets | Where-Object name -eq 'DataManagerForClaudeSetup.exe'; $f = "$env:TEMP\DataManagerForClaudeSetup.exe"; Invoke-WebRequest $a.browser_download_url -OutFile $f; if ((Get-FileHash $f).Hash -eq $a.digest.Split(':')[1].ToUpper()) { Start-Process $f } else { 'The file does not match. Do not open it.' }
```

### Remove
*Settings > Apps > Installed apps > Data Manager for Claude > Uninstall*, or the "Uninstall Data Manager for Claude"
shortcut in its folder. If the program is open, it is closed first. Claude's own files and your exports stay.

## 🚀 Quick start
1. Open **Data Manager for Claude** from the Start menu. Its window opens in your browser.
2. Look around: the **Overview** shows what Claude keeps and how much space it uses.
3. To back up or move to a new PC: tick items in any list (or use **Export & import > All ...**), click **Export**, and
   choose where to save the zip.
4. On the other PC: **Export & import > Choose an export zip...**, check the list, tick what to bring in, **Import**.
5. To edit or delete: **Settings**, set that kind to **Manage**.

## 🧩 How it works

<p align="center"><img src="docs/images/how-it-works.svg" width="760" alt="Claude's files on this PC are read by Data Manager for Claude, which shows them in your browser window on the address 127.0.0.1 with a secret key"></p>

- It is **one small program**. It shows its screens in a window of your default browser: its own app window with Edge,
  Chrome, Brave, Vivaldi, Opera or another Chromium browser, or a normal tab in other browsers.
- The address is `127.0.0.1`, which other computers cannot reach, and every start makes a new secret key.
- When you close its last window, the program stops. Nothing runs in the background, nothing starts with Windows.
- It works with the files of the Windows user who opens it.

## ⚙️ Settings

It starts in **view only** mode: it shows everything but changes nothing. In **Settings** you choose, per kind,
**Off** (not read at all), **View** or **Manage** (also edit and delete). You also choose how long older copies are
kept and where the Save window opens the first time.

**Language** is the first choice in Settings. At first it is the same as your PC; Setup follows the Windows language.

Settings are kept in one file. In Setup you choose where:
- **For all users of this PC**: `settings.json` in the install folder.
- **Only for my account**: `%APPDATA%\DataManagerForClaude\settings.json`.

## 🔒 Privacy and security

- **No internet**: no statistics, no account, no update check.
- **Only on this PC**: the screens use `127.0.0.1` with a new secret key each start; requests from other web pages are refused.
- **Secrets stay hidden**: sign-in keys and secret files are never shown, searched or exported. Account and organization
  numbers are hidden. Files in a `.claude\private` folder are never exported or imported.
- **Careful import**: files that can make Claude run programs (settings, hooks, commands, skills, agents, scripts) are
  never ticked for you and get a red warning.
- **Your exports are yours**: an export zip can be opened only by your Windows account.

The full list, and how to report a security problem privately, is in [SECURITY.md](SECURITY.md).

## 💻 Requirements

- Windows 10 or 11, 64-bit.
- Claude Code and/or the Claude desktop app (it shows what they saved; without them there is little to see).
- Tested on Windows 11 with Brave and Edge, on files from Claude Code and the Claude desktop app.

## ❓ Questions

<details>
<summary><b>Does it send my chats or memory anywhere?</b></summary>

No. It makes no internet connection at all. Everything stays on your PC, and exports go only where you save them.
</details>

<details>
<summary><b>Can it break Claude?</b></summary>

It starts in view only mode and changes nothing. When you turn on **Manage**, a copy of a file is kept before every
change, and deleted files go to the Recycle Bin. Chats are never edited, and a chat that Claude is using is read only.
</details>

<details>
<summary><b>Why does my browser open?</b></summary>

The screens are a small web page that only your PC can reach. With a Chromium browser (Edge, Chrome, Brave...) it gets
its own window without an address bar. Close the window and the program stops.
</details>

<details>
<summary><b>Does it show memory that is kept online?</b></summary>

Memory that Claude keeps on Anthropic's side is not on your PC. Download it in Claude (*Settings > Export memory*) and
open that zip in **Export & import > Web memory** to read and search it.
</details>

<details>
<summary><b>Is it made by Anthropic?</b></summary>

No. It is an independent, free program. "Claude" is used only to say which files it works with.
</details>

## 💬 Feedback

Found a problem or have an idea? Use the [forms on the Issues page](https://github.com/ProNet-GH/DataManagerForClaude/issues/new/choose).
Please don't put private names, chats or keys in a public issue. Security problems:
[report them privately](https://github.com/ProNet-GH/DataManagerForClaude/security/advisories/new).

## 🗂️ Project layout

| Folder or file | What it holds |
|---|---|
| `program/` | The program itself (Go): reading, search, export, import, safety copies, and its tests |
| `program/screens/` | The screens you see in the browser window |
| `program/texts/` | Every text on screen, one file per language |
| `setup/` | The setup and the uninstaller (C#) |
| `tools/draw-icon/` | Draws the program icon |
| `pictures/` | The program icon |
| `docs/images/` | The pictures on this page |
| `.github/` | The feedback forms and the download counter |
| `build.bat` | Builds everything |
| `VERSION` | The version number |

What each code file does: [CONTRIBUTING.md](CONTRIBUTING.md#project-layout).

## 🛠️ Build and publish

### Build it yourself

Needs Go 1.26 or newer and the C# compiler that comes with Windows (.NET Framework 4) or a .NET SDK.

```powershell
git clone https://github.com/ProNet-GH/DataManagerForClaude.git
```

```powershell
cd DataManagerForClaude; .\build.bat
```

The setup is written to `dist\` (or `..\DataManagerForClaude_installer` when that folder exists). Tests (made-up Claude files only): `go test ./program`.

### New versions
Every version is listed on the [Releases page](https://github.com/ProNet-GH/DataManagerForClaude/releases). Only the newest one
has files to download, with their SHA-256 in its notes.

## 📝 Changelog

What changed in each version: [CHANGELOG.md](CHANGELOG.md).

## 📄 License

[GPL-3.0](LICENSE). It uses Go's `golang.org/x/sys` (BSD-3-Clause).

---

<p align="center">Made by <a href="https://github.com/ProNet-GH">ProNet</a> · <a href="#data-manager-for-claude">Back to top ↑</a></p>
