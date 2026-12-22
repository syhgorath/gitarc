// "CI Bitince Merge Et" ne zaman sunulur: CI sürüyorsa YA DA CI henüz belirmemişken zorunlu kontrol varsa.
// Run: node --test tests/js
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ciPendingForMerge } from '../../web/modules/syncsteps.js';
import { branchViewModel } from '../../web/modules/inspector-model.js';
import { actionRowHtmlOf } from '../../web/modules/capsule.js';

const pr = (ci) => ({ number: 7, reviewState: 'OPEN', ...(ci ? { ci: { state: ci } } : {}) });
const open = (extra = {}) => ({ id: 'a', name: 'a', state: 'open', hemisphere: 'upper', hasLocal: false, hasRemote: true, aheadMain: 1, pr: pr(), ...extra });
const snap = (requiredChecks) => ({ repo: { mode: 'live', requiredChecks } });

test('CI sürüyorsa her zaman beklenir', () => {
  assert.equal(ciPendingForMerge(open({ pr: pr('RUNNING') }), snap()), true);
});

test('CI henüz yok + zorunlu kontrol var → bekle (düz Merge GitHub reddine çarpar)', () => {
  assert.equal(ciPendingForMerge(open(), snap(['go (macos-latest)', 'web'])), true);
});

test('CI henüz yok + zorunlu kontrol yok/okunamadı → düz Merge (CI\'ı olmayan depoda boşuna beklenmez)', () => {
  assert.equal(ciPendingForMerge(open(), snap([])), false);
  assert.equal(ciPendingForMerge(open(), snap(undefined)), false);
  assert.equal(ciPendingForMerge(open(), { repo: {} }), false);
});

test('CI biliniyorsa (yeşil/kırmızı) beklenmez; PR yoksa ya da açık değilse hayır', () => {
  assert.equal(ciPendingForMerge(open({ pr: pr('SUCCESS') }), snap(['x'])), false);
  assert.equal(ciPendingForMerge(open({ pr: pr('FAILURE') }), snap(['x'])), false);
  assert.equal(ciPendingForMerge(open({ pr: null }), snap(['x'])), false);
  assert.equal(ciPendingForMerge(open({ state: 'merged' }), snap(['x'])), false);
  assert.equal(ciPendingForMerge(null, snap(['x'])), false);
});

test('inspector modeli: bekleyen CI "mergeWaitsForCI" olur ama isRunning (rozet/yeşil-kırmızı metni) uydurulmaz', () => {
  const v = branchViewModel(open(), snap(['web']));
  assert.equal(v.mergeWaitsForCI, true);
  assert.equal(v.isRunning, false, 'CI bilinmiyorken "çalışıyor" denmez');
});

test('kart düğmesi: CI belirmemişken "CI Bitince Merge Et", yoksa "Merge"', () => {
  const html = (ctx) => actionRowHtmlOf(open({ hemisphere: 'lower', hasLocal: true }), ctx);
  assert.match(html({ ciPending: true, isQueued: false }), /CI Bitince Merge Et/);
  assert.match(html({ ciPending: false, isQueued: false }), /⚡ Merge/);
});

// Proje değiştirirken süren kuyruk koşusu varsa uyarı (koşu etkin proje değişince durur, yarım kalabilir).
import { projectSwitchNotice } from '../../web/modules/syncsteps.js';

