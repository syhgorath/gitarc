// Tests for the pure helpers behind web/modules/scene.js. Run: node --test tests/js
import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';

import { state, el } from '../../web/modules/state.js';
import { MAIN_Y } from '../../web/modules/constants.js';
import { layoutSpinePositions, layoutBranchCrowd, layoutOpenApexPositions } from '../../web/modules/layout.js';
import { selectVisibleBranches, drawOrder, computeSceneBounds, remnantGeometry, companionRouteGeometry, workingTreeTetherGeometry, nodeVisual, spineNodeLabel, renderSVG } from '../../web/modules/scene.js';

const merged = (id, s, e, lane = 1, hemisphere = 'upper') => ({ id, name: id, state: 'merged', hemisphere, lane, startSpineIndex: s, endSpineIndex: e });
const open = (id, s, e, hemisphere = 'upper', lane = 1) => ({ id, name: id, state: 'open', hemisphere, lane, startSpineIndex: s, endSpineIndex: e });

beforeEach(() => { state.spinePositions = undefined; state.branchCrowdLayout = undefined; });

function bounds(nodes, branches) {
  const visible = selectVisibleBranches(branches, true);
  state.spinePositions = layoutSpinePositions(nodes, visible);
  const crowd = layoutBranchCrowd(visible);
  const apex = layoutOpenApexPositions(visible, crowd);
  return computeSceneBounds({ nodes, visibleBranches: visible, apexLayout: apex, branchCrowdLayout: crowd });
}

test('selectVisibleBranches: history-only branches are never drawn; merged ones follow the toggle', () => {
  const list = [open('o', 1, 2), merged('m', 0, 2), { ...merged('h', 0, 9), historyOnly: true }];
  assert.deepEqual(selectVisibleBranches(list, true).map((b) => b.id), ['o', 'm']);
  assert.deepEqual(selectVisibleBranches(list, undefined).map((b) => b.id), ['o', 'm'], 'unset toggle shows merged arches (default)');
  assert.deepEqual(selectVisibleBranches(list, false).map((b) => b.id), ['o'], 'toggle off hides merged arches only');
  assert.deepEqual(selectVisibleBranches(null, true), []);
});

test('drawOrder: merged arches first (drawn underneath), stable otherwise', () => {
  const order = drawOrder([open('o1', 1, 2), merged('m1', 0, 1), open('o2', 2, 3), merged('m2', 1, 2)]).map((b) => b.id);
  assert.deepEqual(order, ['m1', 'm2', 'o1', 'o2']);
  const input = [open('a', 0, 1)];
  drawOrder(input);
  assert.equal(input.length, 1, 'input is not mutated');
});

test('computeSceneBounds: minimum scene size for an empty/small repo', () => {
  const b = bounds([{ spineIndex: 0 }], []);
  assert.ok(b.sceneW >= 1280);
  assert.ok(b.sceneH >= 340);
  assert.ok(b.minY < MAIN_Y - 90, 'headroom above the spine');
  assert.equal(b.maxSpineIdx, 6, 'at least 7 spine slots');
});

test('computeSceneBounds: tall merged stacks lift the top, lower branches push the bottom down', () => {
  const nodes = new Array(10).fill(0).map((_, i) => ({ spineIndex: i }));
  const flat = bounds(nodes, [merged('a', 1, 3, 1)]);
  const tall = bounds(nodes, [merged('a', 1, 3, 1), merged('b', 1, 3, 9)]);
  assert.ok(tall.minY < flat.minY, 'a lane-9 arch needs more headroom');
  const lowerOnly = bounds(nodes, [open('l', 1, 3, 'lower')]);
  assert.ok(lowerOnly.sceneH >= flat.sceneH || lowerOnly.sceneH >= 340);
  assert.ok(Number.isFinite(lowerOnly.minY) && Number.isFinite(lowerOnly.sceneW));
});

test('computeSceneBounds: far open capsules widen the scene beyond the spine', () => {
  const nodes = new Array(6).fill(0).map((_, i) => ({ spineIndex: i }));
  const few = bounds(nodes, [open('a', 1, 2)]);
  const many = bounds(nodes, Array.from({ length: 12 }, (_, i) => open(`o${i}`, 1, 2)));
  assert.ok(many.sceneW > few.sceneW);
});

test('remnantGeometry: alternates the drop height by end index parity and anchors at the merge point', () => {
  const even = remnantGeometry({ endSpineIndex: 4 }, { endX: 600 });
  const odd = remnantGeometry({ endSpineIndex: 5 }, { endX: 600 });
  assert.equal(even.remY, MAIN_Y + 56);
  assert.equal(odd.remY, MAIN_Y + 56 + 30);
  assert.equal(even.mergeX, 600);
  assert.equal(even.remX, 618);
  assert.equal(even.d, `M 600 ${MAIN_Y} C 600 ${MAIN_Y + 30}, 602 ${MAIN_Y + 56}, 618 ${MAIN_Y + 56}`);
  state.spinePositions = [140, 296, 452];
  assert.equal(remnantGeometry({ endSpineIndex: 2 }, {}).mergeX, 452, 'falls back to the spine position when the geometry has no endX');
});

