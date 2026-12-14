// Dal koruması: çevrimdışı motor Go ile aynı kuralları taşır (yalnızca güçlendir, onaysız uygulama yok) ve pencere modeli.
// Run: node --test tests/js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

import { changeRows, canApplyPlan, applyLabel, currentRows, PROTECTION_PROFILES } from '../../web/modules/protection.js';

function loadEngine() {
  const ctx = { window: {}, console };
  vm.createContext(ctx);
  vm.runInContext(readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8'), ctx);
  return ctx.window.LocalFallbackEngine;
}

test('profiles match the engine: temel, ci, siki', () => {
  assert.deepEqual(PROTECTION_PROFILES.map((p) => p.id), ['temel', 'ci', 'siki']);
});

test('plan of an unprotected demo repo lists changes and never applies anything', () => {
  const eng = loadEngine();
  const plan = eng.protectionPlan('ci', ['test']);
  assert.equal(plan.state, 'none');
  assert.ok(plan.applicable && plan.fingerprint && plan.changes.length > 0);
  assert.deepEqual([...plan.target.checks], ['test']);
  assert.equal(plan.target.strictUpToDate, true);
  assert.ok(!eng.snapshot().repo.branchProtected, 'plan must not protect');
});

test('apply requires the fingerprint of the shown plan', () => {
  const eng = loadEngine();
  assert.throws(() => eng.applyProtection('ci', ['test'], ''), /onaylanmadı/);
  const plan = eng.protectionPlan('ci', ['test']);
  assert.throws(() => eng.applyProtection('ci', ['lint'], plan.fingerprint), /onaylanmadı/, 'a plan for other checks must not confirm');
  const snap = eng.applyProtection('ci', ['test'], plan.fingerprint);
  assert.equal(snap.repo.branchProtected, true);
  assert.equal(snap.repo.protectionState, 'active');
  assert.match(snap.repo.protectionSummary, /CI: test/);
});

test('a second identical apply has nothing to change', () => {
  const eng = loadEngine();
  eng.applyProtection('temel', [], eng.protectionPlan('temel', []).fingerprint);
  const again = eng.protectionPlan('temel', []);
  assert.equal(again.changes.length, 0);
  assert.throws(() => eng.applyProtection('temel', [], again.fingerprint), /zaten karşılıyor/);
});

test('protection is only ever strengthened: a stricter existing rule survives a weaker profile', () => {
  const eng = loadEngine();
  eng.applyProtection('siki', ['build'], eng.protectionPlan('siki', ['build']).fingerprint);
  const plan = eng.protectionPlan('temel', []);
  assert.equal(plan.target.approvals, 1);
  assert.equal(plan.target.enforceAdmins, true);
  assert.deepEqual([...plan.target.checks], ['build'], 'required checks are never dropped');
  assert.equal(plan.changes.length, 0);
});

test('ci profile without a selected check says so honestly', () => {
  const plan = loadEngine().protectionPlan('ci', []);
  assert.match(plan.notes.join(' '), /seçilmedi/);
});

test('bad profile and bad check names are rejected', () => {
  const eng = loadEngine();
  assert.throws(() => eng.protectionPlan('hepsi', []), /bilinmeyen koruma profili/);
  assert.throws(() => eng.protectionPlan('ci', ['a\nb']), /geçersiz kontrol adı/);
});

test('window model: rows, apply gating and label', () => {
  const plan = { applicable: true, fingerprint: 'x', changes: [{ label: 'PR zorunlu', from: 'hayır', to: 'evet' }] };
  assert.deepEqual(changeRows(plan), [{ label: 'PR zorunlu', from: 'hayır', to: 'evet' }]);
  assert.equal(canApplyPlan(plan), true);
  assert.equal(canApplyPlan({ ...plan, applicable: false }), false);
  assert.equal(canApplyPlan({ ...plan, changes: [] }), false);
  assert.equal(canApplyPlan(null), false);
  assert.equal(applyLabel(plan), '🛡️ Apply 1 Change(s)');
  assert.equal(applyLabel({ ...plan, changes: [] }), '🛡️ Nothing to Change');
});

test('currentRows: "şu an" listesi korumanın bugünkü hâlini sade satırlara çevirir', () => {
  assert.deepEqual(currentRows(null), []);
  const rows = currentRows({ current: { requirePR: true, approvals: 0, strictUpToDate: true, checks: ['test'], blockForcePush: true, blockDeletion: false, enforceAdmins: false } });
  const by = Object.fromEntries(rows.map((r) => [r.label, r]));
  assert.equal(by['No push without PR'].on, true);
  assert.equal(by['Require passing CI checks'].value, 'test');
  assert.equal(by['Branch must be up to date with main'].on, true);
  assert.equal(by['Required approvals'].on, false);
  assert.equal(by['Block branch deletion'].on, false);
  const none = currentRows({ current: { checks: [] } });
  assert.equal(none.find((r) => r.label.startsWith('Require passing CI')).value, 'no required checks');
});
