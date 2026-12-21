import { test } from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFileSync } from 'node:fs';
import { canApplyRelease, releaseActionLabel, releaseStatusSummary, collectScriptParamValues, channelPickerModel } from '../../web/modules/release.js';

function loadFallback() {
  const ctx = { window: {}, console, Date, Math, Set, Map, Array, Object, Number, String, Boolean, JSON, RegExp, Error };
  ctx.window = ctx;
  vm.runInNewContext(readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8'), ctx);
  return ctx.LocalFallbackEngine;
}

test('release helpers: canApplyRelease, releaseActionLabel, and releaseStatusSummary', () => {
  assert.equal(canApplyRelease(null), false);
  assert.equal(canApplyRelease({ ready: false, fingerprint: 'abc' }), false);
  assert.equal(canApplyRelease({ ready: true, fingerprint: 'abc' }), true);
  assert.match(releaseActionLabel({ ready: true, action: 'tag_release', version: 'v0.11.0' }), /Create Tag & Release \(v0\.11\.0\)/);
  assert.match(releaseActionLabel({ ready: true, action: 'release_pr', version: 'v0.11.0' }), /Open Release PR \(v0\.11\.0\)/);
  assert.match(releaseActionLabel({ ready: false, action: 'tag_release', version: 'v0.11.0' }), /Resolve Blockers/);
  assert.match(releaseStatusSummary({ latestTag: 'v0.10.0', headSha: 'abc1234', currentBranch: 'main' }), /Latest tag: v0\.10\.0.*abc1234/);
});

test('fallback engine releasePlan & applyRelease parity', () => {
  const eng = loadFallback();
  const plan = eng.releasePlan('', 'tag_release');
  assert.equal(plan.ready, true);
  assert.match(plan.version, /^v\d+\.\d+\.\d+$/);
  assert.ok(plan.fingerprint);

  const bad = eng.releasePlan('not-a-ver', 'tag_release');
  assert.equal(bad.ready, false);
  assert.ok(bad.blockers.length > 0);

  assert.throws(() => eng.applyRelease(plan.version, 'tag_release', '', 'wrong'), /onaylanmadı/);
  const res = eng.applyRelease(plan.version, 'tag_release', 'demo notes', plan.fingerprint);
  assert.equal(res.ok, true);
  assert.equal(res.tag, plan.version);
  assert.ok(res.parsedSteps.length >= 2);

  const fakeRoot = {
    querySelector: (sel) => {
      if (sel.includes('SIGN_KEY_PATH')) return { value: '~/.config/gitarc/k.pem' };
      if (sel.includes('GENERATE_KEY')) return { checked: true };
      return null;
    },
  };
  const vals = collectScriptParamValues(fakeRoot, [
    { key: 'SIGN_KEY_PATH', type: 'text', default: '' },
    { key: 'GENERATE_KEY', type: 'boolean', default: 'false' },
  ]);
  assert.deepEqual(vals, { SIGN_KEY_PATH: '~/.config/gitarc/k.pem', GENERATE_KEY: 'true' });
});

test('kanal seçici modeli: iki kanaldan azsa gizli, kararlı kanal ilk, aktif kanal işaretli', () => {
  assert.deepEqual(channelPickerModel(null), []);
  assert.deepEqual(channelPickerModel({ channels: [{ name: 'main', stable: true }] }), []);
  const model = channelPickerModel({
    channel: 'beta',
    channels: [{ name: 'main', stable: true, tip: 'aaa1111' }, { name: 'beta', suffix: 'beta', tip: 'bbb2222' }],
  });
  assert.equal(model.length, 2);
  assert.deepEqual(model.map((c) => [c.name, c.stable, c.active]), [['main', true, false], ['beta', false, true]]);
});

test('kanal modunda durum özeti kanalın ucunu ve son kararlı etiketi gösterir', () => {
  const txt = releaseStatusSummary({ latestTag: 'v0.10.17', channel: 'beta', tipSha: 'bbb2222ccccddddeeee', headSha: 'x' });
  assert.match(txt, /Latest stable tag: v0\.10\.17/);
  assert.match(txt, /beta tip: bbb2222/);
});

test('çevrimdışı yedek motor kanal bilmez (Go sim motoruyla aynı): kanal istenirse hata', () => {
  const eng = loadFallback();
  assert.throws(() => eng.releasePlan('', 'tag_release', 'beta'), /bilinmeyen release kanalı/);
  assert.equal(eng.releasePlan('', 'tag_release', '').ready, true);
});
