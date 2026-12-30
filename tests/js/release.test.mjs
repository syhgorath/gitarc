import { test } from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFileSync } from 'node:fs';
import { canApplyRelease, releaseActionLabel, releaseStatusSummary, collectScriptParamValues, channelPickerModel, releaseBlockerView } from '../../web/modules/release.js';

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


test('apply button is locked while a release runs, and only a ready plan can apply otherwise', async () => {
  const { releaseApplyEnabled } = await import('../../web/modules/release.js');
  const ready = { ready: true, fingerprint: 'fp' };
  assert.equal(releaseApplyEnabled(ready, null), true);
  assert.equal(releaseApplyEnabled(ready, { version: 'v1.0.0' }), false, 'a running release locks the button (modal reopened)');
  assert.equal(releaseApplyEnabled({ ready: false, fingerprint: 'fp' }, null), false);
  assert.equal(releaseApplyEnabled(null, null), false);
});

test('"Stop & delete" is offered only for a running release or a DRAFT release, never a published one', async () => {
  const { rollbackTarget } = await import('../../web/modules/release.js');
  assert.equal(rollbackTarget({ tag: 'v0.10.19', state: 'DRAFT' }, null), 'v0.10.19');
  assert.equal(rollbackTarget({ tag: 'v0.10.18', state: 'PUBLISHED' }, null), '', 'published releases are never rolled back');
  assert.equal(rollbackTarget({ tag: 'v0.10.18', state: '' }, null), '');
  assert.equal(rollbackTarget(null, { version: 'v1.2.3' }), 'v1.2.3', 'a running release can be stopped');
  assert.equal(rollbackTarget(null, null), '');
});

test('"Re-cut" is offered only for a DRAFT whose CI FAILED, never for a published, running or healthy draft', async () => {
  const { recutTarget } = await import('../../web/modules/release.js');
  assert.equal(recutTarget({ tag: 'v0.10.19-beta.1', state: 'DRAFT', ciState: 'FAILURE' }, null), 'v0.10.19-beta.1');
  assert.equal(recutTarget({ tag: 'v0.10.19-beta.1', state: 'DRAFT', ciState: 'RUNNING' }, null), '', 'a running CI is not failed yet');
  assert.equal(recutTarget({ tag: 'v0.10.19-beta.1', state: 'DRAFT', ciState: 'SUCCESS' }, null), '');
  assert.equal(recutTarget({ tag: 'v0.10.18', state: 'PUBLISHED', ciState: 'FAILURE' }, null), '', 'published releases are never re-cut');
  assert.equal(recutTarget({ tag: 'v0.10.19-beta.1', state: 'DRAFT', ciState: 'FAILURE' }, { version: 'v0.10.19-beta.1' }), '', 'not while a release is running');
  assert.equal(recutTarget(null, null), '');
});

test('channelForTag maps a pre-release tag to its channel, a plain tag to the stable channel', async () => {
  const { channelForTag } = await import('../../web/modules/release.js');
  const plan = { stableChannel: 'main', channels: [{ name: 'main', stable: true }, { name: 'beta', suffix: 'beta' }, { name: 'next', suffix: 'next' }] };
  assert.equal(channelForTag('v0.10.19-beta.1', plan), 'beta');
  assert.equal(channelForTag('v1.0.0-next.12', plan), 'next');
  assert.equal(channelForTag('v0.10.19', plan), 'main');
  assert.equal(channelForTag('v0.10.19-rc.1', plan), '', 'unknown suffix: do not guess a channel');
  assert.equal(channelForTag('v0.10.19-beta.1', { channels: [{ name: 'main', stable: true }] }), '', 'single channel: legacy flow');
});

