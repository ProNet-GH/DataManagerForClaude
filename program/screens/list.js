// Data Manager for Claude - the list of one kind of things, with ticks and keyboard. SPDX-License-Identifier: GPL-3.0-only
'use strict';

// Lists with the keyboard: Up and Down move, Home and End jump, Enter opens, Space ticks. A group that can be closed is
// a line of the list too: Enter and Space open and close it.
const LIST_LINES = '.row, button.group';
const MAX_ROWS = 3000;
function listKeys(e, rows) {
  const row = e.target.closest && e.target.closest(LIST_LINES);
  if (!row || e.ctrlKey || e.altKey) return;
  const all = [...rows.querySelectorAll(LIST_LINES)], i = all.indexOf(row);
  const to = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: all.length - 1, PageDown: i + 10, PageUp: i - 10 }[e.key];
  if (to !== undefined) {
    const next = all[Math.max(0, Math.min(all.length - 1, to))];
    e.preventDefault();
    row.tabIndex = -1; next.tabIndex = 0; next.focus(); next.scrollIntoView({ block: 'nearest' });
  } else if (e.key === 'Enter') { e.preventDefault(); row.click(); }
  else if (e.key === ' ') { e.preventDefault(); (row.querySelector('input[type=checkbox]') || row).click(); }
}

// placeOf: the group of its own a chat stands in, or '' for an open chat and everything else.
const placeOf = it => PLACES.includes(it.place) ? it.place : '';
// isFolded: in a closed group. While the list is filtered every group is open, so nothing found stays hidden.
const isFolded = it => placeOf(it) !== '' && !S.filter && !S.openPlaces.has(it.place);

// listGroups: the items per group, in the order the program gives them.
function listGroups(items) {
  const groups = new Map();
  for (const it of items) {
    const key = placeOf(it) ? 'place:' + it.place : 'group:' + it.group;
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(it);
  }
  return groups;
}

// groupHead: the line above a group; for archived chats and the like a button that opens and closes it.
function groupHead(key, items, redraw) {
  const place = placeOf(items[0]), count = el('span', { text: fmtNum(items.length) });
  if (!place) return el('div', { class: 'group' }, el('span', { text: groupName(items[0].group) }), count);
  const name = el('span', { text: tr('place.' + place) });
  if (S.filter) return el('div', { class: 'group' }, name, count);
  const open = S.openPlaces.has(place);
  return el('button', { class: 'group', type: 'button', 'data-id': key, 'aria-expanded': String(open), tabindex: '-1', onclick: () => {
    if (open) S.openPlaces.delete(place); else S.openPlaces.add(place);
    redraw();
  } }, name, count);
}