test('nodeVisual: latest node is biggest and highlighted; merge/head variants', () => {
  assert.deepEqual(nodeVisual({}, 0, 3), { isLatest: false, className: 'svg-node-circle', r: 5.5 });
  assert.deepEqual(nodeVisual({ isMerge: true }, 1, 3), { isLatest: false, className: 'svg-node-circle merge-node', r: 7 });
  assert.deepEqual(nodeVisual({ isHead: true }, 0, 3), { isLatest: false, className: 'svg-node-circle head-node', r: 5.5 });
  assert.deepEqual(nodeVisual({ isMerge: true }, 2, 3), { isLatest: true, className: 'svg-node-circle merge-node head-node', r: 8.5 });
});

test('spineNodeLabel: compacts repetitive Merge pull request and Merge branch subjects', () => {
  assert.equal(spineNodeLabel('Merge pull request #169 from syhgorath/feat/btn-spinner'), '#169 btn-spinner');
  assert.equal(spineNodeLabel("Merge branch 'fix/auth'"), 'merge fix/auth');
  assert.equal(spineNodeLabel('feat: normal commit'), 'feat: normal commit');
});

test('companionRouteGeometry: connects lower local fix apex upward to parent PR apex', () => {
  const aligned = companionRouteGeometry({ apexX: 500, apexY: 360 }, { apexX: 500, apexY: 180 });
  assert.match(aligned.d, /^M 500 353 C 546 /);
  assert.ok(aligned.mx > 500, 'vertically aligned route curves to the right of spine');
  assert.ok(aligned.my > 180 && aligned.my < 360);

  const offset = companionRouteGeometry({ apexX: 400, apexY: 360 }, { apexX: 540, apexY: 180 });
  assert.match(offset.d, /^M 400 353 C 400 /);
  assert.ok(offset.mx > 400 && offset.mx < 540);
});

test('workingTreeTetherGeometry: anchors directly below main HEAD down to working tree apex', () => {
  const t = workingTreeTetherGeometry({ startX: 600, apexX: 640, apexY: MAIN_Y + 90 });
  assert.equal(t.sx, 600);
  assert.equal(t.sy, MAIN_Y + 10);
  assert.equal(t.ex, 640);
  assert.equal(t.ey, MAIN_Y + 84);
  assert.match(t.d, /^M 600 /);
});

test('renderSVG draws 2.5D passive rails and cross-rail bridges without ReferenceError', () => {
  const makeNode = (tag) => ({
    tag,
    attrs: {},
    children: [],
    textContent: '',
    style: {},
    setAttribute(k, v) { this.attrs[k] = String(v); },
    getAttribute(k) { return this.attrs[k]; },
    appendChild(c) { this.children.push(c); return c; },
    addEventListener() {},
    querySelector(sel) {
      if (sel === 'defs') return this.children.find((c) => c.tag === 'defs') || null;
      return null;
    },
    set innerHTML(_) { this.children = []; },
  });
  const prevDoc = globalThis.document;
  const prevSvg = el.svg;
  const prevSnap = state.snapshot;
  globalThis.document = {
    createElementNS: (_ns, tag) => makeNode(tag),
    createElement: (tag) => makeNode(tag),
    getElementById: () => null,
  };
  el.svg = makeNode('svg');
  state.snapshot = {
    repo: {
      id: 'live-multi',
      mode: 'live',
      defaultBranch: 'main',
      tracks: [
        { name: 'main', active: true, tone: 'emerald', nodes: [{ shortSha: 'aaa1111', subject: 'init' }] },
        { name: 'develop', active: false, position: 'below', tone: 'purple', aheadBase: 2, nodes: [{ shortSha: 'bbb2222', subject: 'dev' }] },
      ],
      crossRailLinks: [
        { fromRail: 'develop', toRail: 'main', fromSha: 'bbb2222', toSha: 'aaa1111', direction: 'incoming', state: 'merged', label: 'develop → main' },
      ],
    },
    nodes: [{ sha: 'aaa1111', shortSha: 'aaa1111', subject: 'init', spineIndex: 0 }],
    branches: [],
  };
  try {
    assert.doesNotThrow(() => renderSVG({}));
    const passiveLayer = el.svg.children.find((c) => c.attrs.id === 'passive-rails-layer');
    assert.ok(passiveLayer, 'passive rails layer should be rendered');
    assert.ok(passiveLayer.children.length >= 2, 'should contain passive rail and cross-rail bridge');
  } finally {
    globalThis.document = prevDoc;
    el.svg = prevSvg;
    state.snapshot = prevSnap;
  }
});
