import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

import {
  formatDurationMs, formatMB, filterActivityEvents,
  buildActivityViewModel, formatActivityCopyText,
} from '../../web/modules/activity.js';

const sampleEvents = [
  { id: 3, timestamp: '10:00:03', kind: 'gh', command: 'gh pr list', repo: 'demo', durationMs: 820, exitCode: 0 },
  { id: 2, timestamp: '10:00:02', kind: 'git', command: 'git status', repo: 'demo', durationMs: 14, exitCode: 0 },
  { id: 1, timestamp: '10:00:01', kind: 'script', command: 'sh local-test.sh', repo: 'demo', durationMs: 1200, exitCode: 1, error: 'boom' },
];

test('formatDurationMs and formatMB', () => {
  assert.equal(formatDurationMs(0), '0ms');
  assert.equal(formatDurationMs(42), '42ms');
  assert.equal(formatDurationMs(1250), '1.3s');
  assert.equal(formatDurationMs(65000), '1m 5s');
  assert.equal(formatMB(12.34), '12.3 MB');
  assert.equal(formatMB(undefined), '0.0 MB');
});

test('filterActivityEvents filters by kind, slow threshold, and error', () => {
  assert.equal(filterActivityEvents(sampleEvents, 'all').length, 3);
  assert.equal(filterActivityEvents(sampleEvents, 'gh').length, 1);
  assert.equal(filterActivityEvents(sampleEvents, 'git').length, 1);
  assert.equal(filterActivityEvents(sampleEvents, 'slow').length, 2);
  assert.equal(filterActivityEvents(sampleEvents, 'error').length, 1);
});

test('buildActivityViewModel and formatActivityCopyText', () => {
  const snap = {
    mode: 'live',
    memory: { allocMb: 18.4, peakAllocMb: 24.1, sysMb: 42.0, numGc: 7 },
    cpu: { supported: true, selfMs: 120, childrenMs: 850, selfPct: 1.5, childrenPct: 4.2 },
    goroutines: 11,
    active: [{ id: 9, kind: 'gh', command: 'gh run view', repo: 'demo', elapsedMs: 310 }],
    queueRuns: [{ repo: 'demo', status: 'running', merged: 1, total: 3, current: 'feat/a' }],
    summary: { totalCalls: 3, gitCalls: 1, ghCalls: 1, scriptCalls: 1, errorCalls: 1, slowCalls: 2, avgMs: 678, maxMs: 1200, evalCacheSize: 5, ghCacheRepos: 1 },
    recent: sampleEvents,
  };
  const vmData = buildActivityViewModel(snap, 'gh');
  assert.equal(vmData.metrics.allocText, '18.4 MB');
  assert.equal(vmData.metrics.cpuText, '1.5% / 4.2%');
  assert.equal(vmData.counts.slow, 2);
  assert.equal(vmData.events.length, 1);
  assert.equal(vmData.active.length, 1);
  const text = formatActivityCopyText(snap, 'error');
  assert.match(text, /RAM 18\.4 MB/);
  assert.match(text, /gh run view/);
  assert.match(text, /sh local-test\.sh/);
  assert.match(text, /boom/);
});

test('fallback.js exposes getActivity and clearActivity', () => {
  const code = readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8');
  const win = {};
  vm.runInNewContext(code, { window: win, console, Date, Math, Set, Map, Array, Object, String, Number, Boolean, RegExp, JSON, Error });
  assert.equal(typeof win.LocalFallbackEngine.getActivity, 'function');
  assert.equal(typeof win.LocalFallbackEngine.clearActivity, 'function');
  const s = win.LocalFallbackEngine.getActivity();
  assert.equal(s.mode, 'browser');
  assert.ok(s.recent.length > 0);
  const c = win.LocalFallbackEngine.clearActivity();
  assert.equal(c.recent.length, 0);
  assert.equal(c.summary.totalCalls, 0);
});
