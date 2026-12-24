# Changelog

## 1.9.1 - 2026-12-24
- Plain folder names in French, Spanish, Persian and Hindi use the same words as the rest of the program.
- Inside: unused code removed.

## 1.9.0 - 2026-12-24
- Chats: your open chats come first, per project. Archived chats, automatic checks (chats that a program started by
  itself) and chats that the Claude app does not list each have a group of their own, closed until you click it.
- Chats have the same names as in the Claude app. The names and "archived" come from the app's own chat list on this PC.
- The big number for Chats counts your open chats; the others stand under it. Search and export still cover all chats.
- A chat that Claude is working with is now marked "in use now" (was: "open now"). It is still read only.
- Claude's folders with technical names have a plain name, such as "Undo history" for `file-history`. The real name
  stands under it, and no folder is renamed.
- Settings > Language: each language shows its English name and its own name ("Swedish - Svenska"), from A to Z.
- Inside: the longest screen file is split into ten smaller files by topic (no change you can see).

## 1.8.0 - 2026-12-23
- Cleaner icon for the program, Setup, uninstall and the shortcuts: the dark dot is gone, so the data stack is whole
  and clearer when small.

## 1.7.0 - 2026-12-23
- New orange icon for the program, Setup, uninstall and the shortcuts. The drawing (a stack of data) is the same.

## 1.6.0 - 2026-12-23
- Ten more languages: Russian, Ukrainian, Hindi, Bengali, Thai, Chinese (simplified), Japanese, Korean, Arabic and
  Persian. Together with English that makes 21.
- In Arabic and Persian the whole program, Setup and exported chat pages are mirrored and read from right to left.
  File names, paths and code stay from left to right.

## 1.5.0 - 2026-12-23
- Ten new languages next to English: Swedish, German, French, Spanish, Portuguese (Brazil), Italian, Polish, Turkish,
  Indonesian and Vietnamese. The program follows the language of the PC; you can choose another one in Settings >
  Language, and it changes at once. Dates and numbers follow the language too.
- Setup and uninstall follow the language of Windows.
- Only the program itself is translated. Your chats, memory, files and folder names stay as they are.

## 1.4.0 - 2026-12-20
- Chats: tool steps in a row are folded into one line, such as "Used 12 tools (Read, Edit, Bash)". Click it to see them. A failed step shows on that line ("· 1 failed").
- Lists work with the keyboard: Up and Down move, Home and End jump, Enter opens, Space ticks for export. Your place in the list is kept after Refresh.
- Overview: under the biggest folders, a short note says what each one is and whether it is safe to remove.
- New icon in the ProNet style: a dark square with a cyan frame, a white data stack and a purple dot.

## 1.3.3 - 2026-12-20
- When the program is closed by the uninstaller or an update (or stops for any other reason), its window now closes
  itself. Where the browser does not allow that, the window says that the program has stopped.
- Inside: the two longest code files are split into smaller files by topic (no change you can see).

## 1.3.2 - 2026-12-20
- The program no longer stops while a window of it is still open: closing a second window, or reloading the page
  (F5), used to stop it a few seconds later. It still stops by itself once its last window is closed.

## 1.3.1 - 2026-12-20
- Export: no folder is made before you click Save (the Save window starts in a folder that is already there). After
  Save, the zip goes into a "Data Manager for Claude exports" folder in the place you chose, made then if needed.
  A zip of the same name is never overwritten.
- "Show in folder" opens the folder where the zip was saved (before, File Explorer opened Documents for a path with
  spaces).

## 1.3.0 - 2026-12-19
- The Close button is gone: closing the window stops the program by itself within a few seconds.

## 1.2.0 - 2026-12-19
- Export asks where to save: the Windows Save window opens, with a suggested name, in the folder you used last.
  Cancel saves nothing. The zip stays private to your account.
- Import: even before Manage is on, the preview says for every file whether it is new, different or the same as yours.

## 1.1.0 - 2026-12-19
- The window title shows the version, for example "Data Manager for Claude 1.1.0".
- Privacy: account and organization numbers are hidden everywhere in Claude Code's account file, also where a number
  is used as a name. The Claude desktop app's settings file is shown and exported with those numbers and any keys
  hidden.
- Privacy: files in a project's `.claude\private` folder are shown but never exported or imported.
- Commands lists only plugins that are installed. The plugin catalog (plugins that can be installed) is left out,
  so search no longer shows the same plugin twice.
- Search: commands whose name matches come first, then your own commands, then plugins.

## 1.0.2 - 2026-12-19
- Import: every command, skill, agent and hook now counts as a file that can make Claude run programs (red warning,
  never ticked for you).
- Import: file names that Windows would read as another name (a dot or space at the end, a second stream, a short
  name, a device name) are refused, so no check can be passed by a trick name.

## 1.0.1 - 2026-12-19
- Privacy: the Claude desktop app's sign-in file and page storage, and copies of the shell's settings, are never
  shown or exported. In Claude Code's own settings file the account's email, numbers and keys are hidden, and that
  file is never exported. Export zips can be opened only by your Windows account.
- Import: files that can make Claude run programs (settings, hooks, MCP lists, scripts) are never ticked for you
  and get a red warning. Project notes go only into project folders Claude already knows.
- The export folder from the settings for all users is only used inside your own user folder.
- Leftovers: a project folder that is still on this PC is no longer shown as a leftover. Projects get readable
  names, and memory counts in a leftover's size.
- Search: commands, memory and notes are found even when many chats hold the same words; up to 5 finds per chat;
  a chat's name counts; searching again is quicker.
- Fixes on screen: the "leftover" label is no longer cut off; the Import table shows what happens to each file.

## 1.0.0 - 2026-12-19
- First version: see commands, memory, chats, projects & settings and other Claude files; search; leftovers; space used.
- View only at first; per kind Off / View / Manage in Settings.
- Edit text files with a copy kept first, before/after view and restore; delete to the Recycle Bin.
- Export to one zip (with readable chat pages) and import it on any PC, with a preview and replace only when ticked.
- Open the web memory zip from Claude's Settings to read and search it.
- Setup: install folder of your choice, settings for all users or only your account, Start menu shortcut,
  uninstall from Installed apps or the shortcut in the install folder.

## 0.1.0 - 2026-12-19
- Project started: description, license, security notes. No program yet.