test('projectSwitchNotice: koşu yoksa null; koşu sürüyorsa DURMAYACAĞINI (arka planda süreceğini) söyler, onay sormaz', () => {
  assert.equal(projectSwitchNotice(null), null);
  assert.equal(projectSwitchNotice({ repo: { name: 'GitArc' } }), null);
  const n = projectSwitchNotice({ repo: { name: 'GitArc', queueRun: { total: 5, merged: 2, items: [] } } });
  assert.match(n, /GitArc: 2\/5 PR'lık kuyruk koşusu arka planda sürüyor/);
  assert.doesNotMatch(n, /DURUR|durur|istiyor musunuz/);
});

import { openPRsTruncationNote } from '../../web/modules/queue.js';

test('openPRsTruncationNote: liste sınıra dayandıysa söyler, yoksa boş', () => {
  assert.equal(openPRsTruncationNote(null), '');
  assert.equal(openPRsTruncationNote({ repo: {} }), '');
  assert.match(openPRsTruncationNote({ repo: { openPRsTruncated: true } }), /yalnızca ilk 20 açık PR/);
});

import { updateStatusText } from '../../web/modules/topbar.js';

test('updateStatusText: hiç denetlenmediyse "güncel" DENMEZ; denetlenemediyse nedeni söyler', () => {
  assert.match(updateStatusText({ appVersion: '0.10.0' }), /Not checked yet/);
  assert.match(updateStatusText({ appVersion: '0.10.0' }, { currentVersion: '0.10.0', checkError: 'ağ yok' }), /Denetlenemedi.*ağ yok/);
  assert.match(updateStatusText({ appVersion: '0.10.0' }, { currentVersion: '0.10.0', latestVersion: '0.11.0', updateAvailable: true }), /⬆ v0\.11\.0 \(current v0\.10\.0\)/);
  assert.match(updateStatusText({ appVersion: '0.10.0' }, { currentVersion: '0.10.0', latestVersion: '0.10.0', updateAvailable: false }), /Up to date \(v0\.10\.0\)/);
  assert.match(updateStatusText({ appVersion: '0.10.0', latestVersion: '0.10.0' }), /Up to date/);
});

import { updateActionModel } from '../../web/modules/topbar.js';

test('updateActionModel: "Güncelle" düğmesi yalnızca sunucu "kurulabilir" derse görünür; yoksa NEDEN ve elle yol yazılır', () => {
  const none = { showApply: false, label: '', version: '', note: '' };
  assert.deepEqual(updateActionModel(null), none);
  assert.deepEqual(updateActionModel({ checkError: 'ağ yok' }), none, 'denetlenemediyse düğme/not yok');
  assert.deepEqual(updateActionModel({ updateAvailable: false, latestVersion: '0.10.0' }), none, 'güncelse düğme yok');
  const ok = updateActionModel({ updateAvailable: true, installable: true, latestVersion: '0.11.1' });
  assert.equal(ok.showApply, true);
  assert.equal(ok.version, '0.11.1');
  assert.match(ok.label, /v0\.11\.1 sürümüne güncelle/);
  assert.match(ok.note, /imzası doğrulanır/);
  const cant = updateActionModel({ updateAvailable: true, installable: false, note: 'imza anahtarı tanımlı değil', updateCommand: 'git pull && go build' });
  assert.equal(cant.showApply, false);
  assert.match(cant.note, /Otomatik kurulamıyor: imza anahtarı tanımlı değil/);
  assert.match(cant.note, /git pull && go build/);
  // Güncel ama NEDEN var (kararlı kanalın en yenisi kurulu beta'dan eski / beta bilgisi okunamadı): düğme yok, not görünür
  const older = updateActionModel({ updateAvailable: false, latestVersion: '0.10.18', note: 'stable kanalının en yeni sürümü (v0.10.18), kurulu sürümden (v0.10.19-beta.1) eski; geri sürüme düşülmez' });
  assert.equal(older.showApply, false);
  assert.match(older.note, /geri sürüme düşülmez/);
  const noBeta = updateActionModel({ updateAvailable: false, channelNote: 'beta kanalı bilgisi okunamadı (HTTP 404)' });
  assert.match(noBeta.note, /beta kanalı bilgisi okunamadı/);
  const both = updateActionModel({ updateAvailable: true, installable: true, latestVersion: '0.10.19-beta.2', channelNote: 'kanal notu' });
  assert.equal(both.showApply, true);
  assert.match(both.note, /kanal notu/);
});

import { ciSnippetOf } from '../../web/modules/dock.js';

test('ciSnippetOf: ayıklanan hata ham log gürültüsünden önce gelir; atlanan-satır işaretçisi özete girmez', () => {
  assert.equal(ciSnippetOf(null), '');
  const ci = { state: 'FAILURE', rawLog: '… (400 satır atlandı)\nbir\niki', extracts: [{ symbol: 'TestX', fileLine: 'a_test.go:4', message: 'olmadı' }] };
  assert.equal(ciSnippetOf(ci), 'TestX · a_test.go:4 · olmadı');
  assert.equal(ciSnippetOf({ state: 'FAILURE', rawLog: '… (9 satır atlandı)\nbir\niki' }), 'bir\niki');
  assert.equal(ciSnippetOf({ state: 'SUCCESS', rawLog: 'x' }), '');
});
