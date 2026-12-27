// Merge kuyruğu planı: tarayıcı yedek motoru, internal/gitengine/queue.go ile AYNI mantığı taşır. Run: node --test tests/js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

function loadEngine() {
  const ctx = { window: {}, console };
  vm.createContext(ctx);
  vm.runInContext(readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8'), ctx);
  return ctx.window.LocalFallbackEngine;
}

const open = (b) => b.state === 'open' && !b.historyOnly;

test('default selection is every open PR, ordered by PR number', () => {
  const eng = loadEngine();
  const expected = eng.snapshot().branches.filter((b) => open(b) && b.pr?.number > 0).map((b) => b.pr.number).sort((a, b) => a - b);
  const plan = eng.queuePlan();
  assert.equal(JSON.stringify(plan.items.map((i) => i.pr)), JSON.stringify(expected));
  assert.equal(plan.mode, 'simulation');
});

test('the queue stops at the first non-clean item; everything after it waits behind the blocker', () => {
  const plan = loadEngine().queuePlan();
  const firstBad = plan.items.findIndex((i) => i.status !== 'clean');
  assert.equal(plan.stopsAt, firstBad === -1 ? 0 : firstBad + 1);
  assert.equal(plan.mergeable, firstBad === -1 ? plan.items.length : firstBad);
  plan.items.forEach((it, idx) => assert.equal(Boolean(it.afterBlocker), firstBad !== -1 && idx > firstBad, `item ${idx}`));
});

test('a branch that already conflicts with main is reported as such; clean items never share files with earlier clean ones', () => {
  const eng = loadEngine();
  const byId = Object.fromEntries(eng.snapshot().branches.map((b) => [b.id, b]));
  const plan = eng.queuePlan();
  const mergedFiles = new Set();
  plan.items.forEach((it) => {
    const b = byId[it.branchId];
    if (b.conflict?.hasConflict) {
      assert.equal(it.status, 'conflict');
      assert.equal(it.conflictsOnMain, true);
      return;
    }
    const shared = (b.changedFiles || []).filter((f) => mergedFiles.has(f));
    if (it.status === 'clean') {
      assert.equal(shared.length, 0, `${it.branch} is clean but shares ${shared}`);
      (b.changedFiles || []).forEach((f) => mergedFiles.add(f));
    } else {
      assert.ok(shared.length > 0, `${it.branch} conflicts without a shared file`);
      assert.ok(it.conflictsWithBranches.length > 0);
    }
  });
});

const qb = (id, pr, ci, files, extra = {}) => ({ id, name: id, state: 'open', changedFiles: files, pr: { number: pr, title: id, ci: ci ? { state: ci } : undefined }, ...extra });

// Go'daki TestQueuePlanFromSnapshotDataUsesQueueOrderAndSharedFiles ile AYNI veri ve AYNI beklenen sonuçlar (eşlik).
test('ORDER matters (same data and expectations as the Go test): a clean, b conflicts with a on y.go, c waits behind the blocker', () => {
  const eng = loadEngine();
  const a = qb('a', 1, 'SUCCESS', ['x.go', 'y.go']);
  const b = qb('b', 2, 'SUCCESS', ['y.go']);
  const c = qb('c', 3, 'RUNNING', ['z.go']);
  const plan = eng.queuePlanFromData([a, b, c], ['a', 'b', 'c'], 'main', true);
  const by = Object.fromEntries(plan.items.map((i) => [i.branch, i]));
  assert.deepEqual([by.a.status, by.b.status, by.c.status], ['clean', 'conflict', 'clean']);
  assert.deepEqual([...by.b.conflictsWith], [1]);
  assert.equal(by.b.conflictFiles[0], 'y.go');
  assert.equal(plan.stopsAt, 2);
  assert.equal(plan.mergeable, 1);
  assert.equal(by.c.afterBlocker, true);
  assert.equal(plan.ciRounds, 3, "'dal güncel olmalı' açıkken her dal için bir CI turu");
  const joined = plan.notes.join('\n');
  assert.ok(joined.includes('CI sürüyor') && joined.includes('ardışık CI turu'));
  // ters sıra: b önce gelirse a çakışır
  const rev = eng.queuePlanFromData([a, b, c], ['b', 'a'], 'main', true);
  assert.equal(JSON.stringify(rev.items.map((i) => [i.branch, i.status])), JSON.stringify([['b', 'clean'], ['a', 'conflict']]));
});

// Go'daki TestQueuePlanFromSnapshotDataHonestAboutUnknownCIAndMainConflicts ile aynı.
test('a branch conflicting with main is flagged; unknown CI and unreadable protection are said honestly', () => {
  const a = qb('a', 1, '', ['x.go'], { conflict: { hasConflict: true, files: ['x.go'] } });
  const plan = loadEngine().queuePlanFromData([a], [], 'main', null);
  assert.equal(plan.items[0].status, 'conflict');
  assert.equal(plan.items[0].conflictsOnMain, true);
  const joined = plan.notes.join('\n');
  assert.ok(joined.includes('bilinmiyor (yeşil varsayılmaz)') && joined.includes('okunamadı'));
});

test('unknown / merged branches are rejected; an empty queue is a note, not an error', () => {
  const eng = loadEngine();
  assert.throws(() => eng.queuePlan(['yok-boyle-bir-dal']), /bulunamadı/);
  const merged = eng.snapshot().branches.find((b) => b.state === 'merged');
  if (merged) assert.throws(() => eng.queuePlan([merged.id]), /açık değil/);
});

test('CI that is not known is never assumed green; strict protection counts CI rounds', () => {
  const eng = loadEngine();
  const plan = eng.queuePlan();
  plan.items.filter((i) => !i.ci).forEach((i) => assert.ok(plan.notes.some((n) => n.includes('bilinmiyor (yeşil varsayılmaz)') && n.includes(i.branch)), i.branch));
  assert.equal(plan.ciRounds, 1, 'unprotected demo: a single CI round');
  eng.applyProtection('ci', ['test'], eng.protectionPlan('ci', ['test']).fingerprint);
  const strict = eng.queuePlan();
  assert.equal(strict.strictUpToDate, true);
  assert.equal(strict.ciRounds, strict.items.length);
});

import { queueCandidates, queueCandidatesAll, queueBatchSummary, queueBatchExplainText, queueFetchLimitOf, queueBatchSizeOf, openPRsTruncationNote, queueStepModel, ciLineModel, queueSummaryText, queueItemActions, buildQueueStudioContext, resumableBranchIds } from '../../web/modules/queue.js';

test('window model: candidates are open PRs by number; step badges, details and the summary sentence', () => {
  const snap = { branches: [
    { id: 'b9', name: 'late', state: 'open', pr: { number: 9 } },
    { id: 'b2', name: 'early', state: 'open', pr: { number: 2 } },
    { id: 'x', name: 'nopr', state: 'open' },
    { id: 'm', name: 'old', state: 'merged', pr: { number: 1 } },
    { id: 'h', name: 'hist', state: 'open', historyOnly: true, pr: { number: 3 } },
  ] };
  assert.deepEqual(queueCandidates(snap).map((b) => b.pr.number), [2, 9]);
  assert.deepEqual(queueCandidates(null), []);

  const conflict = queueStepModel({ status: 'conflict', reason: 'kuyrukta önceki #1 ile aynı dosyaları değiştiriyor', conflictFiles: ['y.go'], afterBlocker: false, behind: 3, ci: '', review: 'APPROVED' });
  assert.equal(conflict.status.text, '⚠ Conflicts');
  assert.ok(conflict.details.includes('Çakışan dosyalar: y.go'));
  assert.ok(conflict.details.includes("main'in 3 commit gerisinde"));
  assert.ok(conflict.details.includes('CI: bilinmiyor (yeşil varsayılmaz)'), 'unknown CI is never shown as green');
  assert.equal(queueStepModel({ status: 'clean', ci: 'SUCCESS' }).status.text, '✓ Clean');
  assert.equal(queueStepModel({ status: 'unknown' }).status.text, '? Unknown');
  assert.ok(queueStepModel({ status: 'clean', afterBlocker: true, ci: 'SUCCESS' }).details.some((d) => d.includes('engel aşılana kadar bekler')));

  assert.equal(queueSummaryText({ items: [] }), 'No open PRs/branches to queue.');
  assert.equal(queueSummaryText({ items: [{}, {}], stopsAt: 0 }), '✓ All 2 branch(es) merge cleanly in order.');
  assert.equal(queueSummaryText({ items: [{}, {}, {}], stopsAt: 2, mergeable: 1 }), '1 branch(es) merge cleanly; queue stops at #2.');
});

// Go'daki simBranchUpdatePlanLocked / UpdateBranchFromBase ile AYNI kurallar (yedek motor eşliği).
test('fallback engine: update plan, wrong/missing confirm refused, right confirm updates, conflict refused', () => {
  const eng = loadEngine();
  const snap = eng.snapshot();
  const clean = snap.branches.find((b) => open(b) && b.behindMain > 0 && !b.conflict?.hasConflict);
  assert.ok(clean, 'demo verisinde geride kalmış temiz dal olmalı');
  const plan = eng.updateBranchPlan(clean.id);
  assert.equal(plan.status, 'ready');
  assert.equal(plan.behind, clean.behindMain);
  assert.ok(plan.fingerprint);
  assert.throws(() => eng.updateBranch(clean.id, ''), /onaylanmadı/);
  assert.throws(() => eng.updateBranch(clean.id, 'yanlis'), /onaylanmadı/);
  assert.equal(eng.updateBranchPlan(clean.id).status, 'ready', 'refused attempts change nothing');
  eng.updateBranch(clean.id, plan.fingerprint);
  assert.equal(eng.updateBranchPlan(clean.id).status, 'up_to_date');
  assert.throws(() => eng.updateBranch(clean.id, plan.fingerprint), /zaten ana dala göre güncel/);

  const conflicting = eng.snapshot().branches.find((b) => open(b) && b.conflict?.hasConflict);
  if (conflicting) {
    assert.equal(eng.updateBranchPlan(conflicting.id).status, 'conflict');
    assert.throws(() => eng.updateBranch(conflicting.id, 'x'), /çakışıyor/);
  }
  assert.throws(() => eng.updateBranchPlan('yok-boyle-dal'), /bulunamadı/);
});

test('publishCandidatesCount excludes remote-only (hasLocal: false) and longLived branches', async () => {
  const { publishCandidatesCount } = await import('../../web/modules/queue.js');
  const snap = {
    branches: [
      { id: 'r1', state: 'open', hasLocal: false, aheadMain: 12 },
      { id: 'll', state: 'open', hasLocal: true, longLived: true, aheadMain: 5 },
      { id: 'loc', state: 'open', hasLocal: true, aheadMain: 2 },
    ],
  };
  assert.equal(publishCandidatesCount(snap), 1);
});

test('queueItemActions returns contextual row actions and hides checkout in teamMode', () => {
  // Clean / behind / unknown CI: no clutter buttons
  assert.deepEqual(queueItemActions({ status: 'clean', ci: 'SUCCESS', behind: 0 }), []);
  assert.deepEqual(queueItemActions({ status: 'clean', ci: 'SUCCESS', behind: 4 }), []);
  assert.deepEqual(queueItemActions({ status: 'clean', ci: '' }), []);
  assert.deepEqual(queueItemActions(null), []);

  // Conflict: Resolve + Checkout (Checkout hidden in teamMode)
  const conflictActs = queueItemActions({ status: 'conflict', ci: 'SUCCESS' });
  assert.deepEqual(conflictActs.map((a) => a.kind), ['resolve', 'checkout']);
  const conflictTeam = queueItemActions({ status: 'conflict', ci: 'SUCCESS' }, { teamMode: true });
  assert.deepEqual(conflictTeam.map((a) => a.kind), ['resolve']);

  // CI Failed: Rerun + AI Prompt + Checkout (Checkout hidden in teamMode)
  const ciFailActs = queueItemActions({ status: 'clean', ci: 'FAILURE' });
  assert.deepEqual(ciFailActs.map((a) => a.kind), ['rerun', 'ai_prompt', 'checkout']);
  const ciFailTeam = queueItemActions({ status: 'clean', ci: 'FAILURE' }, { teamMode: true });
  assert.deepEqual(ciFailTeam.map((a) => a.kind), ['rerun', 'ai_prompt']);

  // Both conflict and CI failure: no duplicate checkout
  const bothActs = queueItemActions({ status: 'conflict', ci: 'FAILURE' });
  assert.deepEqual(bothActs.map((a) => a.kind), ['resolve', 'rerun', 'ai_prompt', 'checkout']);
});

test('buildQueueStudioContext collects earlier clean priors and conflict progress', () => {
  const plan = {
    items: [
      { branchId: 'b1', branch: 'feat/a', status: 'clean' },
      { branchId: 'b2', branch: 'feat/b', status: 'conflict' },
      { branchId: 'b3', branch: 'feat/c', status: 'clean' },
      { branchId: 'b4', branch: 'feat/d', status: 'conflict' },
    ],
  };
  const c1 = buildQueueStudioContext(plan, 'b2');
  assert.deepEqual(c1.priorBranchIds, ['b1']);
  assert.equal(c1.conflictIndex, 0);
  assert.equal(c1.conflictTotal, 2);
  assert.equal(c1.hasNext, true);

  const c2 = buildQueueStudioContext(plan, 'b4');
  assert.deepEqual(c2.priorBranchIds, ['b1', 'b3']);
  assert.equal(c2.conflictIndex, 1);
  assert.equal(c2.conflictTotal, 2);
  assert.equal(c2.hasNext, true);

  const single = buildQueueStudioContext({ items: [{ branchId: 'b1', status: 'conflict' }] }, 'b1');
  assert.deepEqual(single.priorBranchIds, []);
  assert.equal(single.hasNext, false);
});

test('fallback engine: inspectConflict and resolveConflict support priorBranchIds parity', () => {
  const eng = loadEngine();
  const snap = eng.snapshot();
  const conflict = snap.branches.find((b) => open(b) && b.conflict?.hasConflict);
  const clean = snap.branches.find((b) => open(b) && !b.conflict?.hasConflict && b.pr?.number > 0);
  assert.ok(conflict && clean, 'demo should have both clean and conflicting PRs');
  const payload = eng.inspectConflict(conflict.id, [clean.id]);
  assert.ok(payload.baseRef.includes(`#${clean.pr.number}`), `baseRef should include prior PR: ${payload.baseRef}`);
  eng.resolveConflict(conflict.id, 'union', null, [clean.id]);
  const plan = eng.queuePlan([clean.id, conflict.id]);
  assert.equal(plan.stopsAt, 0, 'resolved pair should merge cleanly in queue');
});

test('resumableBranchIds returns remaining open PRs in order for stopped/blocked/timeout/interrupted runs', () => {
  const snap = {
    branches: [
      { id: 'b1', name: 'feat/1', state: 'merged', pr: { number: 1 } },
      { id: 'b2', name: 'feat/2', state: 'open', pr: { number: 2 } },
      { id: 'b3', name: 'feat/3', state: 'open', pr: { number: 3 } },
      { id: 'b4', name: 'feat/4', state: 'closed', pr: { number: 4 } },
    ],
  };
  const items = [
    { branchId: 'b1', branch: 'feat/1', pr: 1 },
    { branchId: 'b2', branch: 'feat/2', pr: 2 },
    { branchId: 'b4', branch: 'feat/4', pr: 4 },
    { branchId: 'b3', branch: 'feat/3', pr: 3 },
  ];
  assert.deepEqual(resumableBranchIds({ status: 'blocked', merged: 1, items }, snap), ['b2', 'b3']);
  assert.deepEqual(resumableBranchIds({ status: 'stopped', merged: 1, items }, snap), ['b2', 'b3']);
  assert.deepEqual(resumableBranchIds({ status: 'interrupted', merged: 0, items }, snap), ['b2', 'b3']);
  assert.deepEqual(resumableBranchIds({ status: 'timeout', merged: 2, items }, snap), ['b3']);
  assert.deepEqual(resumableBranchIds({ status: 'completed', merged: 4, items }, snap), []);
  assert.deepEqual(resumableBranchIds({ status: 'running', merged: 1, items }, snap), []);
  assert.deepEqual(resumableBranchIds(null, snap), []);
});

test('queueCandidates lists open non-long-lived remote branches on non-GitHub live repos when no PRs exist', () => {
  const nonGH = {
    repo: { mode: 'live', syncSteps: [{ id: 'prs', state: 'skipped' }] },
    branches: [
      { id: 'r1', name: 'feat/b', state: 'open', hasRemote: true },
      { id: 'r2', name: 'feat/a', state: 'open', hasRemote: true },
      { id: 'll', name: 'next', state: 'open', hasRemote: true, longLived: true },
      { id: 'local-wip-working-tree', name: 'working', state: 'open', hasRemote: false, aheadMain: 1 },
    ],
  };
  assert.deepEqual(queueCandidates(nonGH).map((b) => b.name), ['feat/a', 'feat/b']);
  // GitHub live repo with 0 PRs stays empty
  const ghEmpty = { repo: { mode: 'live', syncSteps: [{ id: 'prs', state: 'ok' }] }, branches: nonGH.branches };
  assert.deepEqual(queueCandidates(ghEmpty), []);

  // Batch summary: >20 branches show 20/total in tabBadge and total in queueCandidatesAll
  const many = {
    repo: { mode: 'live', syncSteps: [{ id: 'prs', state: 'skipped' }] },
    branches: Array.from({ length: 25 }, (_, i) => ({ id: `r-${i}`, name: `feat/b-${String(i).padStart(2, '0')}`, state: 'open', hasRemote: true })),
  };
  assert.equal(queueCandidatesAll(many).length, 25);
  assert.equal(queueCandidates(many).length, 20);
  assert.deepEqual(queueBatchSummary(many), { batch: 20, windowTotal: 25, total: 25, hasMore: true, tabBadge: '20/25' });

  // When repo has more remote branches than the 32-branch snapshot window: 20/25/200
  const huge = {
    ...many,
    repo: { ...many.repo, totalRemoteBranches: 200 },
  };
  assert.deepEqual(queueBatchSummary(huge), { batch: 20, windowTotal: 25, total: 200, hasMore: true, tabBadge: '20/25/200' });
});

test('CANCELLED CI: sarı uyarı satırı, kırmızı hata değil; yalnız Tekrar Dene; bilinmeyen değer hata vermez', () => {
  const cancelled = queueStepModel({ status: 'clean', ci: 'CANCELLED' });
  assert.equal(cancelled.ciTone, 'warn');
  assert.match(cancelled.ciLine, /iptal edildi \(test hatası değil/);
  assert.ok(cancelled.details.includes(cancelled.ciLine));
  // FAILURE hâlâ kırmızı
  assert.equal(queueStepModel({ status: 'clean', ci: 'FAILURE' }).ciTone, 'danger');
  assert.equal(queueStepModel({ status: 'clean', ci: 'SUCCESS' }).ciTone, '');
  assert.equal(queueStepModel({ status: 'clean', ci: '' }).ciLine, 'CI: bilinmiyor (yeşil varsayılmaz)');
  // Bilinmeyen/yeni değer: düz metin, hata yok
  assert.deepEqual(ciLineModel('SOMETHING_NEW'), { text: 'CI: SOMETHING_NEW', tone: '' });
  // Eylemler: iptalde yalnızca yeniden koştur (AI istemi / dala geç yok)
  assert.deepEqual(queueItemActions({ status: 'clean', ci: 'CANCELLED' }).map((a) => a.kind), ['rerun']);
  assert.deepEqual(queueItemActions({ status: 'clean', ci: 'CANCELLED' }, { teamMode: true }).map((a) => a.kind), ['rerun']);
});

test('dynamic per-project queue limits: fetchLimit, batchSize clamping, truncation note, and fallback parity', () => {
  const many = {
    repo: { mode: 'live', syncSteps: [{ id: 'prs', state: 'skipped' }], queueFetchLimit: 50, queueBatchSize: 30, totalRemoteBranches: 200, openPRsTruncated: true },
    branches: Array.from({ length: 45 }, (_, i) => ({ id: `r-${i}`, name: `feat/b-${String(i).padStart(2, '0')}`, state: 'open', hasRemote: true })),
  };
  assert.equal(queueFetchLimitOf(many), 50);
  assert.equal(queueBatchSizeOf(many), 30);
  assert.equal(queueCandidates(many).length, 30);
  assert.deepEqual(queueBatchSummary(many), { batch: 30, windowTotal: 45, total: 200, hasMore: true, tabBadge: '30/45/200' });
  assert.match(openPRsTruncationNote(many), /ilk 50 açık PR/);

  // Clamps batchSize <= fetchLimit when malformed/larger
  assert.equal(queueBatchSizeOf({ repo: { queueFetchLimit: 30, queueBatchSize: 100 } }), 30);
  assert.equal(queueFetchLimitOf({}), 20);
  assert.equal(queueBatchSizeOf({}), 20);

  // Fallback engine parity
  const eng = loadEngine();
  const updated = eng.setQueueLimits(50, 100);
  assert.equal(updated.repo.queueFetchLimit, 50);
  assert.equal(updated.repo.queueBatchSize, 50);
  assert.throws(() => eng.setQueueLimits(25, 20), /geçersiz çekme limiti/);
});

test('queueBatchExplainText explains 2-part and 3-part queue badges and stays empty when single number', () => {
  const single = { repo: { mode: 'live', syncSteps: [{ id: 'prs', state: 'skipped' }] }, branches: [{ id: 'r1', name: 'a', state: 'open', hasRemote: true }] };
  assert.equal(queueBatchExplainText(single), '');

  const twoPart = {
    repo: { mode: 'live', syncSteps: [{ id: 'prs', state: 'skipped' }], queueFetchLimit: 50, queueBatchSize: 20 },
    branches: Array.from({ length: 45 }, (_, i) => ({ id: `r-${i}`, name: `feat/b-${i}`, state: 'open', hasRemote: true })),
  };
  assert.match(queueBatchExplainText(twoPart), /20\/45/);
  assert.match(queueBatchExplainText(twoPart), /20 .*45/);

  const threePart = {
    repo: { mode: 'live', syncSteps: [{ id: 'prs', state: 'skipped' }], queueFetchLimit: 100, queueBatchSize: 50, totalRemoteBranches: 185 },
    branches: Array.from({ length: 89 }, (_, i) => ({ id: `r-${i}`, name: `feat/b-${i}`, state: 'open', hasRemote: true })),
  };
  assert.match(queueBatchExplainText(threePart), /50\/89\/185/);
  assert.match(queueBatchExplainText(threePart), /100/);
  assert.match(queueBatchExplainText(threePart), /185/);
});
