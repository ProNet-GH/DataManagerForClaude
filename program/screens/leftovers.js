// Data Manager for Claude - the Leftovers screen. SPDX-License-Identifier: GPL-3.0-only
'use strict';

async function showLeftovers() {
  const main = $('#main');
  const page = el('div', { class: 'page' }, el('h1', { text: tr('nav.leftovers') }),
    el('p', { class: 'lead', text: tr('leftovers.lead') }));
  clear(main, page);
  let r;
  try { r = await api('/api/leftovers'); } catch (e) { return fail(e); }
  if (!r.leftovers.length) { page.append(el('div', { class: 'note', text: tr('leftovers.none') })); return; }
  if (!r.canDelete) page.append(el('div', { class: 'note' }, trx('leftovers.turnOn', { settings: settingsLink() })));
  page.append(el('table', {}, el('tr', {}, el('th', { text: tr('leftovers.project') }), el('th', { class: 'num', text: tr('kind.chats') }), el('th', { class: 'num', text: tr('kind.memory') }),
    el('th', { class: 'num', text: tr('common.size') }), el('th')),
  r.leftovers.map(p => el('tr', {},
    el('td', {}, el('bdi', { text: p.name }), el('div', { class: 'muted data', dir: p.cwd ? 'ltr' : null, style: 'font-size:12px;overflow-wrap:anywhere', text: p.cwd || tr('leftovers.claudeFolder', { name: p.folder }) })),
    el('td', { class: 'num', text: p.chats }), el('td', { class: 'num', text: p.memory }), el('td', { class: 'num', text: fmtSize(p.size) }),
    el('td', { class: 'num' }, el('div', { class: 'row2', style: 'justify-content:flex-end;flex-wrap:nowrap' },
      el('button', { text: tr('common.export'), onclick: async () => {
        toast(tr('export.making'));
        try { showExported(await post('/api/export', { folder: p.folder, readable: S.state.settings.readablePages })); } catch (e) { fail(e); }
      } }),
      el('button', { class: 'danger', text: tr('common.delete'), disabled: !r.canDelete, onclick: async () => {
        if (!confirm(tr('leftovers.confirm', { name: p.name, chats: trn('leftovers.chats', p.chats), memory: trn('leftovers.memory', p.memory) }) +
          '\n\n' + tr('leftovers.tip'))) return;
        try { await post('/api/leftovers/delete', { folder: p.folder }); toast(tr('delete.moved')); await loadState(); showLeftovers(); } catch (e) { fail(e); }
      } })))))));
}
