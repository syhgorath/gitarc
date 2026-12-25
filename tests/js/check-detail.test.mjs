// CI kontrol "Detay"ı: simge kuralı ve çevrimdışı motor (Go'daki CheckDetails ile aynı kural). Run: node --test tests/js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import {
  stepIcon,
  toggleCheckDetail,
  restoreOpenCheckDetails,
  isCheckDetailOpen,
  resetCheckDetailState,
} from '../../web/modules/check-detail.js';

function loadEngine() {
  const ctx = { window: {}, console };
  vm.createContext(ctx);
  vm.runInContext(readFileSync(new URL('../../web/fallback.js', import.meta.url), 'utf8'), ctx);
  return ctx.window.LocalFallbackEngine;
}

test('step icon: conclusion wins over status; unknown never looks like success', () => {
  assert.equal(stepIcon({ status: 'COMPLETED', conclusion: 'SUCCESS' }), '✅');
  assert.equal(stepIcon({ status: 'COMPLETED', conclusion: 'FAILURE' }), '❌');
  assert.equal(stepIcon({ status: 'IN_PROGRESS' }), '⏳');
  assert.equal(stepIcon({ status: 'QUEUED' }), '🕓');
  assert.equal(stepIcon({ status: 'COMPLETED' }), '•');
  assert.equal(stepIcon(null), '•');
});

test('offline engine only accepts GitHub Actions job links and never invents a log', () => {
  const eng = loadEngine();
  const d = eng.checkDetails('https://github.com/o/r/actions/runs/123/job/456');
  assert.equal(d.runId, '123');
  assert.equal(d.jobId, '456');
  assert.equal(d.steps.length, 0);
  assert.equal(d.log, undefined);
  assert.throws(() => eng.checkDetails('https://github.com'));
  assert.throws(() => eng.checkDetails(''));
});

test('açık Detay paneli yeniden çizim sonrası açık kalır ve kapatınca/proje değişince temizlenir', async () => {
  resetCheckDetailState();
  const makeEl = (tag = 'div', cls = '') => {
    const el = {
      tagName: tag.toUpperCase(),
      className: cls,
      textContent: '',
      hidden: false,
      dataset: {},
      children: [],
      classList: { contains: (c) => cls.split(/\s+/).includes(c) },
      appendChild(child) { this.children.push(child); return child; },
      addEventListener() {},
      querySelector() { return null; },
    };
    return el;
  };
  const oldDoc = globalThis.document;
  const oldWin = globalThis.window;
  globalThis.document = {
    createElement: (tag) => makeEl(tag),
  };
  globalThis.window = {
    location: { protocol: 'file:' },
    LocalFallbackEngine: {
      checkDetails: (url) => ({
        runId: '123',
        jobId: '456',
        status: 'COMPLETED',
        conclusion: 'SUCCESS',
        url,
        steps: [{ name: 'go test', status: 'COMPLETED', conclusion: 'SUCCESS' }],
      }),
    },
  };
  const { state } = await import('../../web/modules/state.js');
  const prevOffline = state.offlineMode;
  state.offlineMode = true;
  try {
    const url = 'https://github.com/o/r/actions/runs/123/job/456';
    const makePair = () => {
      const panel = makeEl('div', 'ci-check-detail');
      panel.hidden = true;
      const row = { nextElementSibling: panel };
      const btn = {
        dataset: { checkUrl: url, checkName: 'go' },
        closest: (sel) => (sel === '.ci-check-row' ? row : null),
      };
      return { btn, panel };
    };

    const first = makePair();
    await toggleCheckDetail(first.btn);
    assert.equal(first.panel.hidden, false);
    assert.equal(first.panel.dataset.state, 'done');
    assert.equal(isCheckDetailOpen(url), true);

    // Polling yeniden çizimi simüle edilir: yeni gizli DOM düğümleri gelir.
    const second = makePair();
    restoreOpenCheckDetails({ querySelectorAll: () => [second.btn] });
    assert.equal(second.panel.hidden, false, 'açık panel yeniden çizimden sonra açık kalmalı');
    assert.equal(second.panel.dataset.state, 'done');

    // Kullanıcı kapatınca artık açık tutulmamalı.
    await toggleCheckDetail(second.btn);
    assert.equal(second.panel.hidden, true);
    assert.equal(isCheckDetailOpen(url), false);
    const third = makePair();
    restoreOpenCheckDetails({ querySelectorAll: () => [third.btn] });
    assert.equal(third.panel.hidden, true);

    // Tekrar açıp proje değişimi sıfırlamasını doğrula.
    await toggleCheckDetail(third.btn);
    assert.equal(isCheckDetailOpen(url), true);
    resetCheckDetailState();
    assert.equal(isCheckDetailOpen(url), false);
  } finally {
    state.offlineMode = prevOffline;
    globalThis.document = oldDoc;
    globalThis.window = oldWin;
  }
});
