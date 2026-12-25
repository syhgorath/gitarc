// Hızlı Birleştirme (Fast Merge) arayüz modelleri ve çevrimdışı LocalFallbackEngine eşliği testleri.
// Run: node --test tests/js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import {
  fastMergeSummaryModel,
  fastMergeItemModel,
  fastMergeActionModel,
  fastMergeResultModel,
} from '../../web/modules/fast-merge.js';
import { defaultQueueTab } from '../../web/modules/queue.js';

function loadFallbackEngine(transform) {
  let src = readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8');
  if (transform) src = transform(src);
  const ctx = { window: {}, console };
  vm.createContext(ctx);
  vm.runInContext(src, ctx);
  return ctx.window.LocalFallbackEngine;
}

test('defaultQueueTab: fast sekmesi asla otomatik seçilmez; açıkça istenirse fast döner', () => {
  const withPR = {
    branches: [{ id: 'b1', name: 'feat/a', state: 'open', pr: { number: 10 } }],
  };
  assert.equal(defaultQueueTab(withPR), 'merge');
  assert.equal(defaultQueueTab({ branches: [] }), 'merge');
  assert.equal(defaultQueueTab(withPR, { tab: 'fast' }), 'fast');
});

test('fastMerge UI modelleri: özet, satır rozetleri, onay metni ve sonuç raporu', () => {
  const plan = {
    baseBranch: 'main',
    mergeMethod: 'squash',
    requiredChecks: ['go-test'],
    strictUpToDate: true,
    rulesKnown: true,
    blockers: [],
    warnings: ["Birleşmiş hâlin testi yapılmadı, main CI'ını izleyin."],
    mergeableCount: 1,
    skippedCount: 1,
    runnable: true,
    fingerprint: 'abcd1234',
  };
  const s = fastMergeSummaryModel(plan);
  assert.equal(s.mergeMethod, 'squash');
  assert.deepEqual(s.requiredChecks, ['go-test']);
  assert.equal(s.runnable, true);

  const okItem = fastMergeItemModel({
    number: 10,
    branch: 'feat/ok',
    title: 'ok',
    decision: 'mergeable',
    reason: 'hazır',
    requiredChecks: [{ name: 'go-test', status: 'SUCCESS' }],
    infoChecks: [{ name: 'macos-ci', status: 'CANCELLED' }],
  });
  assert.equal(okItem.decisionTone, 'ok');
  assert.equal(okItem.requiredPills[0].cls, 'ok');
  assert.match(okItem.infoPills[0].text, /macos-ci: CANCELLED/);

  const badItem = fastMergeItemModel({
    number: 11,
    branch: 'feat/bad',
    decision: 'skipped',
    reason: 'go-test: FAILURE',
    requiredChecks: [{ name: 'go-test', status: 'FAILURE' }],
  });
  assert.equal(badItem.decisionTone, 'warn');
  assert.equal(badItem.requiredPills[0].cls, 'bad');

  const actNoDel = fastMergeActionModel(plan, false, false);
  assert.equal(actNoDel.enabled, true);
  assert.match(actNoDel.confirmText, /Birleşmiş hâlin testi yapılmadı/);
  assert.match(actNoDel.confirmText, /silinmeyecek/);
  const actDel = fastMergeActionModel(plan, false, true);
  assert.match(actDel.confirmText, /UZAK dalları/);
  assert.equal(fastMergeActionModel(plan, true, false).enabled, false);

  const res = fastMergeResultModel({
    stoppedEarly: true,
    stopReason: 'HTTP 409',
    merged: [{ number: 10, branch: 'feat/ok', remoteDeleted: true }],
    skipped: [{ number: 11, branch: 'feat/bad', status: 'failed', reason: 'HTTP 409' }],
    remaining: [12],
    mainHeadSha: 'abcdef123456',
    mainCiUrl: 'https://github.com/acme/demo/actions/runs/9',
    mainCiState: 'IN_PROGRESS',
    warning: "Birleşmiş hâlin testi yapılmadı, main CI'ını izleyin.",
  });
  assert.equal(res.stoppedEarly, true);
  assert.match(res.mergedLines[0], /uzak dal silindi/);
  assert.match(res.remainingText, /#12/);
  assert.equal(res.mainCiUrl, 'https://github.com/acme/demo/actions/runs/9');
});

test('LocalFallbackEngine fastMerge: fail-closed, parmak izi doğrulaması ve uzak dal silme', () => {
  const eng = loadFallbackEngine();
  // Korumasız varsayılan demo -> fail-closed
  const blockedPlan = eng.fastMergePlan();
  assert.equal(blockedPlan.rulesKnown, false);
  assert.equal(blockedPlan.runnable, false);
  assert.ok(blockedPlan.blockers.length > 0);
  assert.equal(blockedPlan.fingerprint, '');

  // Dal korumasını etkinleştir: varsayılan seed PR'larının tümü engel (REVIEW_REQUIRED / CHANGES_REQUESTED / CONFLICTING)
  const prot = eng.protectionPlan('ci', ['Build & Binary Compile']);
  eng.applyProtection('ci', ['Build & Binary Compile'], prot.fingerprint);

  const plan = eng.fastMergePlan();
  assert.equal(plan.rulesKnown, true);
  assert.deepEqual(JSON.parse(JSON.stringify(plan.requiredChecks)), ['Build & Binary Compile']);
  assert.ok(plan.warnings.some((w) => w.includes('Birleşmiş hâlin testi yapılmadı')));
  assert.notEqual(plan.fingerprint, '');
  assert.equal(plan.items.find((i) => i.number === 421).decision, 'skipped');
  assert.equal(plan.items.find((i) => i.number === 422).decision, 'skipped');
  assert.equal(plan.items.find((i) => i.number === 424).decision, 'skipped');

  // Test kopyasında onaylı + zorunlu yeşil + zorunlu olmayan CANCELLED PR ile çalıştır
  const makeGreen = (src) => src.replace(
    "reviewState: 'REVIEW_REQUIRED',\n              ci: {\n                state: 'SUCCESS', workflow: 'ci.yml', duration: '1m 45s',",
    "reviewState: 'APPROVED',\n              ci: {\n                state: 'SUCCESS', workflow: 'ci.yml', duration: '1m 45s',",
  ).replace(
    "{ name: 'Security & Secret Scan', status: 'COMPLETED', conclusion: 'SUCCESS', detailsUrl: 'https://github.com' }",
    "{ name: 'macOS CI', status: 'COMPLETED', conclusion: 'CANCELLED', detailsUrl: 'https://github.com' }",
  );
  const engOk = loadFallbackEngine(makeGreen);
  const protOk = engOk.protectionPlan('ci', ['Build & Binary Compile']);
  engOk.applyProtection('ci', ['Build & Binary Compile'], protOk.fingerprint);
  engOk.resolveConflict('br-open-421', 'union');

  const okPlan = engOk.fastMergePlan({ prNumbers: [421] });
  assert.equal(okPlan.runnable, true);
  assert.equal(okPlan.items[0].decision, 'mergeable');
  assert.equal(okPlan.items[0].infoChecks[0].name, 'macOS CI');
  assert.equal(okPlan.items[0].infoChecks[0].status, 'CANCELLED');

  // Yanlış parmak izi reddedilir
  assert.throws(() => engOk.fastMergeRun({ prNumbers: [421] }, 'wrongfp'), /parmak izi/);

  const res = engOk.fastMergeRun({ prNumbers: [421], deleteBranch: false }, okPlan.fingerprint);
  assert.equal(res.mode, 'fallback');
  assert.equal(res.merged.length, 1);
  assert.equal(res.merged[0].remoteDeleted, false);
  assert.equal(res.warning, "Birleşmiş hâlin testi yapılmadı, main CI'ını izleyin.");
  const after = engOk.snapshot().branches.find((b) => b.id === 'br-open-421');
  assert.equal(after.state, 'merged');
  assert.equal(Boolean(after.originGone), false);

  // deleteBranch: true iken yalnız uzak dal işaretlenir
  const engDel = loadFallbackEngine(makeGreen);
  const protDel = engDel.protectionPlan('ci', ['Build & Binary Compile']);
  engDel.applyProtection('ci', ['Build & Binary Compile'], protDel.fingerprint);
  engDel.resolveConflict('br-open-421', 'union');
  const delPlan = engDel.fastMergePlan({ prNumbers: [421] });
  const delRes = engDel.fastMergeRun({ prNumbers: [421], deleteBranch: true }, delPlan.fingerprint);
  assert.equal(delRes.merged[0].remoteDeleted, true);
  assert.equal(engDel.snapshot().branches.find((b) => b.id === 'br-open-421').originGone, true);
});
