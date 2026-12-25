// Çoklu-Proje Dashboard saf modelleri ve LocalFallbackEngine eşliği testleri.
// Run: node --test tests/js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import {
  dashboardFilterCards,
  dashboardSummaryCards,
  dashboardCardModel,
  dashboardOperationModel,
} from '../../web/modules/dashboard.js';

function loadFallbackEngine() {
  const ctx = { window: {}, console };
  vm.createContext(ctx);
  vm.runInContext(readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8'), ctx);
  return ctx.window.LocalFallbackEngine;
}

test('dashboardFilterCards: all, attention, active ve prs filtreleri doğru çalışır', () => {
  const repos = [
    { id: 'a', health: 'healthy', openPrCount: 0 },
    { id: 'b', health: 'warn', openPrCount: 2 },
    { id: 'c', health: 'danger', openPrCount: 1 },
    { id: 'd', health: 'running', openPrCount: 1, queueRun: { merged: 1, total: 3 } },
  ];
  assert.deepEqual(dashboardFilterCards(repos, 'all').map((r) => r.id), ['a', 'b', 'c', 'd']);
  assert.deepEqual(dashboardFilterCards(repos, 'attention').map((r) => r.id), ['b', 'c']);
  assert.deepEqual(dashboardFilterCards(repos, 'active').map((r) => r.id), ['d']);
  assert.deepEqual(dashboardFilterCards(repos, 'prs').map((r) => r.id), ['b', 'c', 'd']);
});

test('dashboardSummaryCards ve dashboardCardModel: githubLoaded=false dürüst görünür', () => {
  const kpis = dashboardSummaryCards({
    totalRepos: 3, healthyRepos: 1, attentionRepos: 2,
    totalOpenPrs: 5, readyPrs: 2, pendingCiPrs: 1, failedCiPrs: 1, conflictingPrs: 1,
    activeQueues: 1, dirtyRepos: 1, totalDirtyFiles: 4, unpushedRepos: 1, commits7d: 19, pendingProposals: 1,
  });
  assert.equal(kpis.length, 6);
  assert.equal(kpis[0].value, '3');
  assert.equal(kpis[3].value, '2');
  assert.equal(kpis[3].tone, 'danger');

  const unloaded = dashboardCardModel({ id: 'r1', name: 'Repo 1', health: 'healthy', githubLoaded: false, openPrCount: 0 });
  assert.match(unloaded.prSummary, /henüz okunmadı/);

  const loaded = dashboardCardModel({
    id: 'r2', name: 'Repo 2', health: 'danger', githubLoaded: true, openPrCount: 5,
    openPrs: [1, 2, 3, 4, 5].map((n) => ({ number: n, title: `PR ${n}`, ciState: 'SUCCESS' })),
  });
  assert.equal(loaded.visiblePRs.length, 4);
  assert.equal(loaded.extraPRCount, 1);

  const op = dashboardOperationModel({ kind: 'conflict', severity: 'danger', repoId: 'r2', repoName: 'Repo 2', title: '1 PR çakışma', action: 'open_queue' });
  assert.equal(op.tone, 'danger');
  assert.match(op.actionLabel, /Kuyruğu/);
});

test('LocalFallbackEngine.dashboardOverview aynı şemada veri üretir', () => {
  const eng = loadFallbackEngine();
  const ov = eng.dashboardOverview();
  assert.equal(ov.summary.totalRepos, 1);
  assert.equal(ov.repos.length, 1);
  assert.equal(ov.repos[0].mode, 'fallback');
  assert.equal(ov.repos[0].githubLoaded, true);
  assert.ok(ov.summary.totalOpenPrs > 0);
  assert.ok(Array.isArray(ov.operations));
});