test('releaseCutLine says which commit will be cut and warns when it is already tagged', async () => {
  const { releaseCutLine } = await import('../../web/modules/release.js');
  assert.equal(releaseCutLine(null), '');
  assert.equal(releaseCutLine({}), '');
  const line = releaseCutLine({ tipSha: '322f69a1234567', tipSubject: 'Merge pull request #258' });
  assert.match(line, /322f69a/);
  assert.match(line, /Merge pull request #258/);
  assert.doesNotMatch(line, /1234567/, 'short SHA only');
  assert.match(releaseCutLine({ headSha: 'abc1234', tipTags: ['v0.10.18'] }), /abc1234.*v0\.10\.18/);
});

test('releaseBlockerView: az önce kesilen sürümün engeli bilgi olur, gerçek engel hata kalır', () => {
  const note = "'v0.10.19-beta.2' etiketi zaten mevcut";
  const real = 'Team Server modunda release oluşturma kapalıdır';
  const cutOnly = { ready: false, alreadyCut: true, cutNotes: [note], blockers: [note], version: 'v0.10.19-beta.2' };
  assert.deepEqual(releaseBlockerView(cutOnly), { blockers: [], notes: [note], tipTagged: '', tipTaggedCiRunning: false });
  assert.match(releaseActionLabel(cutOnly), /Already cut/);
  const mixed = { ...cutOnly, blockers: [note, real] };
  assert.deepEqual(releaseBlockerView(mixed), { blockers: [real], notes: [note], tipTagged: '', tipTaggedCiRunning: false });
  assert.match(releaseActionLabel(mixed), /Resolve Blockers/);
  // alreadyCut yoksa (etiket başka commit'te) hiçbir şey yumuşatılmaz.
  const conflict = { ready: false, blockers: [note], cutNotes: [note] };
  assert.deepEqual(releaseBlockerView(conflict), { blockers: [note], notes: [], tipTagged: '', tipTaggedCiRunning: false });
  assert.deepEqual(releaseBlockerView(null), { blockers: [], notes: [], tipTagged: '', tipTaggedCiRunning: false });
});

test('releaseBlockerView: güncel commit zaten etiketliyse sakin bilgi döner; gerçek hata kırmızı kalır', () => {
  const tipNote = 'Kesilecek commit (c9b90f5) zaten v0.10.20 etiketli; yeni sürüm öncekiyle birebir aynı olur.';
  const ciRun = 'main CI testleri hâlâ koşuyor; release oluşturmadan önce testlerin bitmesini bekleyin';
  const ciFail = 'main CI testleri başarısız (FAILURE); release öncesi hatayı giderin';

  const calm = { ready: false, tipAlreadyTagged: true, tipTaggedNote: tipNote, blockers: [tipNote], version: 'v0.10.21', tipTags: ['v0.10.20'] };
  assert.deepEqual(releaseBlockerView(calm), { blockers: [], notes: [], tipTagged: tipNote, tipTaggedCiRunning: false });
  assert.match(releaseActionLabel(calm), /Waiting for new commits/);

  const calmWithRunningCI = { ...calm, mainCIState: 'RUNNING', blockers: [tipNote, ciRun] };
  assert.deepEqual(releaseBlockerView(calmWithRunningCI), { blockers: [], notes: [], tipTagged: tipNote, tipTaggedCiRunning: true });
  assert.match(releaseActionLabel(calmWithRunningCI), /Waiting for new commits/);

  const withFailedCI = { ...calm, mainCIState: 'FAILURE', blockers: [tipNote, ciFail] };
  assert.deepEqual(releaseBlockerView(withFailedCI), { blockers: [ciFail], notes: [], tipTagged: tipNote, tipTaggedCiRunning: false });
  assert.match(releaseActionLabel(withFailedCI), /Resolve Blockers/);

  // tipAlreadyTagged yoksa hiçbir şey yumuşatılmaz.
  const unflagged = { ready: false, blockers: [tipNote], tipTaggedNote: tipNote };
  assert.deepEqual(releaseBlockerView(unflagged), { blockers: [tipNote], notes: [], tipTagged: '', tipTaggedCiRunning: false });
});
