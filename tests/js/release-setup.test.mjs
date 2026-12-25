// Release Studio setup wizard + repo-aware AI prompt helpers & offline fallback parity. Run: node --test tests/js/*.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFileSync } from 'node:fs';

function loadFallback() {
  const src = readFileSync('web/fallback.js', 'utf8');
  const ctx = { window: {}, console, Math, Date, JSON, Set, Map, RegExp, Object, Array, String, Number, Boolean, Error, Promise };
  ctx.globalThis = ctx;
  vm.runInNewContext(src, ctx, { filename: 'web/fallback.js' });
  return ctx.window.LocalFallbackEngine;
}

test('shouldAutoExpandReleaseSetup expands only when no config, workflow, or script exists', async () => {
  const { shouldAutoExpandReleaseSetup } = await import('../../web/modules/release.js');
  assert.equal(shouldAutoExpandReleaseSetup(null), false);
  assert.equal(shouldAutoExpandReleaseSetup({ hasConfig: false, hasReleaseWorkflow: false, hasReleaseScript: false }), true);
  assert.equal(shouldAutoExpandReleaseSetup({ hasConfig: true, hasReleaseWorkflow: false, hasReleaseScript: false }), false);
  assert.equal(shouldAutoExpandReleaseSetup({ hasConfig: false, hasReleaseWorkflow: true, hasReleaseScript: false }), false);
  assert.equal(shouldAutoExpandReleaseSetup({ hasConfig: false, hasReleaseWorkflow: false, hasReleaseScript: true }), false);
});

test('releaseSetupApplyModel and releaseSetupFileBadge reflect plan readiness and file actions', async () => {
  const { releaseSetupApplyModel, releaseSetupFileBadge } = await import('../../web/modules/release.js');

  const readyPlan = {
    ready: true,
    fingerprint: 'abc123',
    blockers: [],
    files: [{ path: '.gitarc.json', action: 'create' }, { path: 'CHANGELOG.md', action: 'keep' }],
  };
  assert.deepEqual(releaseSetupApplyModel(readyPlan), { enabled: true, writableCount: 1, allPresent: false });

  const allKeep = {
    ready: false,
    fingerprint: '',
    blockers: [],
    files: [{ path: '.gitarc.json', action: 'keep' }, { path: 'CHANGELOG.md', action: 'keep' }],
  };
  assert.deepEqual(releaseSetupApplyModel(allKeep), { enabled: false, writableCount: 0, allPresent: true });

  assert.equal(releaseSetupFileBadge('create').tone, 'ok');
  assert.equal(releaseSetupFileBadge('update').tone, 'warn');
  assert.equal(releaseSetupFileBadge('keep').tone, '');
});

test('LocalFallbackEngine releaseSetupPlan and applyReleaseSetup match backend contract', () => {
  const fb = loadFallback();
  fb.reset();
  const plan = fb.releaseSetupPlan('node', 'custom_script');
  assert.equal(plan.mode, 'offline');
  assert.equal(plan.stack, 'node');
  assert.equal(plan.style, 'custom_script');
  assert.equal(plan.ready, true);
  assert.ok(plan.fingerprint);
  assert.match(plan.aiPrompt, /GITARC_RELEASE_VERSION/);
  assert.ok(plan.files.some((f) => f.path === 'scripts/create-release.sh' && f.action === 'create'));

  assert.throws(() => fb.applyReleaseSetup('node', 'custom_script', 'bad-fp'), /planı değişti/);
  const res = fb.applyReleaseSetup('node', 'custom_script', plan.fingerprint);
  assert.equal(res.ok, true);
  assert.equal(res.writtenFiles.length, 3);

  const after = fb.releaseSetupPlan('node', 'custom_script');
  assert.equal(after.hasConfig, true);
  assert.equal(after.files.find((f) => f.path === '.gitarc.json').action, 'keep');
});
