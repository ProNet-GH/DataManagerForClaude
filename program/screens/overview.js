// Data Manager for Claude - the Overview screen. SPDX-License-Identifier: GPL-3.0-only
'use strict';

// otherChats: the chats the big number leaves out (archived, automatic, not in the app), each on its own small line.
const otherChats = k => PLACES.filter(p => k.others && k.others[p])
  .map(p => el('div', { class: 'sm', text: own(tr('place.' + p)) + ': ' + fmtNum(k.others[p]) }));

async function showOverview() {
  const main = $('#main');
  const page = el('div', { class: 'page' }, el('h1', { text: tr('nav.overview') }),
    el('p', { class: 'lead', text: tr('overview.lead') }));
  clear(main, page);
  let ov;
  try { ov = await api('/api/overview'); } catch (e) { return fail(e); }
  const max = Math.max(1, ...ov.kinds.map(k => k.size));
  page.append(el('div', { class: 'cards' }, ov.kinds.map(k => el('div', { class: 'card', onclick: () => go('kind', k.k || k.kind) },
    el('div', { class: 'sm', text: kindInfo(k.kind).name }),
    el('div', { class: 'big' }, fmtNum(k.count), k.others ? el('span', { class: 'sm', text: tr('place.open') }) : null),
    otherChats(k),
    el('div', { class: 'sm', text: k.kind === 'other' && ov.sizing ? tr('overview.stillCounting', { size: fmtSize(k.size) }) : fmtSize(k.size) }),
    el('div', { class: 'bar' }, el('i', { style: 'width:' + Math.max(2, Math.round(k.size * 100 / max)) + '%' }))))));
  const access = S.state.settings.kinds;
  const viewOnly = Object.values(access).every(v => v !== 'manage');
  if (viewOnly) {
    page.append(el('div', { class: 'note', style: 'margin-top:16px' },
      trx('overview.viewOnly', { settings: settingsLink() })));
  }
  if (ov.leftovers > 0) {
    page.append(el('div', { class: 'note warn', style: 'margin-top:12px' },
      trn('overview.gone', ov.leftovers), ' ',
      el('button', { class: 'link', text: tr('overview.seeLeftovers'), onclick: () => go('leftovers') })));
  }
  page.append(el('h2', { text: tr('overview.biggest') }), el('table', {},
    el('tr', {}, el('th', { text: tr('common.name') }), el('th', { text: tr('common.kind') }), el('th', { class: 'num', text: tr('common.size') })),
    ov.biggest.map(b => el('tr', { style: 'cursor:pointer', onclick: () => go('kind', b.kind, { open: b.id }) },
      el('td', {}, el('bdi', { text: shownName(b) }),
        el('div', { class: 'muted', style: 'font-size:12px' }, groupName(b.group), plainName(b) ? [' · ', el('bdi', { text: b.name })] : null),
        bigNote(b) ? el('div', { class: 'note-sm', text: bigNote(b) }) : null),
      el('td', { text: kindInfo(b.kind).name }), el('td', { class: 'num', text: fmtSize(b.size) })))));
  page.append(el('p', { class: 'muted', style: 'margin-top:14px;font-size:12px',
    text: tr('overview.folder', { path: S.state.claudeFolder }) + (ov.secret ? ' · ' + tr('overview.secret', { size: fmtSize(ov.secret) }) : '') }));
}
