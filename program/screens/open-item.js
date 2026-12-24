// Data Manager for Claude - what is shown beside the list: a file, its copies, a folder or a chat. SPDX-License-Identifier: GPL-3.0-only
'use strict';

async function openItem(id, detail, rows, opts) {
  opts = opts || {};
  markRow(rows, id);
  clear(detail, el('div', { class: 'loading', text: tr('common.opening') }));
  let r;
  try { r = await api('/api/item?id=' + id); } catch (e) { return fail(e); }
  const it = r.item;
  const head = el('div', { class: 'dhead' });
  const body = el('div', { class: 'dbody' });
  clear(detail, head, body);
  const tools = el('div', { class: 'tools' });
  const subline = [placeOf(it) ? tr('place.' + it.place) : null, groupName(it.group), it.sub && it.sub !== it.group ? own(it.sub) : null,
    plainName(it) ? own(it.name) : null].filter(Boolean).join(' · ');
  clear(head, el('h2', { class: 'data', dir: 'auto', text: shownName(it) }), el('div', { class: 'sm', text: subline }),
    el('div', { class: 'sm data', dir: 'ltr', text: it.path }), tools);
  if (it.note) body.append(el('div', { class: 'note', text: noteText(it) }));
  const itemTools = () => [
    el('button', { text: tr('common.export'), onclick: () => exportItems([it.id]) }),
    it.access === 'manage' ? el('button', { class: 'danger', text: tr('common.delete'), onclick: () => deleteItems([it]) }) : null,
  ];
  if (it.type === 'chat') return showChat(it, head, body, tools, itemTools, opts);
  if (it.type === 'dir') return showDir(it, body, tools, itemTools, '');
  if (it.type === 'bundle') {
    const files = r.files || [];
    const tabs = el('div', { class: 'tabs' });
    const view = el('div');
    body.append(tabs, view);
    const pick = f => {
      for (const b of tabs.children) b.classList.toggle('on', b.dataset.f === f);
      showFile(it, f, view, tools, itemTools);
    };
    for (const f of files) tabs.append(el('button', { dir: 'ltr', 'data-f': f.rel, text: f.rel, onclick: () => pick(f.rel) }));
    if (files.length) pick(files[0].rel); else clear(view, el('div', { class: 'empty', text: tr('common.emptyFolder') }));
    return;
  }
  const view = el('div');
  body.append(view);
  showFile(it, '', view, tools, itemTools);
}

// One file: view, edit (with a copy kept first), its copies and the before/after view.
async function showFile(it, f, view, tools, itemTools) {
  clear(view, el('div', { class: 'loading', text: tr('common.opening') }));
  let r;
  try { r = await api('/api/file?id=' + it.id + '&f=' + encodeURIComponent(f)); } catch (e) { return fail(e); }
  const info = el('div', { class: 'muted', style: 'font-size:12px;margin-bottom:8px',
    text: fmtSize(r.size) + ' · ' + tr('file.changed', { date: fmtDate(r.modTime) }) + (r.copies ? ' · ' + trn('file.olderCopies', r.copies) : '') +
      (r.hidden ? ' · ' + r.hidden : '') });
  const editBtn = r.editable ? el('button', { class: 'primary', text: tr('file.edit') }) : null;
  const histBtn = r.copies ? el('button', { text: tr('file.olderCopiesButton', { n: fmtNum(r.copies) }), onclick: () => showCopies(it, f, view, tools, itemTools) }) : null;
  clear(tools, editBtn, histBtn, itemTools());
  if (!r.text) {
    clear(view, info, el('div', { class: 'note', text: tr('file.notText') }));
    return;
  }
  const pre = el('pre', { class: 'view' });
  pre.append(marked(r.content, S.q));
  clear(view, info, r.truncated ? el('div', { class: 'note warn', text: tr('file.tooBig') }) : null, pre);
  if (it.access !== 'manage' && (it.type === 'text' || it.type === 'bundle') && !it.fixed) {
    view.prepend(el('div', { class: 'note' }, trx('file.viewOnly', { kind: kindInfo(it.kind).name, settings: settingsLink() })));
  }
  if (!editBtn) return;
  editBtn.addEventListener('click', () => {
    const ta = el('textarea', { class: 'edit', spellcheck: 'false', 'aria-label': tr('file.text') });
    ta.value = r.content;
    const save = el('button', { class: 'primary', text: tr('common.save') });
    const cancel = el('button', { text: tr('common.cancel') });
    clear(tools, save, cancel, el('span', { class: 'muted', style: 'align-self:center;font-size:12px', text: tr('file.copyFirst') }));
    clear(view, info, ta);
    ta.focus();
    const doSave = async () => {
      save.disabled = true;
      try {
        const res = await post('/api/save', { id: it.id, f, content: ta.value, mod: r.mod });
        toast(res.saved ? tr('file.saved') : tr('file.noChanges'));
        showFile(it, f, view, tools, itemTools);
      } catch (e) { save.disabled = false; fail(e); }
    };
    save.addEventListener('click', doSave);
    ta.addEventListener('keydown', e => { if (e.ctrlKey && e.key.toLowerCase() === 's') { e.preventDefault(); doSave(); } });
    cancel.addEventListener('click', () => {
      if (ta.value !== r.content && !confirm(tr('file.throwAway'))) return;
      showFile(it, f, view, tools, itemTools);
    });
  });
}

