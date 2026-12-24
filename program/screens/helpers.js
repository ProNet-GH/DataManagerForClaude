// Data Manager for Claude - what every screen uses: building the page, texts, sizes and dates. SPDX-License-Identifier: GPL-3.0-only
'use strict';

// Everything from files is put on screen as plain text (never as HTML), so nothing in a chat or note can run here.


const KINDS = [['skills', 'skills'], ['memory', 'memory'], ['chats', 'chats'], ['projects', 'projects'], ['other', 'otherFiles']]
  .map(([k, key]) => ({ k, get name() { return tr('kind.' + key); }, get desc() { return tr('kind.' + key + 'Hint'); } }));
const kindInfo = k => KINDS.find(x => x.k === k) || { k, name: k, desc: '' };

const S = { state: null, view: 'overview', kind: null, items: [], access: 'view', sel: new Set(), cur: null, filter: '', q: '', openPlaces: new Set() };

// ---------- small helpers ----------
const $ = s => document.querySelector(s);
function el(tag, attrs, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k === 'class') e.className = v;
    else if (k === 'style') e.style.cssText = v; // set this way, the page's strict safety rules allow it
    else if (k === 'text') e.textContent = v;
    else if (k.startsWith('on')) e.addEventListener(k.slice(2), v);
    else if (k === 'checked' || k === 'disabled' || k === 'value' || k === 'selected') e[k] = v;
    else e.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat(Infinity)) if (c !== null && c !== undefined && c !== false) e.append(c.nodeType ? c : String(c));
  return e;
}
function clear(node, ...kids) { node.replaceChildren(...kids.flat(Infinity).filter(Boolean)); return node; }

// ---------- texts ----------
// Every text on screen has a name in texts/en.json; the program sends the texts of the chosen language.
let TEXTS = {}, LANG = 'en', LOCALE = 'en', RTL = false, LANGUAGES = [];
async function loadTexts() {
  const r = await api('/api/texts');
  TEXTS = r.texts; LANG = r.language; LANGUAGES = r.languages;
  // Dates and numbers follow the language; when the browser has it with a country (en-GB), that country's way is used.
  const base = l => l.split('-')[0];
  LOCALE = (navigator.languages.find(l => l === LANG || (base(l) === base(LANG) && !LANG.includes('-'))) || LANG) + '-u-nu-latn';   // 0-9, as in the texts
  document.documentElement.lang = LANG;
  RTL = r.rightToLeft;
  document.documentElement.dir = RTL ? 'rtl' : 'ltr';
  for (const e of document.querySelectorAll('[data-text]')) e.textContent = tr(e.dataset.text);
  for (const e of document.querySelectorAll('[data-title]')) e.title = tr(e.dataset.title);
  $('#searchBox').placeholder = tr('top.search');
  $('#searchBox').setAttribute('aria-label', tr('top.searchLabel'));
  $('#nav').setAttribute('aria-label', tr('top.sections'));
}
const fmtNum = (n, digits) => new Intl.NumberFormat(LOCALE, { maximumFractionDigits: digits || 0 }).format(n);
// own: a name or path in our letters keeps its own direction inside a text written from right to left.
const own = v => RTL && /[a-z]/i.test(v) ? '\u2068' + v + '\u2069' : v;
const comma = () => RTL ? '، ' : ', ';
// tr: a text, with its {places} filled in. trn: the right form for a number (1 file, 2 files).
// trx: the same as tr, but a place may hold a button or link; gives a list for el().
const tr = (key, fill) => (TEXTS[key] || key).replace(/\{(\w+)\}/g, (all, name) => fill && name in fill ? own(fill[name]) : all);
function trn(key, n, fill) {
  const form = key + '.' + new Intl.PluralRules(LANG).select(n);
  return tr(TEXTS[form] ? form : key + '.other', Object.assign({ n: fmtNum(n) }, fill));
}
const trx = (key, fill) => (TEXTS[key] || key).split(/(\{\w+\})/).map(p => /^\{\w+\}$/.test(p) ? fill[p.slice(1, -1)] : p);
const settingsLink = () => el('button', { class: 'link', text: tr('nav.settings'), onclick: () => go('settings') });

