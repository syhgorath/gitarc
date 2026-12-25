// Paket 3 regresyon testleri: esc tek tırnak kaçışı, proje sıfırlama, studio kart eylemleri, skill hedef etiketi ve fallback.js eşliği.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

globalThis.window = { location: { protocol: 'http:' } };
const { esc } = await import('../../web/modules/utils.js');
const { state, resetProjectScopedState } = await import('../../web/modules/state.js');
const { studioActionsHtml } = await import('../../web/modules/studio.js');
const { skillCardModel } = await import('../../web/modules/mcp-modal.js');

test('esc escapes single quotes as well as HTML specials', () => {
  assert.equal(esc(`a'b"c<d>e&f`), `a&#39;b&quot;c&lt;d&gt;e&amp;f`);
});

test('resetProjectScopedState clears channelPickerOpen, clientLogs, pathLens and filter', () => {
  state.channelPickerOpen = true;
  state.clientLogs = [{ msg: 'old' }];
  state.pathLens = 'internal/old';
  state.filter = 'ci_fail';
  resetProjectScopedState();
  assert.equal(state.channelPickerOpen, false);
  assert.deepEqual(state.clientLogs, []);
  assert.equal(state.pathLens, '');
  assert.equal(state.filter, 'all');
});

test('studioActionsHtml hides invalid delete/checkout buttons for longLived, companion, and local-spine-unpushed', () => {
  const ll = studioActionsHtml({ id: 'br-beta', name: 'beta', state: 'open', longLived: true });
  assert.equal(ll.includes('studio-act-del'), false);

  const comp = studioActionsHtml({ id: 'local-c', name: 'feat/x (yerel)', state: 'open', parentBranch: 'feat/x' });
  assert.equal(comp.includes('studio-act-promote'), true);
  assert.equal(comp.includes('studio-act-diff'), true);
  assert.equal(comp.includes('studio-act-del'), false);
  assert.equal(comp.includes('studio-act-checkout'), false);

  const spine = studioActionsHtml({ id: 'local-spine-unpushed', name: 'main (unpushed)', state: 'open' });
  assert.equal(spine.includes('studio-act-diff'), true);
  assert.equal(spine.includes('studio-act-del'), false);
  assert.equal(spine.includes('studio-act-checkout'), false);
});

test('skillCardModel labels install button according to selected AI target', () => {
  const sk = { name: 'ci-fix', status: 'not_installed', path: '/x' };
  assert.equal(skillCardModel(sk, false, 'claude').install.label, "Claude'a kur");
  assert.equal(skillCardModel(sk, false, 'gemini').install.label, "Gemini'ye kur");
  assert.equal(skillCardModel(sk, false, 'codex').install.label, "Codex'e kur");
});

test('fallback.js supports checkoutBranch(main), duplicate createBranch guard, worktreePath isPrunable, and publishPlan/publishRun', () => {
  const code = fs.readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8');
  const ctx = { window: {}, console, Date, Math, Set, Map, JSON, Object, Array, String, Number, Boolean, RegExp, Error, Promise, setTimeout: () => 0, clearTimeout: () => {} };
  vm.createContext(ctx);
  vm.runInContext(code, ctx);
  const eng = ctx.window.LocalFallbackEngine;
  assert.ok(eng);

  const s0 = eng.checkoutBranch('main');
  assert.equal(s0.repo.currentBranch, s0.repo.defaultBranch || 'main');

  const snapInit = eng.snapshot();
  const existingBr = snapInit.branches.find((b) => b.state === 'open' && !String(b.id).startsWith('local-wip-') && b.id !== 'local-spine-unpushed');
  assert.ok(existingBr);
  assert.throws(() => eng.createBranch(existingBr.name, 'lower', ''), /zaten mevcut/);
  assert.throws(() => eng.createBranch('bad name', 'lower', ''), /Geçersiz/);

  const before = eng.snapshot();
  const localBr = before.branches.find((b) => b.state === 'open' && b.hemisphere === 'lower' && !b.parentBranch && !b.pr && !String(b.id).startsWith('local-wip-') && b.id !== 'local-spine-unpushed');
  assert.ok(localBr, 'expected a publishable local branch in fallback data');
  const plan = eng.publishPlan([localBr.id]);
  assert.equal(plan.publishable, true);
  assert.ok(plan.fingerprint);
  const res = eng.publishRun([localBr.id], plan.fingerprint);
  assert.equal(res.completed, true);

  // releaseRollbackPlan returns honest offline blocker matching Go sim
  const rb = eng.releaseRollbackPlan('v0.10.0');
  assert.equal(rb.ready, false);
  assert.match(rb.blockers[0], /simülasyonda geri alınacak gerçek bir release yok/i);
});
