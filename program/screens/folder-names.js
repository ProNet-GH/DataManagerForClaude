// Data Manager for Claude - plain names for Claude's folders with technical names, and what the big ones are. SPDX-License-Identifier: GPL-3.0-only
// Only what is shown: no folder is ever renamed, and its real name always stands under the plain one.
'use strict';

// The text (folder.<name> in the text files) for each folder in Claude Code's own folder. A folder not listed here keeps its name.
const FOLDER_NAMES = { 'file-history': 'undoHistory', 'plugins': 'plugins', 'security': 'securityReview', 'cache': 'temporary', 'debug': 'problemLogs',
  'shell-snapshots': 'shellSettings', 'backups': 'settingsBackups', 'plans': 'plans', 'tasks': 'taskLists', 'todos': 'taskLists',
  'sessions': 'runningChats', 'session-env': 'chatSettings', 'telemetry': 'usageReports', 'scheduled-tasks': 'scheduledTasks',
  'paste-cache': 'pastedTexts', 'image-cache': 'pastedPictures' };
const APP_FOLDER = /^claude_[a-z0-9]{8,}$/i;   // the desktop app's own folder: claude_ and a row of random letters

// plainName: the plain name of a folder, or '' when it has none. For items of the list, the search and the Overview.
function plainName(it) {
  if (it.kind !== 'other') return '';
  if (it.group === 'Claude desktop app') return APP_FOLDER.test(it.name) ? tr('folder.appFiles') : it.name === 'logs' ? tr('folder.problemLogs') : '';
  const key = it.group === 'Claude Code folder' && Object.hasOwn(FOLDER_NAMES, it.name) ? FOLDER_NAMES[it.name] : '';
  return key ? tr('folder.' + key) : '';
}
const shownName = it => plainName(it) || it.name;

// What a big folder of Claude's is, and whether it is safe to remove (shown under it in Biggest).
const BIG_NOTES = { 'file-history': 'fileHistory', 'plugins': 'plugins', 'security': 'security', 'projects': 'projects',
  'cache': 'cache', 'debug': 'debug', 'shell-snapshots': 'shell' };
function bigNote(b) {
  if (b.group === 'Claude desktop app' && !b.name.includes('.')) return tr('big.desktopApp');
  return b.group === 'Claude Code folder' && BIG_NOTES[b.name] ? tr('big.' + BIG_NOTES[b.name]) : '';
}
