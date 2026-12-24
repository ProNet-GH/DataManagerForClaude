// Data Manager for Claude - exporting, deleting and importing. SPDX-License-Identifier: GPL-3.0-only
'use strict';

async function exportItems(ids) {
  const readable = S.state.settings.readablePages;
  toast(tr('export.chooseWhere'));
  try {
    const r = await post('/api/export', { ids, readable });
    showExported(r);
  } catch (e) { fail(e); }
}

function showExported(r) {
  if (r.cancelled) return toast(tr('export.cancelled'));
  toast(trn('export.done', r.files, { size: fmtSize(r.size) }));
  const dlg = el('div', { class: 'note', style: 'position:fixed;inset-inline-end:18px;bottom:60px;max-width:440px;z-index:8;box-shadow:0 4px 18px rgba(0,0,0,.18)' },
    el('div', { style: 'font-weight:600', text: tr('export.ready') }),
    el('div', { class: 'data', dir: 'ltr', style: 'overflow-wrap:anywhere;font-size:13px', text: r.path }),
    el('div', { class: 'muted', style: 'font-size:12px', text: [trn('export.files', r.files), fmtSize(r.size), r.chats ? trn('export.pages', r.chats) : null].filter(Boolean).join(' · ') }),
    el('div', { class: 'row2', style: 'margin-top:8px' },
      el('button', { class: 'primary', text: tr('export.showInFolder'), onclick: () => post('/api/reveal', { path: r.path }).catch(fail) }),
      el('button', { text: tr('export.ok'), onclick: () => dlg.remove() })));
  document.body.append(dlg);
}

async function deleteItems(items) {
  const names = items.slice(0, 5).map(it => '• ' + own(it.name)).join('\n') + (items.length > 5 ? '\n' + trn('delete.andMore', items.length - 5) : '');
  if (!confirm(trn('delete.confirm', items.length) + '\n\n' + names + '\n\n' + tr('delete.getBack'))) return;
  try {
    const r = await post('/api/delete', { ids: items.map(it => it.id) });
    toast(tr('delete.movedCount', { n: fmtNum(r.deleted) }) + (r.skipped ? ' (' + trn('delete.skipped', r.skipped) + ')' : ''));
    S.sel.clear(); S.cur = null;
    await loadState();
    go('kind', S.kind);
  } catch (e) { fail(e); }
}


async function showTransfer() {
  const main = $('#main');
  const st = S.state;
  const readable = el('input', { type: 'checkbox', checked: st.settings.readablePages, id: 'rp' });
  const kindsOn = KINDS.filter(x => st.settings.kinds[x.k] !== 'off');
  const page = el('div', { class: 'page' },
    el('h1', { text: tr('nav.transfer') }),
    el('p', { class: 'lead', text: tr('transfer.lead') }),
    el('h2', { text: tr('transfer.export') }),
    el('div', { class: 'set' },
      el('div', { class: 'line' }, el('div', { class: 't' }, tr('transfer.pick'), el('div', { class: 'sm', text: tr('transfer.pickHint') })),
        el('div', { class: 'row2' }, kindsOn.map(x => el('button', { text: tr('transfer.all', { kind: x.name }), onclick: () => exportKind(x.k, readable.checked) })))),
      el('div', { class: 'line' }, el('label', { class: 't', for: 'rp' }, tr('transfer.readable'),
        el('div', { class: 'sm', text: tr('transfer.readableHint') })), readable),
      el('div', { class: 'line' }, el('div', { class: 't' }, tr('transfer.where'), el('div', { class: 'sm', text: tr('transfer.whereHint') })))),
    el('h2', { text: tr('transfer.import') }),
    el('p', { class: 'muted', text: tr('transfer.importHint') }));
  const pickZip = el('input', { type: 'file', accept: '.zip,application/zip', class: 'hidden' });
  const preview = el('div');
  page.append(el('div', { class: 'row2' }, el('button', { class: 'primary', text: tr('transfer.chooseZip'), onclick: () => pickZip.click() }), pickZip), preview);
  pickZip.addEventListener('change', () => { if (pickZip.files[0]) openImport(pickZip.files[0], preview); pickZip.value = ''; });

  const pickMem = el('input', { type: 'file', accept: '.zip,application/zip', class: 'hidden' });
  page.append(el('h2', { text: tr('transfer.webMemory') }),
    el('p', { class: 'muted', text: tr('transfer.webMemoryHint') }),
    el('button', { text: tr('transfer.openMemoryZip'), disabled: st.settings.kinds.memory === 'off', onclick: () => pickMem.click() }), pickMem);
  pickMem.addEventListener('change', async () => {
    const f = pickMem.files[0];
    pickMem.value = '';
    if (!f) return;
    try { const r = await upload('/api/webmemory', f); toast(trn('transfer.memoryOpened', r.files)); await loadState(); } catch (e) { fail(e); }
  });
  clear(main, page);
}

async function exportKind(kind, readable) {
  try {
    const r = await api('/api/items?kind=' + kind);
    if (!r.items.length) return toast(tr('export.nothing'));
    toast(tr('export.making'));
    showExported(await post('/api/export', { ids: r.items.map(it => it.id), readable }));
  } catch (e) { fail(e); }
}

// compareText: for files that can't be imported yet, how they compare with yours ("2 new, 108 same as yours").
function compareText(entries) {
  const c = k => entries.filter(e => e.compare === k).length;
  const parts = [];
  if (c('new')) parts.push(tr('compare.new', { n: fmtNum(c('new')) }));
  if (c('changed')) parts.push(tr('compare.changed', { n: fmtNum(c('changed')) }));
  if (c('same')) parts.push(tr('compare.same', { n: fmtNum(c('same')) }));
  return parts.join(comma());
}