async function showKind(kind, opts) {
  opts = opts || {};
  const main = $('#main');
  const info = kindInfo(kind);
  if (S.state.settings.kinds[kind] === 'off') {
    clear(main, el('div', { class: 'page' }, el('h1', { text: info.name }),
      el('p', { class: 'lead', text: tr('list.switchedOff') }),
      el('button', { text: tr('list.openSettings'), onclick: () => go('settings') })));
    return;
  }
  if (!opts.keep || S.kind !== kind) { S.sel.clear(); S.filter = ''; if (!opts.keep) S.cur = null; }
  S.kind = kind;
  const rows = el('div', { class: 'rows' }, el('div', { class: 'loading', text: tr('common.loading') }));
  const filter = el('input', { type: 'text', placeholder: tr('list.filterHint'), value: S.filter, 'aria-label': tr('list.filter') });
  const selAll = el('input', { type: 'checkbox', title: tr('list.tickAll'), 'aria-label': tr('list.tickAll') });
  const selbar = el('div', { class: 'selbar hidden' });
  const detail = el('div', { class: 'detail' }, el('div', { class: 'empty', text: tr('list.clickSomething') }));
  clear(main, el('div', { class: 'split' },
    el('div', { class: 'list' },
      el('div', { class: 'listhead' }, el('h1', { text: info.name }), el('div', { class: 'muted', style: 'font-size:12px', text: info.desc }),
        el('div', { class: 'filter' }, selAll, filter)),
      rows, selbar),
    detail));
  try {
    const r = await api('/api/items?kind=' + kind);
    S.items = r.items; S.access = r.access;
  } catch (e) { return fail(e); }
  const shown = () => {
    const f = S.filter.toLowerCase();
    return S.items.filter(it => !f || (it.name + ' ' + plainName(it) + ' ' + it.group + ' ' + groupName(it.group) + ' ' + (it.sub || '')).toLowerCase().includes(f));
  };
  const drawSel = () => {
    const n = S.sel.size;
    selbar.classList.toggle('hidden', n === 0);
    if (!n) return;
    const chosen = S.items.filter(it => S.sel.has(it.id));
    const canDel = chosen.every(it => it.access === 'manage');
    clear(selbar, el('span', { class: 'grow', text: trn('list.ticked', n) }),
      el('button', { class: 'primary', text: tr('common.export'), onclick: () => exportItems([...S.sel]) }),
      el('button', { class: 'danger', text: tr('common.delete'), disabled: !canDel, title: canDel ? tr('list.toRecycleBin') : tr('list.someViewOnly'),
        onclick: () => deleteItems(chosen) }),
      el('button', { class: 'ghost', text: tr('list.clear'), onclick: () => { S.sel.clear(); drawRows(); drawSel(); } }));
  };
  const itemRow = it => {
    const box = el('input', { type: 'checkbox', checked: S.sel.has(it.id), 'aria-label': tr('list.tick', { name: shownName(it) }),
      onclick: e => { e.stopPropagation(); e.target.checked ? S.sel.add(it.id) : S.sel.delete(it.id); drawSel(); } });
    const badges = [];
    if (it.access !== 'manage') badges.push(el('span', { class: 'badge', text: tr('list.viewOnly') }));
    if (hasNote(it, 'openNow')) badges.push(el('span', { class: 'badge ok', text: tr('list.openNow') }));
    if (hasNote(it, 'folderGone')) badges.push(el('span', { class: 'badge warn', text: tr('list.leftover') }));
    const small = [placeOf(it) ? own(groupName(it.group)) : '', plainName(it) ? own(it.name) : '',
      it.sizing ? tr('list.counting') : fmtSize(it.size), fmtDate(it.mod)].filter(Boolean).join(' · ');
    return el('div', { class: 'row' + (S.cur === it.id ? ' on' : ''), 'data-id': it.id, tabindex: '-1', onclick: () => openItem(it.id, detail, rows) },
      box, el('div', { class: 't' }, el('div', { class: 'nm data', dir: 'auto', title: it.name, text: shownName(it) }),
        el('div', { class: 'sm' }, small, badges)));
  };
  const drawRows = () => {
    const list = shown(), visible = list.filter(it => !isFolded(it));
    const kids = [];
    let left = MAX_ROWS;
    if (!list.length) kids.push(el('div', { class: 'empty', text: S.items.length ? tr('list.noMatch') : tr('common.nothingFound') }));
    for (const [key, items] of listGroups(list)) {
      kids.push(groupHead(key, items, drawRows));
      if (isFolded(items[0])) continue;
      if (placeOf(items[0]) && TEXTS['place.' + items[0].place + 'Hint']) kids.push(el('div', { class: 'grouphint', text: tr('place.' + items[0].place + 'Hint') }));
      kids.push(items.slice(0, left).map(itemRow));
      left = Math.max(0, left - items.length);
    }
    if (visible.length > MAX_ROWS) kids.push(el('div', { class: 'empty', text: tr('list.first3000') }));
    const had = rows.contains(document.activeElement) && document.activeElement.dataset.id;
    clear(rows, kids);
    const back = had && rows.querySelector('[data-id="' + CSS.escape(had) + '"]');
    if (back) { back.tabIndex = 0; back.focus(); }
    const first = back || rows.querySelector('.row.on') || rows.querySelector(LIST_LINES);
    if (first) first.tabIndex = 0;   // Tab reaches the list once; the arrow keys move inside it
    selAll.checked = visible.length > 0 && visible.every(it => S.sel.has(it.id));
  };
  rows.addEventListener('keydown', e => listKeys(e, rows));
  filter.addEventListener('input', () => { S.filter = filter.value; drawRows(); });
  selAll.addEventListener('change', () => { for (const it of shown()) if (!isFolded(it)) selAll.checked ? S.sel.add(it.id) : S.sel.delete(it.id); drawRows(); drawSel(); });
  const want = S.items.find(it => it.id === (opts.open || (opts.keep && S.cur)));
  if (opts.open && want && placeOf(want)) S.openPlaces.add(want.place);   // found by the search or on the Overview: show where it stands
  drawRows(); drawSel();
  if (want) openItem(want.id, detail, rows, opts);
}

function markRow(rows, id) {
  S.cur = id;
  for (const r of rows.querySelectorAll('.row')) r.classList.toggle('on', r.dataset.id === id);
  const on = rows.querySelector('.row.on');
  if (on) on.scrollIntoView({ block: 'nearest' });
}
