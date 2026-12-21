import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { normalizeLang, getLang, setLang, toggleLang, initLang, t, localizeServerText, LANG_STORAGE_KEY } from '../../web/modules/i18n.js';
import { buildKpiModel } from '../../web/modules/kpi.js';
import { modeLabel } from '../../web/modules/topbar.js';
import { logBadgeModel } from '../../web/modules/dock.js';
import { getTourSteps } from '../../web/modules/tour.js';

test('i18n defaults to en, toggles to tr, persists, and translates KPI/topbar/dock labels', () => {
  const store = new Map();
  const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) };
  let clickFn = null;
  const btn = { textContent: 'EN', title: '', addEventListener: (ev, fn) => { if (ev === 'click') clickFn = fn; } };
  const doc = { documentElement: { lang: 'en' }, querySelectorAll: () => [], getElementById: (id) => (id === 'btn-lang' ? btn : null) };

  assert.equal(normalizeLang('TR-tr'), 'tr');
  assert.equal(normalizeLang('de'), 'en');

  let changedTo = null;
  initLang(btn, (lang) => { changedTo = lang; }, { doc, storage, navLang: 'en-US' });
  assert.equal(getLang(), 'en');
  assert.equal(t('topbar.publish'), '🚀 Publish');
  assert.equal(modeLabel({ mode: 'live' }, false), 'Live Git · Active');
  assert.equal(buildKpiModel({ branches: [] }).defs[0].label, 'All');
  assert.equal(logBadgeModel([{ level: 'error' }]).title, '1 error(s)');

  // Toggle via button click → tr
  clickFn();
  assert.equal(getLang(), 'tr');
  assert.equal(changedTo, 'tr');
  assert.equal(store.get(LANG_STORAGE_KEY), 'tr');
  assert.equal(doc.documentElement.lang, 'tr');
  assert.equal(btn.textContent, 'TR');
  assert.equal(t('topbar.publish'), '🚀 Yayınla');
  assert.equal(modeLabel({ mode: 'live' }, false), 'Canlı Git · Aktif');
  assert.equal(buildKpiModel({ branches: [] }).defs[0].label, 'Tümü');
  assert.equal(logBadgeModel([{ level: 'error' }]).title, '1 hata içeriyor');

  // Restore default en so other tests see default
  assert.equal(toggleLang({ persist: false, doc, storage }), 'en');
  setLang('en', { persist: false, doc, storage });
});

test('README.md (EN) and README.tr.md (TR) cross-link each other and index.html has btn-lang + dock data-i18n', () => {
  const en = fs.readFileSync(new URL('../../README.md', import.meta.url), 'utf8');
  const tr = fs.readFileSync(new URL('../../README.tr.md', import.meta.url), 'utf8');
  const html = fs.readFileSync(new URL('../../web/index.html', import.meta.url), 'utf8');
  assert.match(en, /README\.tr\.md/);
  assert.match(tr, /README\.md/);
  assert.match(html, /id="btn-lang"/);
  assert.match(html, /data-i18n="dock\.radar"/);
  assert.match(html, /data-i18n="dock\.logs"/);
  assert.match(html, /data-i18n="dock\.actions"/);
  assert.match(html, /data-i18n="modal\.newBranch\.title"/);
  assert.match(html, /data-i18n="modal\.queue\.title"/);
});

test('localizeServerText translates common Turkish server radar/log strings in EN mode and preserves TR in TR mode', () => {
  assert.equal(localizeServerText('Unutulmuş olabilecek 1 stash kaydı', 'en'), 'Potentially forgotten stash (1 entry/entries)');
  assert.equal(localizeServerText('Push & PR Aç başarısız', 'en'), 'Push & PR Aç failed');
  assert.equal(localizeServerText('Push & PR Aç', 'en'), 'Push & Open PR');
  assert.equal(localizeServerText('Unutulmuş olabilecek 1 stash kaydı', 'tr'), 'Unutulmuş olabilecek 1 stash kaydı');
});

test('interactive How-To tour has matching EN/TR steps and docs/HOW_TO guides cross-link', () => {
  const enSteps = getTourSteps('en');
  const trSteps = getTourSteps('tr');
  assert.equal(enSteps.length, 7);
  assert.equal(trSteps.length, 7);
  assert.equal(enSteps[0].badge, 'Step 1 / 7');
  assert.equal(trSteps[0].badge, 'Adım 1 / 7');
  assert.match(enSteps[2].title, /New Branch/);
  assert.match(trSteps[2].title, /Yeni Dal/);
  for (const s of [...enSteps, ...trSteps]) {
    assert.doesNotMatch(s.body, /style=/i, 'tour HTML must obey strict CSP (no inline styles)');
  }
  const howEn = fs.readFileSync(new URL('../../docs/HOW_TO.md', import.meta.url), 'utf8');
  const howTr = fs.readFileSync(new URL('../../docs/HOW_TO.tr.md', import.meta.url), 'utf8');
  assert.match(howEn, /HOW_TO\.tr\.md/);
  assert.match(howTr, /HOW_TO\.md/);
});

test('initLang: kayıtlı tercih yoksa tarayıcı dilini izler (tr → Türkçe, diğerleri → İngilizce); kayıtlı tercih her zaman kazanır', () => {
  const mk = (stored) => ({ getItem: () => stored, setItem() {} });
  const doc = { documentElement: { lang: '' }, querySelectorAll: () => [], getElementById: () => null };
  assert.equal(initLang(null, null, { doc, storage: mk(null), navLang: 'tr-TR' }), 'tr');
  assert.equal(initLang(null, null, { doc, storage: mk(null), navLang: 'de-DE' }), 'en');
  assert.equal(initLang(null, null, { doc, storage: mk(null), navLang: undefined }), 'en');
  assert.equal(initLang(null, null, { doc, storage: mk('en'), navLang: 'tr-TR' }), 'en');
  assert.equal(initLang(null, null, { doc, storage: mk('tr'), navLang: 'en-US' }), 'tr');
  setLang('en', { persist: false, doc, storage: mk(null) });
});
