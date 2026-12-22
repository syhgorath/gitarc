// CI kontrol "Detay"ı: simge kuralı ve çevrimdışı motor (Go'daki CheckDetails ile aynı kural). Run: node --test tests/js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { stepIcon } from '../../web/modules/check-detail.js';

function loadEngine() {
  const ctx = { window: {}, console };
  vm.createContext(ctx);
  vm.runInContext(readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8'), ctx);
  return ctx.window.LocalFallbackEngine;
}

test('step icon: conclusion wins over status; unknown never looks like success', () => {
  assert.equal(stepIcon({ status: 'COMPLETED', conclusion: 'SUCCESS' }), '✅');
  assert.equal(stepIcon({ status: 'COMPLETED', conclusion: 'FAILURE' }), '❌');
  assert.equal(stepIcon({ status: 'IN_PROGRESS' }), '⏳');
  assert.equal(stepIcon({ status: 'QUEUED' }), '🕓');
  assert.equal(stepIcon({ status: 'COMPLETED' }), '•');
  assert.equal(stepIcon(null), '•');
});

test('offline engine only accepts GitHub Actions job links and never invents a log', () => {
  const eng = loadEngine();
  const d = eng.checkDetails('https://github.com/o/r/actions/runs/123/job/456');
  assert.equal(d.runId, '123');
  assert.equal(d.jobId, '456');
  assert.equal(d.steps.length, 0);
  assert.equal(d.log, undefined);
  assert.throws(() => eng.checkDetails('https://github.com'));
  assert.throws(() => eng.checkDetails(''));
});