async function openImport(file, box) {
  clear(box, el('div', { class: 'loading', text: tr('import.reading') }));
  let s;
  try { s = await upload('/api/import/open', file); } catch (e) { clear(box); return fail(e); }
  // One line per item; the files of a chat or command go together.
  const groups = new Map();
  for (const e of s.entries) {
    const key = e.kind + '\u0000' + e.name;
    if (!groups.has(key)) groups.set(key, { kind: e.kind, name: e.name, entries: [] });
    groups.get(key).entries.push(e);
  }
  const rows = [];
  const counts = { new: 0, changed: 0, same: 0, blocked: 0 };
  for (const g of groups.values()) {
    for (const e of g.entries) counts[e.status]++;
    const c = st => g.entries.filter(e => e.status === st).length;
    const n = c('new'), ch = c('changed'), same = c('same'), bl = c('blocked');
    const risky = g.entries.filter(e => e.risky).length;
    // Files that can make Claude run programs are never ticked for the user.
    const pick = el('input', { type: 'checkbox', checked: n > 0 && !risky, disabled: n + ch === 0, 'aria-label': tr('import.pick', { name: g.name }) });
    const repl = ch ? el('label', { class: 'row2', style: 'font-size:12px' }, el('input', { type: 'checkbox' }), trn('import.replace', ch)) : null;
    if (repl) repl.querySelector('input').addEventListener('change', ev => { if (ev.target.checked) pick.checked = true; });
    const riskBox = risky ? el('label', { class: 'risk' }, el('input', { type: 'checkbox' }),
      el('span', { text: trn('import.risky', risky) })) : null;
    if (riskBox) riskBox.querySelector('input').addEventListener('change', ev => { if (ev.target.checked) pick.checked = true; });
    const why = [...new Set(g.entries.filter(e => e.status === 'blocked').map(e => e.why))].join('; ');
    const cmp = compareText(g.entries.filter(e => e.status === 'blocked'));
    const status = [n ? el('span', { class: 'st-new', text: trn('import.new', n) }) : null,
      ch ? el('span', { class: 'st-changed', text: trn('import.changed', ch) }) : null,
      same ? el('span', { class: 'st-same', text: tr('import.same', { n: fmtNum(same) }) }) : null,
      bl ? el('span', { class: 'st-blocked', text: tr('import.blockedWhy', { n: fmtNum(bl), why }) + (cmp ? ' (' + cmp + ')' : '') }) : null].filter(Boolean);
    rows.push({ g, pick, repl, riskBox, tr: el('tr', {}, el('td', {}, pick),
      el('td', {}, el('bdi', { text: g.name }), el('div', { class: 'muted data', dir: 'ltr', style: 'font-size:12px;overflow-wrap:anywhere', text: g.entries[0].file })),
      el('td', { text: kindInfo(g.kind).name }),
      el('td', {}, status.flatMap((x, i) => i ? [' · ', x] : [x]), repl, riskBox)) });
  }
  const apply = el('button', { class: 'primary', text: tr('import.apply') });
  clear(box,
    el('p', {}, tr('import.madeBy', { date: fmtDate(s.created), app: s.app }), ' ',
      el('span', { class: 'st-new', text: trn('import.new', counts.new) }), comma(),
      el('span', { class: 'st-changed', text: trn('import.changed', counts.changed) }), comma(),
      el('span', { class: 'st-same', text: tr('import.same', { n: fmtNum(counts.same) }) }), comma(),
      el('span', { class: 'st-blocked', text: tr('import.blocked', { n: fmtNum(counts.blocked) }) }),
      (blockedCmp => blockedCmp ? ' (' + blockedCmp + ')' : '')(compareText(s.entries.filter(e => e.status === 'blocked'))), '.'),
    el('table', {}, el('tr', {}, el('th'), el('th', { text: tr('import.item') }), el('th', { text: tr('common.kind') }), el('th', { text: tr('import.whatHappens') })), rows.map(r => r.tr)),
    el('div', { class: 'row2', style: 'margin-top:12px' }, apply, el('button', { text: tr('common.cancel'), onclick: () => clear(box) })));
  apply.addEventListener('click', async () => {
    const picks = [];
    let runs = 0;
    for (const r of rows) {
      if (!r.pick.checked) continue;
      const replace = !!(r.repl && r.repl.querySelector('input').checked);
      const allowRuns = !!(r.riskBox && r.riskBox.querySelector('input').checked);
      for (const e of r.g.entries) {
        if (e.risky && !allowRuns) continue;
        if (e.status === 'new' || (e.status === 'changed' && replace)) {
          picks.push({ i: e.i, replace: e.status === 'changed', runsPrograms: !!e.risky });
          if (e.risky) runs++;
        }
      }
    }
    if (!picks.length) return toast(tr('import.nothingTicked'));
    if (!confirm(trn('import.confirm', picks.length) + (runs ? '\n\n' + trn('import.confirmRisky', runs) : ''))) return;
    apply.disabled = true;
    try {
      const res = await post('/api/import/apply', { id: s.id, picks });
      clear(box, el('div', { class: 'note' }, tr('import.done', { written: fmtNum(res.written), replaced: fmtNum(res.replaced) }) +
        (res.skipped ? ' ' + tr('import.skipped', { n: fmtNum(res.skipped) }) : '')),
      res.problems.length ? el('div', { class: 'note warn', text: tr('import.problems', { list: res.problems.join(' | ') }) }) : null);
      await loadState();
    } catch (e) { apply.disabled = false; fail(e); }
  });
}
