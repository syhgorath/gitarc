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

test('translateTrToEn: sunucu (Go fmt) mesajları — kuyruk durdu, dal güncelleme, yayın, eylem günlüğü; içteki neden de çevrilir', () => {
  assert.equal(
    translateTrToEn('Koşu durdu (blocked): #233 fix/i18n-surum-changelog: CI başarısız; kuyruk durur, önce testleri düzeltin'),
    'Run stopped (blocked): #233 fix/i18n-surum-changelog: CI failed; the queue stops, fix the tests first',
  );
  // kısa "%s birleştirildi" kalıbı daha özgül olanları yutmamalı
  assert.equal(translateTrToEn('Koşu bitti: 2 PR birleştirildi'), 'Run finished: 2 PR(s) merged');
  assert.equal(translateTrToEn('PR #4 birleştirildi (merge commit, dal ucu abc1234)'), 'PR #4 merged (merge commit, branch tip abc1234)');
  assert.equal(translateTrToEn('Koşu başladı: 3 PR sırayla işlenecek'), 'Run started: 3 PR(s) will be processed in order');
  // isteğe bağlı sondaki ek boş olabilir ya da çevrilebilir
  assert.equal(
    translateTrToEn("feat/x, main'e göre güncellendi (3 commit, yeni uç abc1234)"),
    'feat/x was updated against main (3 commit(s), new tip abc1234)',
  );
  assert.equal(
    translateTrToEn("feat/x, main'e göre güncellendi (3 commit, yeni uç abc1234) (Team Server modunda aktif yerel HEAD değiştirilmedi)"),
    'feat/x was updated against main (3 commit(s), new tip abc1234) (the active local HEAD was not changed in Team Server mode)',
  );
  assert.equal(translateTrToEn('Çakışma Çözümü (ours)'), 'Conflict Resolution (ours)');
  assert.equal(translateTrToEn('omurga dalı beta olarak sabitlendi'), 'spine branch pinned as beta');
  assert.equal(translateTrToEn("Dal origin'e pushlandı ve PR açıldı"), 'Branch pushed to origin and PR opened');
  assert.equal(translateTrToEn('🧹 Kalıntıyı Sil'), '🧹 Delete leftover');
  assert.equal(translateTrToEn('Canlı Terminal'), 'Live Terminal');
});

test('translateTrToEn: dock.js ve studio.js içindeki elle yazılı Türkçe metinler çevrilir (EN kipinde karışık dil kalmaz)', () => {
  const src = fs.readFileSync(new URL('../../web/modules/dock.js', import.meta.url), 'utf8') + fs.readFileSync(new URL('../../web/modules/studio.js', import.meta.url), 'utf8');
  for (const lit of ['Kuyruk koşusu durdu', 'Kalıntıyı Sil', 'Canlı Terminal']) {
    assert.ok(src.includes(lit), `${lit} kaynakta bulunmalı (test güncel tutulmalı)`);
    assert.notEqual(translateTrToEn(lit), lit, `${lit} çevrilmeli`);
  }
});

test('release kanal mesajları EN kipinde çevrilir', () => {
  assert.equal(
    translateTrToEn("'beta' ön-sürüm kanalıdır; kararlı sürüm (v0.2.0) kesilemez. Örn: v0.1.1-beta.1"),
    "'beta' is a pre-release channel; a stable version (v0.2.0) cannot be cut from it. E.g. v0.1.1-beta.1",
  );
  assert.equal(translateTrToEn('Release PR (CHANGELOG) yalnızca kararlı kanal içindir'), 'Release PR (CHANGELOG) is for the stable channel only');
  assert.equal(
    translateTrToEn("Yerel 'beta' dalında pushlanmamış 2 commit var; etiket yalnızca uzaktaki uca (abc1234) konur."),
    "Local branch 'beta' has 2 unpushed commit(s); the tag is placed on the remote tip (abc1234) only.",
  );
});

test('translateTrToEn: iptal edilmiş CI gerekçesi (kuyruk durma nedeni, adlı/adsız) ve satırları İngilizceye çevrilir', () => {
  const named = '#1 a: CI iptal edildi (çoğu kez GitHub runner kapasitesi; test hatası değil) — iptal olan: macOS (Apple Silicon). İptal olan işi yeniden koşturun (gh run rerun <koşu> --failed) ve kuyruğu yeniden başlatın';
  assert.equal(translateTrToEn(named), '#1 a: CI was cancelled (often GitHub runner capacity; not a test failure) — cancelled: macOS (Apple Silicon). Re-run the cancelled job (gh run rerun <run> --failed) and restart the queue');
  const unnamed = 'CI iptal edildi (çoğu kez GitHub runner kapasitesi; test hatası değil). İptal olan işi yeniden koşturun (gh run rerun <koşu> --failed) ve kuyruğu yeniden başlatın';
  assert.doesNotMatch(translateTrToEn(unnamed), /iptal|koşturun/);
  assert.equal(translateTrToEn('CI: iptal edildi (test hatası değil; çoğu kez GitHub runner kapasitesi)'), 'CI: cancelled (not a test failure; often GitHub runner capacity)');
  assert.equal(translateTrToEn('#7 feat/x: CI iptal edildi (test hatası değil); iptal olan işi yeniden koşturun.'), '#7 feat/x: CI was cancelled (not a test failure); re-run the cancelled job.');
});
