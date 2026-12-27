// Prune report classification and worktree-locked capsule tooltip tests. Run: node --test tests/js/*.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';

import { classifyPruneReport } from '../../web/modules/prune.js';
import { mergedPillModel } from '../../web/modules/capsule.js';

test('classifyPruneReport splits prunable, worktreeLocked, and dirty active HEAD leftovers', () => {
  const rep = classifyPruneReport([
    { id: '1', name: 'feat/done', state: 'merged', hasLocal: true, originGone: true, prunable: true },
    { id: '2', name: 'docs/wt', state: 'merged', hasLocal: true, originGone: true, prunable: false, worktreePath: '/tmp/wt-docs' },
    { id: '3', name: 'fix/dirty-head', state: 'merged', hasLocal: true, isHead: true, uncommittedCount: 2, prunable: false },
    { id: '4', name: 'beta', state: 'merged', hasLocal: true, longLived: true, worktreePath: '/tmp/wt-beta', prunable: false },
    { id: '5', name: 'local-wip-working-tree', state: 'open', hasLocal: true, worktreePath: '/tmp/wip', prunable: false },
  ]);

  assert.deepEqual(rep.prunable.map((x) => x.name), ['feat/done']);
  assert.deepEqual(rep.worktreeLocked.map((x) => x.name), ['docs/wt']);
  assert.equal(rep.worktreeLocked[0].removeCmd, 'git worktree remove "/tmp/wt-docs"');
  assert.deepEqual(rep.otherProtected.map((x) => x.name), ['fix/dirty-head']);
});

test('mergedPillModel explains prune skip and hides delete button when worktreePath is set', () => {
  const locked = mergedPillModel({
    id: '2',
    name: 'docs/wt',
    state: 'merged',
    hasLocal: true,
    originGone: true,
    worktreePath: '/tmp/wt-docs',
  }, false);

  assert.equal(locked.hasLocalLeftover, true);
  assert.match(locked.html, /📁 Local/);
  assert.match(locked.html, /Prune başka klasörde/);
  assert.match(locked.html, /\/tmp\/wt-docs/);
  assert.doesNotMatch(locked.html, /data-act="delete"/);

  const normal = mergedPillModel({
    id: '1',
    name: 'feat/done',
    state: 'merged',
    hasLocal: true,
    originGone: true,
  }, false);
  assert.match(normal.html, /💻 Local/);
  assert.match(normal.html, /data-act="delete"/);
});
