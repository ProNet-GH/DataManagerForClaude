# Security

## Report a problem

Please do **not** open a public issue for a security problem. Use
[**Report a vulnerability**](https://github.com/ProNet-GH/DataManagerForClaude/security/advisories/new) instead; only
the maintainer sees it. Say which version you use, what happens, and how to repeat it. Only the latest version gets fixes.

## What the program does on your PC

- It reads and changes only the files of the Windows user who runs it (Claude's folders in your user profile, and
  project notes in the project folders Claude knows).
- Its screens use a local address (`127.0.0.1`) that other computers cannot reach. Each start makes a new secret key;
  without it the program answers nothing. Requests from other web pages are refused.
- It makes no internet connection: no statistics, no account, no update check.
- It starts in view only mode. Editing and deleting must be turned on in its Settings, per kind.
- Before a file is changed, a copy of the old file is kept in your own user folder
  (`%LOCALAPPDATA%\DataManagerForClaude\copies`). Deleting moves files to the Windows Recycle Bin.
- Sign-in keys and other secret files (for example `.credentials.json`, `*.key`, browser cookie files, the Claude
  desktop app's sign-in file and its page storage, copies of the shell's settings) are never shown, searched or exported.
- The Claude desktop app's own folder, plugin files and Claude Code's live settings (`.claude.json`) are view only.
  In `.claude.json` (and its backups) the account's email, numbers and keys are hidden, and the file is never exported.
- Account and organization numbers are hidden in Claude Code's account file and in the Claude desktop app's
  settings file; that settings file goes into exports with them (and any keys) hidden. Files in a `.claude\private`
  folder are never exported or imported.
- Import never ticks a file that can make Claude run programs (settings, hooks, MCP lists, commands, skills, agents,
  scripts) for you, and marks it with a red warning. Project notes go only into project folders Claude already knows
  on this PC. File names that Windows would read as another name (a dot or space at the end, `name:stream`, short
  names like `NAME~1`, device names) are refused.
- Export zips can be opened only by your Windows account.
- Chats can't be edited, and a chat that Claude is using right now is read only.
- Readable chat pages in an export leave out account numbers.
- Chats and memory can hold private things. An export zip holds them too: keep it somewhere safe.

## Settings file

Setup lets you choose where the settings are kept:

- **For all users of this PC** (default): `settings.json` in the install folder. Every account on the PC can change
  this one file (the rest of the install folder stays locked, as in Program Files). On a PC you share with people you
  don't fully trust, choose the other option. (The export folder from this shared file is only used when it is inside
  your own user folder.)
- **Only for my account**: `%APPDATA%\DataManagerForClaude\settings.json`.

Removing the program removes its settings and safety copies for the signed-in account. Your Claude files and the zips
you exported are not touched.
