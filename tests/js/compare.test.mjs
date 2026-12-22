// Dal karşılaştırma: saf yardımcılar ve çevrimdışı motor (Go'daki simCompareBranchesLocked ile aynı kurallar). Run: node --test tests/js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const { compareBranchNames, defaultComparePair, compareHeadline, compareColumns } = await import('../../web/modules/compare.js');

function loadEngine() {
  const ctx = { window: {}, console };
  vm.createContext(ctx);
  vm.runInContext(readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8'), ctx);
  return ctx.window.LocalFallbackEngine;
}

test('branch names: default branch first, rails next, synthetic and history-only cards left out, no duplicates', () => {
  const snap = {
    repo: { defaultBranch: 'main', tracks: [{ name: 'main' }, { name: 'beta' }] },
    branches: [
      { id: 'a', name: 'feat/a', state: 'open' },
      { id: 'b', name: 'beta', state: 'open' },
      { id: 'local-wip-working-tree', name: 'wip', state: 'open' },
      { id: 'c', name: 'old', state: 'merged' },
      { id: 'd', name: 'hist', state: 'open', historyOnly: true },
    ],
  };
  assert.deepEqual(compareBranchNames(snap), ['main', 'beta', 'feat/a']);
  assert.deepEqual(defaultComparePair(snap), ['main', 'beta']);
  assert.deepEqual(defaultComparePair({ repo: { defaultBranch: 'main' }, branches: [] }), ['main', '']);
});

test('headline distinguishes identical, same-content-different-history and real differences', () => {
  assert.match(compareHeadline({ identical: true, ahead: 0, behind: 0 }), /./);
  const same = compareHeadline({ identical: true, ahead: 1, behind: 2 });
  const diff = compareHeadline({ base: 'main', head: 'beta', ahead: 3, behind: 1, additions: 7, deletions: 2, files: [{ path: 'a' }, { path: 'b' }] });
  assert.notEqual(same, diff);
  assert.match(diff, /beta/);
  assert.match(diff, /3/);
  assert.match(diff, /\+7/);
  assert.equal(compareHeadline(null), '');
});

test('offline engine compares default branch with a branch in both directions and refuses other pairs', () => {
  const eng = loadEngine();
  const snap = eng.snapshot();
  const def = snap.repo.defaultBranch;
  const b = snap.branches.find((x) => x.state === 'open' && x.aheadMain > 0 && (x.changedFiles || []).length > 0);
  assert.ok(b, 'demo verisinde uygun dal olmalı');
  const fwd = eng.compareBranches(def, b.name);
  const back = eng.compareBranches(b.name, def);
  assert.equal(fwd.ahead, b.aheadMain);
  assert.equal(back.behind, b.aheadMain);
  assert.equal(fwd.ahead, back.behind);
  assert.ok(fwd.files.length > 0 && fwd.files.every((f) => f.status === 'M'));
  assert.throws(() => eng.compareBranches(b.name, b.name));
  assert.throws(() => eng.compareBranches(def, 'yok-boyle-dal'));
});

test('headline replaces EVERY placeholder (each appears twice) and reads left-to-right like the selectors', () => {
  const h = compareHeadline({ base: 'beta', head: 'main', ahead: 0, behind: 32, additions: 85, deletions: 3416, files: new Array(70).fill({ path: 'x' }) });
  assert.doesNotMatch(h, /[{}]/, `unreplaced placeholder left: ${h}`);
  assert.ok(h.indexOf('beta') < h.indexOf('main'), 'base (left selector) is mentioned first');
  assert.match(h, /32/);
});

test('commit columns follow the selector order: left = base-only, right = head-only', () => {
  const cols = compareColumns({ base: 'beta', head: 'main', ahead: 0, aheadCommits: [], behind: 2, behindCommits: [{ shortSha: 'a' }, { shortSha: 'b' }] });
  assert.equal(cols[0].branch, 'beta');
  assert.equal(cols[0].total, 2);
  assert.equal(cols[0].commits.length, 2);
  assert.equal(cols[1].branch, 'main');
  assert.equal(cols[1].total, 0);
});
