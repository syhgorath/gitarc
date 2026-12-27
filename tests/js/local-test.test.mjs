// Local Test Studio pure helpers & offline LocalFallbackEngine parity. Run: node --test tests/js/*.test.mjs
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

test('local-test pure helpers reflect setup expansion, run button lock, and progress tone', async () => {
  const { shouldAutoExpandLocalTestSetup, localTestRunEnabled, localTestStatusTone } = await import('../../web/modules/local-test.js');
  assert.equal(shouldAutoExpandLocalTestSetup(null), false);
  assert.equal(shouldAutoExpandLocalTestSetup({ hasConfig: false, hasScript: false }), true);
  assert.equal(shouldAutoExpandLocalTestSetup({ hasConfig: true, hasScript: false }), false);
  assert.equal(shouldAutoExpandLocalTestSetup({ hasConfig: false, hasScript: true }), false);

  assert.equal(localTestRunEnabled({ canRun: true, fingerprint: 'abc' }, null), true);
  assert.equal(localTestRunEnabled({ canRun: true, fingerprint: 'abc' }, { running: true }), false);
  assert.equal(localTestRunEnabled({ canRun: false, fingerprint: '' }, null), false);

  assert.equal(localTestStatusTone({ running: true }), 'running');
  assert.equal(localTestStatusTone({ stopped: true, done: true }), 'warn');
  assert.equal(localTestStatusTone({ done: true, exitCode: 1 }), 'danger');
  assert.equal(localTestStatusTone({ done: true, exitCode: 0 }), 'ok');
});

test('LocalFallbackEngine localTest plan, setup, start, progress, and stop match backend contract', () => {
  const fb = loadFallback();
  fb.reset();
  const plan = fb.localTestPlan('go', 'full', '');
  assert.equal(plan.mode, 'offline');
  assert.equal(plan.selectedPreset, 'full');
  assert.equal(plan.canRun, true);
  assert.equal(plan.setupReady, true);
  assert.match(plan.aiPrompt, /GITARC_TEST_PRESET/);

  assert.throws(() => fb.applyLocalTestSetup('go', 'bad-fp'), /planı değişti/);
  const setupRes = fb.applyLocalTestSetup('go', plan.setupFingerprint);
  assert.equal(setupRes.ok, true);
  assert.equal(setupRes.writtenFiles.length, 2);

  const afterSetup = fb.localTestPlan('go', 'quick', '');
  assert.equal(afterSetup.hasConfig, true);
  assert.equal(afterSetup.setupReady, false);

  const prog = fb.startLocalTest('quick', '', afterSetup.fingerprint);
  assert.equal(prog.done, true);
  assert.equal(prog.exitCode, 0);
  assert.equal(fb.localTestProgress().preset, 'quick');

  const stopped = fb.stopLocalTest();
  assert.equal(stopped.stopped, true);
  assert.equal(stopped.running, false);
});
