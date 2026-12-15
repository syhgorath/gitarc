import { test } from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFileSync } from 'node:fs';
import { canApplyRelease, releaseActionLabel, releaseStatusSummary } from '../../web/modules/release.js';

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
});
