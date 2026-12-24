// Data Manager for Claude - the Settings screen. SPDX-License-Identifier: GPL-3.0-only
'use strict';

function seg(options, value, onPick) {
  const box = el('div', { class: 'seg', role: 'radiogroup' });
  const draw = v => { for (const b of box.children) b.classList.toggle('on', b.dataset.v === v); };
  for (const [v, label] of options) box.append(el('button', { 'data-v': v, role: 'radio', text: label, onclick: () => { draw(v); onPick(v); } }));
  draw(value);
  return box;
}

// languageLine: "Swedish - Svenska"; the marks keep Arabic and Persian names in their place. English stands there once.
const languageLine = l => '\u2066' + (l.name === l.english ? l.name : l.english + ' - \u2068' + l.name + '\u2069') + '\u2069';

function showSettings(draft, draftWhere) {
  const st = S.state;
  const s = draft || JSON.parse(JSON.stringify(st.settings));
  let where = draftWhere || st.where;
  const main = $('#main');
  const lines = KINDS.map(x => el('div', { class: 'line' }, el('div', { class: 't' }, x.name, el('div', { class: 'sm', text: x.desc })),
    seg(x.k === 'other' ? [['off', tr('common.off')], ['view', tr('common.view')]] : [['off', tr('common.off')], ['view', tr('common.view')], ['manage', tr('common.manage')]], s.kinds[x.k], v => { s.kinds[x.k] = v; })));
  const days = el('input', { type: 'number', min: 1, max: 3650, value: s.keepCopiesDays, style: 'width:90px', 'aria-label': tr('settings.days') });
  const exportDir = el('input', { type: 'text', value: s.exportFolder, placeholder: st.exportFolder, dir: 'ltr', style: 'width:360px', 'aria-label': tr('settings.exportFolder') });
  const extra = el('textarea', { rows: 3, dir: 'ltr', style: 'width:360px', placeholder: tr('settings.extraHint'), 'aria-label': tr('settings.extraLabel') });
  extra.value = s.extraFolders.join('\n');
  const readable = el('input', { type: 'checkbox', checked: s.readablePages, id: 'srp' });
  const language = el('select', { 'aria-label': tr('settings.language'), onchange: () => saveLanguage(language.value) },
    el('option', { value: '', text: tr('settings.sameAsComputer') }), LANGUAGES.map(l => el('option', { value: l.code, text: languageLine(l), lang: l.code })));
  language.value = st.settings.language || '';
  const save = el('button', { class: 'primary', text: tr('settings.save') });
  const whereSeg = seg([['all', tr('settings.forAll')], ['account', tr('settings.forMe')]], where, v => { where = v; });
  if (!st.sharedWritable && where !== 'all') whereSeg.querySelector('[data-v=all]').disabled = true;
  clear(main, el('div', { class: 'page' },
    el('h1', { text: tr('nav.settings') }),
    el('p', { class: 'lead', text: tr('settings.lead') }),
    el('h2', { text: tr('settings.language') }),
    el('div', { class: 'set' }, el('div', { class: 'line' }, el('div', { class: 't' }, tr('settings.language'),
      el('div', { class: 'sm', text: tr('settings.languageHint') })), language)),
    el('h2', { text: tr('settings.access') }),
    el('div', { class: 'row2', style: 'margin-bottom:10px' },
      el('button', { text: tr('settings.manageAll'), onclick: () => { for (const k of Object.keys(s.kinds)) if (k !== 'other' && s.kinds[k] !== 'off') s.kinds[k] = 'manage'; redraw(); } }),
      el('button', { text: tr('settings.viewAll'), onclick: () => { for (const k of Object.keys(s.kinds)) if (s.kinds[k] !== 'off') s.kinds[k] = 'view'; redraw(); } })),
    el('div', { class: 'set' }, lines),
    el('h2', { text: tr('settings.copiesAndExport') }),
    el('div', { class: 'set' },
      el('div', { class: 'line' }, el('div', { class: 't' }, tr('settings.keepCopies'), el('div', { class: 'sm', text: tr('settings.keepCopiesHint') })), days, ' ' + tr('settings.daysUnit')),
      el('div', { class: 'line' }, el('div', { class: 't' }, tr('settings.exportFolder'), el('div', { class: 'sm', text: tr('settings.exportFolderHint') })), exportDir),
      el('div', { class: 'line' }, el('label', { class: 't', for: 'srp' }, tr('settings.readable'), el('div', { class: 'sm', text: tr('settings.readableHint') })), readable)),
    el('h2', { text: tr('settings.morePlaces') }),
    el('div', { class: 'set' },
      el('div', { class: 'line' }, el('div', { class: 't' }, tr('settings.extra'), el('div', { class: 'sm', text: tr('settings.extraMore') })), extra)),
    el('h2', { text: tr('settings.look') }),
    el('div', { class: 'set' },
      el('div', { class: 'line' }, el('div', { class: 't', text: tr('settings.colours') }), seg([['system', tr('settings.likeWindows')], ['light', tr('settings.light')], ['dark', tr('settings.dark')]], s.theme, v => { s.theme = v; })),
      el('div', { class: 'line' }, el('div', { class: 't' }, tr('settings.openIn'), el('div', { class: 'sm', text: tr('settings.openInHint') })),
        seg([['app', tr('settings.ownWindow')], ['tab', tr('settings.browserTab')]], s.window, v => { s.window = v; }))),
    el('h2', { text: tr('settings.whereSaved') }),
    el('div', { class: 'set' },
      el('div', { class: 'line' }, el('div', { class: 't' }, tr('settings.are'), el('div', { class: 'sm', text: tr('settings.files', { shared: st.sharedFile, own: st.userFile }) +
        (st.sharedWritable ? '' : ' ' + tr('settings.notWritable')) })), whereSeg)),
    el('div', { class: 'row2', style: 'margin:8px 0 30px' }, save)));
  function redraw() { showSettings(s, where); }
  // The language changes at once; the other choices on this page wait for Save.
  async function saveLanguage(code) {
    s.language = code;
    try {
      S.state = await post('/api/settings', { settings: Object.assign({}, st.settings, { language: code }), where: st.where });
      await loadTexts(); renderNav(); redraw();
      toast(tr('settings.saved'));
    } catch (e) { language.value = st.settings.language || ''; s.language = language.value; fail(e); }
  }
  save.addEventListener('click', async () => {
    s.keepCopiesDays = parseInt(days.value, 10) || 30;
    s.exportFolder = exportDir.value.trim();
    s.extraFolders = extra.value.split(/\r?\n/).map(x => x.trim()).filter(Boolean);
    s.readablePages = readable.checked;
    save.disabled = true;
    try {
      S.state = await post('/api/settings', { settings: s, where });
      applyTheme(); renderNav();
      toast(tr('settings.saved'));
      showSettings();
    } catch (e) { save.disabled = false; fail(e); }
  });
}
