import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { translateTrToEn } from '../../web/modules/i18n-tr-en.js';

test('translateTrToEn: ipuçları, düğmeler, sayılı ve çok satırlı metinler çevrilir; önek/boşluk korunur', () => {
  assert.equal(translateTrToEn("🌿 main'e Geç"), '🌿 Switch to main');
  assert.equal(translateTrToEn('  ⏳ CI Bitince Merge Et '), '  ⏳ Merge when CI finishes ');
  assert.equal(translateTrToEn("Yerel: main'e göre 3 commit ileride, 2 kaydedilmemiş dosya"), 'Local: 3 commit(s) ahead of main, 2 uncommitted file(s)');
  assert.equal(translateTrToEn('Uzakta açık Pull Request #421'), 'Open Pull Request #421 on the remote');
  assert.equal(translateTrToEn('✓ 3 artık dal temizlendi'), '✓ 3 leftover branch(es) cleaned up');
  assert.equal(translateTrToEn('2 saat önce'), '2 hours ago');
  assert.equal(translateTrToEn("🚀 Commit & PR #422'a Pushla"), '🚀 Commit & push to PR #422');
  assert.equal(
    translateTrToEn("Tümü (11 düğüm):\n• 8 yerel dal (klasik 'git branch' sayısı)\n• 1 GitHub birleşmiş PR parabolü\n• 2 diğer uzak/sanal dal."),
    "All (11 nodes):\n• 8 local branches (the classic 'git branch' count)\n• 1 GitHub merged PR arc(s)\n• 2 other remote/virtual branches.",
  );
});

test('translateTrToEn: tanınmayan metin, dal adı ve İngilizce metin AYNEN kalır (yanlış çeviri yerine Türkçe kalsın)', () => {
  for (const s of ['feat/terminal-audit-export', 'Hiç Bilinmeyen Bir Metin', 'Merge', 'All', '', '   ', 'fix/usb-exfat-update']) {
    assert.equal(translateTrToEn(s), s);
  }
  assert.equal(translateTrToEn(undefined), undefined);
});

test('index.html: elle yazılı her Türkçe title / aria-label / placeholder / etiket EN kipinde çevrilir (yeni Türkçe metin eklenirse bu test hatırlatır)', () => {
  const html = fs.readFileSync(new URL('../../web/index.html', import.meta.url), 'utf8').replace(/<!--[\s\S]*?-->/g, '');
  const trChars = /[çğıöşüÇĞİÖŞÜ]/;
  const found = new Set();
  for (const m of html.matchAll(/\b(?:title|aria-label|placeholder)="([^"]+)"/g)) found.add(m[1].replace(/&amp;/g, '&'));
  for (const m of html.matchAll(/>([^<>]*[çğıöşüÇĞİÖŞÜ][^<>]*)</g)) found.add(m[1].replace(/&amp;/g, '&').replace(/\s+/g, ' ').trim());
  const allow = new Set(['Switch interface language (English / Türkçe)']);
  const missing = [...found].filter((s) => s && trChars.test(s) && !allow.has(s) && translateTrToEn(s) === s);
  assert.deepEqual(missing, [], `EN kipinde çevrilmeyen Türkçe metinler: ${JSON.stringify(missing, null, 1)}`);
});