async function showCopies(it, f, view, tools, itemTools) {
  let r;
  try { r = await api('/api/copies?id=' + it.id + '&f=' + encodeURIComponent(f)); } catch (e) { return fail(e); }
  const back = el('button', { text: tr('copies.backToFile'), onclick: () => showFile(it, f, view, tools, itemTools) });
  clear(tools, back);
  const list = el('table', {}, el('tr', {}, el('th', { text: tr('copies.made') }), el('th', { class: 'num', text: tr('common.size') }), el('th')),
    r.copies.map(c => el('tr', {}, el('td', { text: fmtDate(c.time) }), el('td', { class: 'num', text: fmtSize(c.size) }),
      el('td', { class: 'num' }, el('button', { text: tr('copies.compare'), onclick: () => showCompare(it, f, c, view, tools, itemTools) })))));
  clear(view, el('p', { class: 'muted', text: trn('copies.about', S.state.settings.keepCopiesDays) }), list);
}

async function showCompare(it, f, c, view, tools, itemTools) {
  let r;
  try { r = await api('/api/compare?id=' + it.id + '&f=' + encodeURIComponent(f) + '&c=' + encodeURIComponent(c.name)); } catch (e) { return fail(e); }
  const restore = it.access === 'manage' ? el('button', { class: 'primary', text: tr('copies.goBack'), onclick: async () => {
    if (!confirm(tr('copies.confirm'))) return;
    try { await post('/api/restore', { id: it.id, f, c: c.name }); toast(tr('copies.restored')); showFile(it, f, view, tools, itemTools); } catch (e) { fail(e); }
  } }) : null;
  clear(tools, el('button', { text: tr('copies.back'), onclick: () => showCopies(it, f, view, tools, itemTools) }), restore);
  const box = el('div', { class: 'diff' });
  if (r.tooDifferent) {
    box.append(el('div', { class: 's', text: tr('copies.tooDifferent') }));
    box.append(el('div', { text: r.before }));
  } else if (!r.diff.length || r.diff.every(d => d.op === '=')) {
    box.append(el('div', { class: 's', text: tr('copies.same') }));
  } else {
    // Long runs of unchanged lines are folded, so the changes stand out.
    const d = r.diff;
    for (let i = 0; i < d.length; i++) {
      if (d[i].op === '=') {
        let j = i;
        while (j < d.length && d[j].op === '=') j++;
        const run = j - i;
        if (run > 8) {
          const keepStart = i === 0 ? 0 : 3, keepEnd = j === d.length ? 0 : 3;
          for (let k = i; k < i + keepStart; k++) box.append(el('div', { text: '  ' + d[k].text }));
          box.append(el('div', { class: 's', text: '… ' + trn('copies.unchanged', run - keepStart - keepEnd) + ' …' }));
          for (let k = j - keepEnd; k < j; k++) box.append(el('div', { text: '  ' + d[k].text }));
          i = j - 1;
          continue;
        }
      }
      box.append(el('div', { class: d[i].op === '+' ? 'a' : d[i].op === '-' ? 'd' : '', text: (d[i].op === '=' ? ' ' : d[i].op) + ' ' + d[i].text }));
    }
  }
  clear(view, el('p', { class: 'muted' }, trx('copies.compared', { date: fmtDate(c.time),
    added: el('span', { class: 'st-new', text: tr('copies.added') }), removed: el('span', { class: 'st-changed', text: tr('copies.removed') }) })), box);
}

async function showDir(it, body, tools, itemTools, f) {
  clear(tools, itemTools());
  let r;
  try { r = await api('/api/dir?id=' + it.id + '&f=' + encodeURIComponent(f)); } catch (e) { return fail(e); }
  const crumbs = el('div', { class: 'crumbs', dir: 'ltr', style: RTL ? 'justify-content:flex-end' : null }, el('button', { class: 'link', text: it.name, onclick: () => showDir(it, body, tools, itemTools, '') }));
  if (f) {
    const parts = f.split('/');
    parts.forEach((p, i) => crumbs.append(' / ', el('button', { class: 'link', text: p, onclick: () => showDir(it, body, tools, itemTools, parts.slice(0, i + 1).join('/')) })));
  }
  const keep = body.querySelector('.note');
  clear(body, keep, crumbs);
  if (!r.entries.length) { body.append(el('div', { class: 'empty', text: tr('common.emptyFolder') })); return; }
  body.append(el('table', {}, el('tr', {}, el('th', { text: tr('common.name') }), el('th', { text: tr('common.changed') }), el('th', { class: 'num', text: tr('common.size') })),
    r.entries.map(e => el('tr', { style: e.dir || e.text ? 'cursor:pointer' : '',
      onclick: () => e.dir ? showDir(it, body, tools, itemTools, e.rel) : e.text ? showDirFile(it, body, tools, itemTools, e.rel) : null },
    el('td', {}, e.dir ? '📁 ' : '', el('bdi', { text: e.name })), el('td', { text: fmtDate(e.mod) }), el('td', { class: 'num', text: e.dir ? '' : fmtSize(e.size) })))));
}

