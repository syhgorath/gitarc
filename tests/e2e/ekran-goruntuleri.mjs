// README ekran görüntülerini (demo/simülasyon verisiyle, EN arayüzde) üretir. Kullanım: node tests/e2e/ekran-goruntuleri.mjs <çıktı-klasörü> <sim-url>
// Sonra tam pencere olanları: scripts/ekran-cercevesi.py girdi.png cikti.svg (tarayıcı penceresi çerçevesi). Yalnızca geliştirme için.

import { launch } from './cdp.mjs';
const OUT = process.argv[2], URL = process.argv[3];
const b = await launch({ width: 1680, height: 960 });
const click = (sel) => b.eval(`(()=>{const e=document.querySelector(${JSON.stringify(sel)}); if(!e) throw new Error('yok: ${sel}'); e.click(); return true;})()`);
const wait = (c, t = 8000) => b.waitFor(c, t);
const mustWait = async (c, label, t = 8000) => {
  const ok = await wait(c, t);
  if (!ok) throw new Error(`bekleme zaman aşımı: ${label}`);
};

// README görselleri İngilizce arayüzle üretilir (makine dilinden bağımsız).
await b.goto(URL);
await b.eval(`localStorage.setItem('gitarc_lang','en')`);
await b.goto(URL);
await b.sleep(1500);
await mustWait(`document.querySelectorAll('#rail-svg .fo-capsule').length > 2`, 'kapsüller');

// 1 kokpit
await b.shot(`${OUT}/kokpit.png`);
// 2 üst çubuk + çipler (kırpma)
await b.shot(`${OUT}/ust-cubuk-ve-cipler.png`, { x: 0, y: 0, width: 1680, height: 150 });
// 3 hata radarı (alt çekmece kırpma)
const dock = await b.eval(`(()=>{const r=document.getElementById('bottom-dock').getBoundingClientRect(); return {x:r.x,y:r.y,width:r.width,height:r.height}})()`);
await b.shot(`${OUT}/hata-radari.png`, dock);
// 4 çoklu-proje dashboard
await click('#btn-dashboard');
await mustWait(`!document.getElementById('dashboard-modal').hidden && document.querySelector('#dashboard-body').children.length > 0`, 'dashboard');
await b.sleep(700);
await b.shot(`${OUT}/dashboard.png`);
await click('#dashboard-close');
await b.sleep(300);
// 5 dalları karşılaştır
await click('#btn-compare');
await mustWait(`!document.getElementById('compare-modal').hidden && document.querySelector('#compare-result .cmp-headline') !== null`, 'compare');
await b.sleep(600);
await b.shot(`${OUT}/compare.png`);
await click('#compare-close');
await b.sleep(300);
// 6 yayınla & merge kuyruğu (3 sekmeli, Merge Kuyruğu sekmesi)
await click('#btn-queue');
await mustWait(`!document.getElementById('queue-modal').hidden`, 'queue modal');
await click('#queue-tab-merge');
await mustWait(`!!document.querySelector('#queue-candidates .queue-row')`, 'queue rows');
await b.sleep(800);
await b.shot(`${OUT}/kuyruk.png`);
await click('#queue-close');
await b.sleep(300);
// 7 local test stüdyosu
await click('#btn-local-test');
await mustWait(`!document.getElementById('local-test-modal').hidden && document.querySelector('#local-test-body').textContent.trim().length > 0`, 'local test');
await b.sleep(700);
await b.shot(`${OUT}/local-test.png`);
await click('#local-test-close');
await b.sleep(300);
// 8 temizle / prune raporu
await click('#btn-prune-gone');
await mustWait(`!document.getElementById('prune-modal').hidden && document.querySelector('#prune-body').textContent.trim().length > 0`, 'prune');
await b.sleep(600);
await b.shot(`${OUT}/prune.png`);
await click('#prune-close');
await b.sleep(300);
// 9 koruma
await click('#btn-protect-branch');
await mustWait(`document.querySelectorAll('#prot-now .prot-now-row').length > 3`, 'koruma');
await b.sleep(600);
await b.shot(`${OUT}/koruma.png`);
await click('#sec-close');
await b.sleep(300);
// 10 mcp
await click('#btn-mcp-connect');
await mustWait(`!document.getElementById('mcp-connect-modal').hidden`, 'mcp');
await b.sleep(500);
await b.shot(`${OUT}/mcp.png`);
await click('#mcp-close');
await b.sleep(300);
// 11 çakışma stüdyosu
await b.eval(`document.querySelector('.radar-card button[data-act="studio"]')?.click()`);
await mustWait(`!document.getElementById('conflict-studio-modal').hidden`, 'conflict studio');
await b.sleep(900);
await b.shot(`${OUT}/cakisma-studyosu.png`);
await click('#studio-close');
await b.sleep(300);
// 12 release stüdyosu
await click('#btn-release');
await mustWait(`!document.getElementById('release-modal').hidden && !!document.querySelector('#release-body .rel-top-strip')`, 'release');
await b.sleep(700);
await b.shot(`${OUT}/release.png`);
await click('#release-close');
await b.sleep(300);
// 13 birleşmiş PR detayı
await b.eval(`(async()=>{const m=await import('/modules/state.js'); const app=await import('/app.js'); const t=m.state.snapshot.branches.find((x)=>x.state==='merged'); app.selectBranch(t.id);})()`);
await mustWait(`document.querySelectorAll('.merged-file-row').length > 0`, 'merged pr');
await b.sleep(600);
await b.shot(`${OUT}/birlesmis-pr-detay.png`);
await b.eval(`(async()=>{const app=await import('/app.js'); app.selectBranch(null);})()`).catch(()=>{});
// 14 tur
await click('#btn-start-tour');
await b.sleep(700);
await b.shot(`${OUT}/kokpit-turu.png`);
await click('#tour-close-btn');
await b.sleep(300);
// 15 açık tema
await click('#btn-theme');
await b.sleep(700);
await b.shot(`${OUT}/acik-tema.png`);
b.close();
console.log('tamam: 15 ekran görüntüsü');
