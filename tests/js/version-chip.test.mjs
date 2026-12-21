import test from 'node:test';
import assert from 'node:assert/strict';
import { versionView, updateStatusText } from '../../web/modules/topbar.js';
import { setLang } from '../../web/modules/i18n.js';

test('sürüm rozeti: kaynaktan derlenmiş ikili "dev · <sha>" gösterir ve "Güncelle" önermez; sürüm derlemesi gerçek numarayı gösterir', () => {
  assert.equal(versionView({ appVersion: '0.10.0', sourceBuild: true, buildRev: 'abc1234' }).text, 'dev · abc1234');
  assert.equal(versionView({ appVersion: '0.10.0', sourceBuild: true, buildRev: 'abc1234', updateAvailable: true }).text, 'dev · abc1234');
  assert.equal(versionView({ appVersion: '0.10.0', sourceBuild: true }).text, 'dev');
  assert.equal(versionView({ appVersion: '0.10.17' }).text, 'v0.10.17');
  assert.equal(versionView({ appVersion: '0.10.17', updateAvailable: true }).text, 'v0.10.17 ⬆ Güncelle');
});

test('sürüm durumu satırı: kaynak derlemesinde sürüm karşılaştırması yapılmadığını söyler', () => {
  setLang('en', { persist: false, doc: null });
  assert.match(updateStatusText({ appVersion: '0.10.0', sourceBuild: true, buildRev: 'abc1234' }), /dev · abc1234 · built from source/);
  assert.match(updateStatusText({ appVersion: '0.10.0' }, { sourceBuild: true, buildRev: 'abc1234', currentVersion: '0.10.0' }), /built from source/);
});
