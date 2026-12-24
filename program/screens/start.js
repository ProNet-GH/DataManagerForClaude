// Data Manager for Claude - the window itself: signs of life, menu and start. Loaded last. SPDX-License-Identifier: GPL-3.0-only
'use strict';

// ---------- the window's signs of life (the program stops after its window is closed) ----------
// Every 5 seconds, and at once when a page opens (so a reload, or a second window, keeps the program running).
// When the program can't be reached twice in a row (it was closed by the uninstaller or an update, or it crashed),
// the window closes itself; where the browser doesn't allow that, it says so instead.
let missed = 0, stopped = false;
const ping = () => {
  if (stopped) return;
  fetch('/api/ping', { method: 'POST', credentials: 'same-origin', cache: 'no-store',
    headers: { 'Content-Type': 'application/json' }, body: '{}' })
    .then(() => { missed = 0; })
    .catch(() => { if (++missed >= 2) programStopped(); });   // only "no answer at all" counts, never an error answer
};
function programStopped() {
  stopped = true;
  window.close();
  document.title = tr('stopped.title');
  clear(document.body, el('div', { class: 'stopped' },
    el('h1', {}, tr('stopped.title')),
    el('p', {}, tr('stopped.text'))));
}
setInterval(ping, 5000);
ping();
document.addEventListener('visibilitychange', () => { if (!document.hidden) ping(); });
window.addEventListener('pagehide', () => navigator.sendBeacon('/api/bye', new Blob([''], { type: 'text/plain' })));

// ---------- navigation ----------
function renderNav() {
  const st = S.state, nav = $('#nav');
  const link = (view, label, n, kind, extra) => el('a', {
    class: (S.view === view && (!kind || S.kind === kind)) ? 'on' : '',
    onclick: () => go(view, kind),
  }, el('span', { text: label }), extra || (n !== undefined ? el('span', { class: 'n', text: fmtNum(n) }) : null));
  const kids = [link('overview', tr('nav.overview'))];
  for (const x of KINDS) {
    const acc = st ? st.settings.kinds[x.k] : 'view';
    kids.push(link('kind', x.name, acc === 'off' ? undefined : (st && st.counts[x.k]) || 0, x.k,
      acc === 'off' ? el('span', { class: 'tag', text: tr('nav.off') }) : null));
  }
  kids.push(el('hr'), link('leftovers', tr('nav.leftovers')), link('transfer', tr('nav.transfer')), link('settings', tr('nav.settings')));
  if (S.q) kids.push(el('hr'), link('search', tr('nav.search')));
  clear(nav, kids);
}

function go(view, kind, opts) {
  S.view = view;
  if (kind) S.kind = kind;
  renderNav();
  const main = $('#main');
  main.scrollTop = 0;
  if (!S.state || !S.state.ready) { clear(main, el('div', { class: 'loading', text: tr('common.looking') })); return; }
  ({ overview: showOverview, kind: () => showKind(kind || S.kind, opts), leftovers: showLeftovers, transfer: showTransfer,
     settings: showSettings, search: () => showSearch(S.q) })[view]();
}

async function loadState() {
  S.state = await api('/api/state');
  if (S.state.version) document.title = 'Data Manager for Claude ' + S.state.version;
  applyTheme();
  renderNav();
  return S.state;
}

async function start() {
  try {
    await loadTexts();
    await loadState();
    while (!S.state.ready) { await new Promise(r => setTimeout(r, 600)); await loadState(); }
    go('overview');
  } catch (e) { fail(e); }
}

$('#refreshBtn').addEventListener('click', async () => {
  try {
    toast(tr('toast.looking'));
    await post('/api/refresh');
    await loadState();
    go(S.view, S.kind, { keep: true });
    toast(tr('toast.upToDate'));
  } catch (e) { fail(e); }
});
$('#searchForm').addEventListener('submit', e => {
  e.preventDefault();
  S.q = $('#searchBox').value.trim();
  if (S.q.length < 2) { toast(tr('search.tooShort')); return; }
  go('search');
});
document.addEventListener('keydown', e => {
  if (e.ctrlKey && e.key.toLowerCase() === 'f' && !document.querySelector('textarea.edit')) { e.preventDefault(); $('#searchBox').focus(); }
});

start();
