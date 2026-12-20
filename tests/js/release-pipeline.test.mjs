// tests/js/release-pipeline.test.mjs - 4 adımlı canlı sürüm boru hattı (PR → main CI → Actions → Release Hazır)
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { buildReleasePipelineModel, renderReleasePipelineHtml } from '../../web/modules/release.js';

test('buildReleasePipelineModel builds 4-step pipeline from PR, mainCI and latestRelease', () => {
  const snap = {
    repo: {
      defaultBranch: 'main',
      mainCI: { state: 'SUCCESS' },
      latestRelease: {
        tag: 'v0.10.17',
        state: 'PUBLISHED',
        ciState: 'SUCCESS',
        checks: [{ name: 'Desktop Packages', status: 'COMPLETED', conclusion: 'SUCCESS' }],
        assets: ['a.dmg', 'b.msi'],
      },
    },
    branches: [
      { id: 'b-promo', name: 'beta', state: 'merged', longLived: true, pr: { number: 226 } },
    ],
  };
  const m = buildReleasePipelineModel(snap);
  assert.equal(m.visible, true);
  assert.equal(m.steps.length, 4);
  assert.match(m.steps[0].label, /PR #226/);
  assert.equal(m.steps[0].tone, 'ok');
  assert.equal(m.steps[1].tone, 'ok');
  assert.equal(m.steps[2].tone, 'ok');
  assert.match(m.steps[3].detail, /Hazır \(2 paket\)/);
  assert.match(renderReleasePipelineHtml(snap), /rel-pipeline/);
});

test('buildReleasePipelineModel reports running PR CI and draft release honestly', () => {
  const snap = {
    repo: {
      defaultBranch: 'main',
      mainCI: { state: 'RUNNING' },
      latestRelease: { tag: 'v0.10.18', state: 'DRAFT', ciState: 'RUNNING', assets: [] },
    },
    branches: [
      { id: 'r1', name: 'chore/changelog-v0.10.18', state: 'open', pr: { number: 230, ci: { state: 'RUNNING' } } },
    ],
  };
  const m = buildReleasePipelineModel(snap);
  assert.equal(m.steps[0].tone, 'warn');
  assert.match(m.steps[0].detail, /Testler koşuyor/);
  assert.equal(m.steps[1].tone, 'warn');
  assert.equal(m.steps[2].tone, 'warn');
  assert.equal(m.steps[3].tone, 'warn');
  assert.match(m.steps[3].detail, /Taslak/);
});