// Groups and notes come from the program as fixed names; these are their texts.
const GROUPS = { 'Your commands (skills)': 'commands', 'Your slash commands': 'slashCommands', 'Your agents': 'agents', 'Global': 'global',
  'Global hooks': 'globalHooks', 'Claude Code folder': 'codeFolder', 'Claude desktop app': 'desktopApp', 'Extra folders': 'extraFolders',
  'Web memory (from zip)': 'webMemory' };
function groupName(g) {
  if (!g) return tr('group.rest');
  if (GROUPS[g]) return tr('group.' + GROUPS[g]);
  if (g.startsWith('From plugins')) return tr('group.plugins') + own(g.slice(12));
  return g.startsWith('Project ') ? tr('group.projectCommands', { name: g.slice(8) }) : g;
}
// Chats that are not open stand in groups of their own, closed until the user opens them (chat-places.go).
const PLACES = ['archived', 'automatic', 'notInApp'];
const hasNote = (it, note) => (it.note || '').split(' ').includes(note);
const noteText = it => (it.note || '').split(' ').filter(Boolean).map(n => tr('note.' + n)).join(' ');

async function api(path, opts) {
  const r = await fetch(path, Object.assign({ credentials: 'same-origin', cache: 'no-store' }, opts || {}));
  let body = null;
  try { body = await r.json(); } catch { /* empty */ }
  if (!r.ok) throw new Error((body && body.error) || tr('common.wentWrong', { code: r.status }));
  return body;
}
const post = (path, body) => api(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body || {}) });
const upload = (path, file) => api(path, { method: 'POST', headers: { 'Content-Type': 'application/zip' }, body: file });

let toastTimer;
function toast(msg, bad) {
  const t = $('#toast');
  t.textContent = msg;
  t.className = 'show' + (bad ? ' bad' : '');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (t.className = ''), bad ? 7000 : 3500);
}
function fail(e) { toast(e.message || String(e), true); }

function fmtSize(n) {
  if (n === undefined || n === null) return '';
  if (n < 1024) return trn('unit.bytes', n);
  const u = ['kb', 'mb', 'gb', 'tb'];
  let i = -1;
  do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
  return tr('unit.' + u[i], { n: fmtNum(n, n < 10 ? 1 : 0) });
}
function fmtDate(s) {
  if (!s) return '';
  const d = new Date(s);
  if (isNaN(d) || d.getFullYear() < 1990) return '';
  const now = new Date();
  const time = d.toLocaleTimeString(LOCALE, { hour: '2-digit', minute: '2-digit' });
  if (d.toDateString() === now.toDateString()) return tr('common.today', { time });
  const y = new Date(now); y.setDate(now.getDate() - 1);
  if (d.toDateString() === y.toDateString()) return tr('common.yesterday', { time });
  return d.toLocaleDateString(LOCALE, { day: 'numeric', month: 'short', year: d.getFullYear() === now.getFullYear() ? undefined : 'numeric' }) + ' ' + time;
}

// Marks the words searched for, as text only.
function marked(text, q) {
  if (!q) return document.createTextNode(text);
  const frag = document.createDocumentFragment();
  const low = text.toLowerCase(), lq = q.toLowerCase();
  let i = 0, j;
  while ((j = low.indexOf(lq, i)) >= 0) {
    frag.append(text.slice(i, j), el('mark', { text: text.slice(j, j + q.length) }));
    i = j + q.length;
  }
  frag.append(text.slice(i));
  return frag;
}

function applyTheme() {
  const t = S.state && S.state.settings.theme;
  if (t === 'light' || t === 'dark') document.documentElement.dataset.theme = t;
  else delete document.documentElement.dataset.theme;
}
