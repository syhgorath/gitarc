import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { runWithBtnBusy } from '../../web/modules/utils.js';

function makeFakeBtn(label) {
  const classes = new Set();
  const attrs = new Map();
  let nodes = [label];
  return {
    disabled: false,
    classList: {
      add: (c) => classes.add(c),
      remove: (c) => classes.delete(c),
      contains: (c) => classes.has(c),
    },
    setAttribute: (k, v) => attrs.set(k, v),
    removeAttribute: (k) => attrs.delete(k),
    getAttribute: (k) => attrs.get(k),
    get childNodes() { return nodes; },
    set textContent(v) { nodes = [v]; },
    get textContent() { return nodes.join(''); },
    replaceChildren(...next) { nodes = next; },
  };
}

test('runWithBtnBusy locks button, sets aria-busy, blocks double click, and restores on success/error', async () => {
  const prevDoc = globalThis.document;
  globalThis.document = { getElementById: () => null };
  try {
    const btn = makeFakeBtn('Onayla');
    let calls = 0;
    let release;
    const gate = new Promise((r) => { release = r; });

    const first = runWithBtnBusy(btn, 'Onaylanıyor...', async () => {
      calls++;
      assert.equal(btn.disabled, true);
      assert.equal(btn.classList.contains('btn-busy'), true);
      assert.equal(btn.getAttribute('aria-busy'), 'true');
      assert.equal(btn.textContent, 'Onaylanıyor...');
      await gate;
      return 'ok';
    });

    // İkinci eşzamanlı tıklama yok sayılır
    await runWithBtnBusy(btn, 'Onaylanıyor...', async () => { calls++; });
    assert.equal(calls, 1);

    release();
    assert.equal(await first, 'ok');
    assert.equal(btn.disabled, false);
    assert.equal(btn.classList.contains('btn-busy'), false);
    assert.equal(btn.getAttribute('aria-busy'), undefined);
    assert.equal(btn.textContent, 'Onayla');

    // Hata durumunda da kilit ve spinner temizlenir
    await assert.rejects(
      () => runWithBtnBusy(btn, 'Çalışıyor...', async () => { throw new Error('boom'); }),
      /boom/,
    );
    assert.equal(btn.disabled, false);
    assert.equal(btn.classList.contains('btn-busy'), false);
    assert.equal(btn.getAttribute('aria-busy'), undefined);
    assert.equal(btn.textContent, 'Onayla');
  } finally {
    globalThis.document = prevDoc;
  }
});

test('tasarim.css defines pure-CSS spinner on .btn-busy (not restricted to .btn)', () => {
  const css = fs.readFileSync(new URL('../../web/tasarim.css', import.meta.url), 'utf8');
  assert.match(css, /@keyframes\s+btnSpin/);
  assert.match(css, /^\.btn-busy\s*\{/m);
  assert.match(css, /^\.btn-busy::before\s*\{/m);
});

test('proposal, merge, protection, and queue modules wire runWithBtnBusy', () => {
  for (const mod of ['proposal.js', 'merge.js', 'protection.js', 'queue.js']) {
    const src = fs.readFileSync(new URL(`../../web/modules/${mod}`, import.meta.url), 'utf8');
    assert.match(src, /runWithBtnBusy/, `${mod} should use runWithBtnBusy`);
  }
});
