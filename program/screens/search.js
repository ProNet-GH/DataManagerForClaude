// Data Manager for Claude - the search results. SPDX-License-Identifier: GPL-3.0-only
'use strict';

async function showSearch(q) {
  const main = $('#main');
  $('#searchBox').value = q;
  const page = el('div', { class: 'page hits' }, el('h1', { text: tr('search.title', { words: '“' + q + '”' }) }),
    el('p', { class: 'lead', text: tr('search.searching') }));
  clear(main, page);
  let r;
  try { r = await api('/api/search?q=' + encodeURIComponent(q)); } catch (e) { return fail(e); }
  if (S.q !== q || S.view !== 'search') return;
  page.querySelector('.lead').textContent = !r.hits.length ? tr('common.nothingFound')
    : r.full ? tr('search.first', { n: fmtNum(r.hits.length) }) : trn('search.finds', r.hits.length);
  let kind = null;
  for (const h of r.hits) {
    if (h.kind !== kind) { kind = h.kind; page.append(el('h2', { text: kindInfo(kind).name })); }
    page.append(el('div', { class: 'hit', onclick: () => go('kind', h.kind, { open: h.id, msg: h.msg }) },
      el('div', { class: 'data', dir: 'auto', style: 'font-weight:600', text: shownName(h) }),
      el('div', { class: 'sm', text: groupName(h.group) + (h.count > 1 ? ' · ' + trn('search.times', h.count) : '') }),
      el('div', { class: 'data', dir: 'auto' }, h.nameOnly ? tr('search.nameMatches') : marked(h.snippet, q))));
  }
}