async function showDirFile(it, body, tools, itemTools, rel) {
  const up = rel.includes('/') ? rel.slice(0, rel.lastIndexOf('/')) : '';
  const view = el('div');
  clear(body, el('div', { class: 'crumbs' }, el('button', { class: 'link', text: tr('folder.back'), onclick: () => showDir(it, body, tools, itemTools, up) }),
    el('span', { class: 'muted', dir: 'ltr', text: ' ' + rel })), view);
  showFile(it, rel, view, tools, itemTools);
}

// One folded line for tool steps in a row: "Used 12 tools (Read, Edit, Bash)"; a single step stays as it is.
function toolRun() {
  const box = el('div'), steps = [];
  let group = null;
  const label = () => {
    const used = steps.filter(s => s.m.step === 'use'), names = [...new Set(used.map(s => s.m.tool))];
    const failed = steps.filter(s => s.m.step === 'failed').length;
    return trn('chat.usedTools', used.length || steps.length) + (names.length ? ' (' + names.slice(0, 4).map(own).join(comma()) + (names.length > 4 ? comma() + '…' : '') + ')' : '') +
      (failed ? ' · ' + trn('chat.failed', failed) : '');
  };
  return {
    box,
    add(node, m) {
      steps.push({ node, m });
      if (steps.length === 1) { box.append(node); return; }
      if (!group) {
        group = el('details', { class: 'tools' }, el('summary'));
        box.replaceChildren(group); group.append(steps[0].node);
      }
      group.append(node);
      group.classList.toggle('failed', steps.some(s => s.m.step === 'failed'));
      group.querySelector('summary').textContent = label();
    },
  };
}
const stepTitle = m => m.step === 'use' ? tr('chat.used', { name: m.tool }) : tr(m.step === 'failed' ? 'chat.resultFailed' : 'chat.result');

async function showChat(it, head, body, tools, itemTools, opts) {
  clear(tools, itemTools());
  const pageSize = 300;
  let from = 0;
  if (opts.msg >= 0) from = Math.max(0, opts.msg - 30);
  const list = el('div');
  body.append(list);
  const load = async (start, append) => {
    let r;
    try { r = await api('/api/chat?id=' + it.id + '&from=' + start + '&n=' + pageSize); } catch (e) { return fail(e); }
    if (!append) {
      clear(list);
      head.querySelector('.sm').textContent = [groupName(it.group), trn('chat.messages', r.total), it.sub && own(it.sub)].filter(Boolean).join(' · ');
      if (start > 0) list.append(el('button', { text: tr('chat.earlier'), onclick: () => load(0, false) }));
    }
    const more = list.querySelector('.more');
    if (more) more.remove();
    let run = null;   // a run of tool steps in a row is folded into one line
    r.msgs.forEach((m, k) => {
      const n = r.from + k;
      if (m.role === 'tool') {
        if (!run) { run = toolRun(); list.append(run.box); }
        run.add(el('details', { class: 'tool', 'data-n': n }, el('summary', { text: stepTitle(m) }), el('pre', {}, marked(m.detail || '', S.q))), m);
        return;
      }
      run = null;
      const who = m.role === 'you' ? tr('chat.you') : m.role === 'claude' ? own('Claude') : '';
      list.append(el('div', { class: 'msg ' + m.role + (n === opts.msg ? ' hit' : ''), dir: 'auto', 'data-n': n },
        who ? el('div', { class: 'who', dir: RTL ? 'rtl' : 'ltr', text: who + (m.time ? ' · ' + fmtDate(m.time) : '') }) : null, marked(m.step === 'picture' ? tr('chat.picture') : m.text || '', S.q)));
    });
    if (r.from + r.msgs.length < r.total) {
      list.append(el('button', { class: 'more', text: trn('chat.more', r.total - r.from - r.msgs.length),
        onclick: () => load(r.from + r.msgs.length, true) }));
    }
    if (!r.total) list.append(el('div', { class: 'empty', text: tr('chat.empty') }));
    if (!append && opts.msg >= 0) {
      const hit = list.querySelector('[data-n="' + opts.msg + '"]');
      if (hit) { if (hit.tagName === 'DETAILS') hit.open = true; const box = hit.closest('details.tools'); if (box) box.open = true; setTimeout(() => hit.scrollIntoView({ block: 'center' }), 50); }
    }
  };
  load(from, false);
}
