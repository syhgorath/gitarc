// Uçtan uca duman testi (yalnızca geliştirme için): gerçek bir Chrome'da ana pencereleri TIKLAYIP açılıp açılmadığına bakar.
// Birim testleri fonksiyonları/sahte DOM'u dener; "Diff penceresi hiç açılmıyordu" gibi sessiz bozulmaları ancak gerçek bir
// tıklama yakalar. Kullanım: node tests/e2e/smoke.mjs <proje-yok-url> <demo-url> <canlı-url>. Çıkış: 0 geçti, 1 kaldı, 77 atlandı.
import { launch } from './cdp.mjs';

const [noneUrl, simUrl, liveUrl, freshUrl] = process.argv.slice(2); // freshUrl isteğe bağlı: hiç commit'i/dalı olmayan taze depo
if (!noneUrl || !simUrl || !liveUrl) { console.error('kullanım: smoke.mjs <none> <sim> <live> [fresh]'); process.exit(2); }

const t00 = Date.now();
const b = await launch();
console.log(`Chrome açıldı (${((Date.now() - t00) / 1000).toFixed(1)}s)`);
if (!b) { console.log('SKIP: Chrome bulunamadı (CHROME_BIN ile verebilirsiniz)'); process.exit(77); }

const failures = [];
// Arayüz dili tarayıcı diline göre açılır (CI: en-US, geliştirici makinesi: tr olabilir). Duman testi her yerde AYNI kipte (EN) koşsun.
const forceEnglish = async (url) => { await b.goto(url); await b.eval(`localStorage.setItem('gitarc_lang','en')`); await b.goto(url); };
const visible = (sel) => `(()=>{const e=document.querySelector(${JSON.stringify(sel)}); if(!e) return false; const r=e.getBoundingClientRect(); const c=getComputedStyle(e); return !e.hidden && c.display!=='none' && c.visibility!=='hidden' && r.width>0 && r.height>0;})()`;
const hidden = (sel) => `(()=>{const e=document.querySelector(${JSON.stringify(sel)}); return !e || e.hidden || getComputedStyle(e).display==='none';})()`;
const click = (sel) => b.eval(`(()=>{const e=document.querySelector(${JSON.stringify(sel)}); if(!e) throw new Error('bulunamadı: ${sel}'); e.click(); return true;})()`);

async function step(name, fn) {
  const t0 = Date.now();
  const took = () => `${((Date.now() - t0) / 1000).toFixed(1)}s`;
  try { await fn(); console.log(`  ok   ${name} (${took()})`); } catch (e) { failures.push(name); console.log(`  FAIL ${name} (${took()}): ${e.message}`); }
}
const expect = async (cond, what, timeout = 12000) => { if (!(await b.waitFor(cond, timeout))) throw new Error(what); };
const noConsoleErrors = () => {
  // Proje bağlama adımı BİLEREK 409 üretir (başka projeyi gösteren sekme taklidi); başka hiçbir 409'a izin yok.
  // Hata Radarı adımı BİLEREK çakışan bir PR'ın merge'ünü reddettirir (409 /api/branch/merge).
  const real = b.errors.filter((e) => !/favicon/i.test(e) && !/status of 409.*\/api\/branch\/delete/.test(e) && !/status of 409.*\/api\/branch\/merge/.test(e));
  if (real.length) throw new Error(`konsol hatası: ${real.slice(0, 2).join(' | ')}`);
};

try {
  console.log('Proje yok (depo bulunamadı):');
  await b.goto(noneUrl);
  await step('karşılama paneli görünür, demo yok', async () => {
    await expect(`document.body.classList.contains('no-project')`, 'gövdede no-project sınıfı yok');
    await expect(visible('#no-project-card'), 'karşılama paneli görünmüyor');
    await expect(hidden('#demo-banner'), 'demo şeridi görünmemeli');
  });
  await step('"Proje Ekle" penceresi açılır', async () => {
    await click('#btn-no-project-add');
    await expect(visible('#add-project-modal'), 'Proje Ekle penceresi açılmadı');
  });
  await step('konsolda hata yok', async () => noConsoleErrors());

  console.log('Demo (-repo sim):');
  await forceEnglish(simUrl);
  await step('DEMO şeridi görünür', async () => {
    await expect(`document.body.classList.contains('demo-mode')`, 'gövdede demo-mode sınıfı yok');
    await expect(visible('#demo-banner'), 'DEMO şeridi görünmüyor');
  });
  await step('tuvalde dallar çizilir', async () => expect(`document.querySelectorAll('#rail-svg .fo-capsule').length > 2`, 'kapsül çizilmedi'));
  // role=img içindekileri ekran okuyuculardan ve yardımcı araçlardan gizler: macOS'ta Chrome tuvali tek resim
  // olarak bildiriyor, 33 düğmenin hiçbiri görünmüyordu. CDP erişilebilirlik ağacı bu gizlemeyi göstermez; kural DOM'da denetlenir.
  await step('tuvaldeki düğmeler yardımcı araçlardan gizlenmez (role=img içinde düğme yok)', async () => {
    await expect(`document.querySelectorAll('#rail-svg button, #rail-svg [role="button"]').length > 2`, 'tuvalde düğme yok');
    const hiddenBtns = await b.eval(`[...document.querySelectorAll('button, a[href], [role="button"]')].filter((e) => e.parentElement?.closest('[role="img"]')).length`);
    if (hiddenBtns) throw new Error(`${hiddenBtns} düğme role=img içinde`);
  });
  await step('dil düğmesi: EN kipinde t()’den geçmeyen Türkçe ipuçları çevrilir, TR’ye dönünce özgün metin geri gelir', async () => {
    const start = await b.eval(`document.documentElement.lang`);
    if (start !== 'en') await click('#btn-lang');
    await expect(`document.getElementById('btn-queue').title.startsWith('Publish &') && document.getElementById('btn-release').title.startsWith('Release Studio')`, 'EN kipinde üst çubuk ipuçları çevrilmedi');
    await expect(`!/[çğıöşüÇĞİÖŞÜ]/.test(document.getElementById('btn-add-project').title)`, 'EN kipinde Türkçe ipucu kaldı');
    await click('#btn-lang');
    await expect(`document.getElementById('btn-release').title.includes('Stüdyosu')`, 'TR’ye dönünce özgün Türkçe ipucu geri gelmedi');
    if (start === 'en') await click('#btn-lang');
  });
  await step('Kokpit Turu açılır, ilerler, kapanır', async () => {
    await click('#btn-start-tour');
    await expect(visible('#tour-card'), 'tur kartı açılmadı');
    await click('#tour-next-btn');
    await expect(`document.getElementById('tour-step-badge').textContent.includes('2')`, 'tur 2. adıma geçmedi');
    await click('#tour-close-btn');
    await expect(hidden('#tour-card'), 'tur kapanmadı');
  });
  await step('MCP penceresi açılır ve kapanır', async () => {
    await click('#btn-mcp-connect');
    await expect(visible('#mcp-connect-modal'), 'MCP penceresi açılmadı');
    await expect(`document.getElementById('mcp-connect-modal').textContent.includes('gitarc_protection_apply') && document.getElementById('mcp-connect-modal').textContent.includes('gitarc_capabilities') && /(Tools|Araçlar) \\(28\\)/.test(document.getElementById('mcp-connect-modal').textContent) && /(OFF by default|varsayılan KAPALI)/.test(document.getElementById('mcp-connect-modal').textContent)`, 'MCP penceresi koruma araçlarını/28 araç sayısını/kapalı grubu göstermiyor');
    // Kapalı araç onay kutuları: varsayılan hiçbiri işaretli değil (env yok); işaretleyince yapılandırmaya env girer, kaldırınca çıkar.
    await expect(`document.querySelectorAll('#mcp-gated input[type=checkbox]').length === 7 && ![...document.querySelectorAll('#mcp-gated input')].some((i) => i.checked) && !document.getElementById('mcp-config-snippet').textContent.includes('"env"')`, 'MCP kapalı araç listesi/varsayılan env yok kuralı bozuk');
    await click('#mcp-gated input[type=checkbox]');
    await expect(`document.getElementById('mcp-config-snippet').textContent.includes('GITARC_MCP_ALLOW_QUEUE_RUN')`, 'işaretlenen aracın env değeri yapılandırmaya girmedi');
    await click('#mcp-gated input[type=checkbox]');
    await expect(`!document.getElementById('mcp-config-snippet').textContent.includes('"env"')`, 'işaret kaldırılınca env yapılandırmadan çıkmadı');
    // Pencere ekrandan uzunsa kart görünüm alanını aşmaz; gövde kendi içinde kayar (daha önce taşıyordu).
    await expect(`(() => { const c = document.querySelector('#mcp-connect-modal .modal-card'); const b = c.querySelector('.modal-body'); const cs = getComputedStyle(c); const r = c.getBoundingClientRect(); return cs.maxHeight !== 'none' && getComputedStyle(b).overflowY === 'auto' && r.top >= 0 && r.bottom <= innerHeight; })()`, 'MCP penceresi ekrana sığmıyor ya da gövdesi kaydırılabilir değil');
    // Sıkışma yan etkisi: yapılandırma kutusu içeriğinin tamamını göstermeli (kayan gövdede minnacık kalıyordu).
    await expect(`(() => { const p = document.getElementById('mcp-config-snippet'); return p.clientHeight >= p.scrollHeight - 2 && p.clientHeight > 100; })()`, 'MCP yapılandırma kutusu sıkışıp küçüldü');
    // Skill'ler: kart gelir; kurulum düğmesi GERÇEKTEN tıklanınca dosya yazılır ve kart "güncel" olur. Yalnızca yol, testin yalıtılmış
    // geçici ev dizinindeyse tıklanır (elle çalıştırılan bir sunucuda geliştiricinin gerçek ~/.claude klasörüne yazmayalım).
    await expect(`document.querySelectorAll('#mcp-skills .skill-card').length >= 1 && !!document.querySelector('#mcp-skills .skill-install') && !!document.querySelector('#mcp-skills .skill-copy')`, 'Skill kartı/düğmeleri görünmüyor');
    if (await b.eval(`document.querySelector('#mcp-skills .skill-path').textContent.includes('TestBrowserSmoke')`)) {
      await expect(`/(not installed|kurulu değil)/.test(document.querySelector('#mcp-skills .chip').textContent) && !document.querySelector('#mcp-skills .skill-install').disabled`, 'kurulmamış skill için kurulum düğmesi etkin olmalı');
      await click('#mcp-skills .skill-install');
      await expect(`/(up to date|güncel)/.test(document.querySelector('#mcp-skills .chip').textContent) && document.querySelector('#mcp-skills .skill-install').disabled`, 'kurulumdan sonra skill "güncel" görünmüyor');
    }
    await click('#mcp-close');
    await expect(hidden('#mcp-connect-modal'), 'MCP penceresi kapanmadı');
  });
  await step('Merge kuyruğu planı penceresi: PR\'lar listelenir, plan hesaplanır, kapanır', async () => {
    await click('#btn-queue');
    await expect(visible('#queue-modal'), 'Kuyruk penceresi açılmadı');
    await expect(`document.querySelectorAll('#queue-candidates .queue-row').length > 0`, 'kuyruğa girecek PR satırları görünmüyor');
    await expect(`document.querySelectorAll('#queue-result .queue-step').length > 0 && !!document.querySelector('#queue-result .queue-summary')`, 'plan adımları/özet görünmüyor');
    // Eski ayrı "Dalı güncelle" düğmesi kalktı: güncelleme yalnızca kuyruğun adımı olarak yapılır
    await expect(`document.querySelectorAll('#queue-result .queue-update-btn').length === 0`, 'ayrı "Dalı güncelle" düğmesi kalkmış olmalı');
    // 3a: kuyruğun sıradaki dalı (çakışan #421): engel gösterilir, uygulama düğmesi YOK; satır içi ⚡ Çöz + 🌿 Dala Geç görünür
    await expect(`document.querySelectorAll('#queue-result .queue-step-btn').length === 1`, 'yalnızca sıradaki (1.) adımda "Sıradaki adımı planla" düğmesi olmalı');
    await expect(`!!document.querySelector('#queue-result .queue-step .queue-act-resolve') && !!document.querySelector('#queue-result .queue-step .queue-act-checkout')`, 'çakışan satırda ⚡ Çöz / 🌿 Dala Geç düğmeleri yok');
    await expect(`!!document.querySelector('#queue-result .queue-act-rerun') && !!document.querySelector('#queue-result .queue-act-ai_prompt')`, 'CI kırık #422 satırında Tekrar Dene / AI İstemi düğmeleri yok');
    await click('#queue-result .queue-step .queue-act-resolve');
    await expect(visible('#conflict-studio-modal'), 'kuyruk satırındaki ⚡ Çöz Çakışma Stüdyosu\'nu açmadı');
    await expect(`!document.querySelector('#studio-queue-badge').hidden && /(Queue|Kuyruk) 1\\//.test(document.querySelector('#studio-queue-badge').textContent) && /(Resolve, Push|Çöz, Pushla)/.test(document.querySelector('#studio-apply').textContent)`, 'kuyruk sıra rozeti veya özyinelemeli uygulama düğmesi görünmedi');
    await click('#studio-close');
    await expect(hidden('#conflict-studio-modal'), 'Çakışma Stüdyosu kapanmadı');
    await click('#queue-result .queue-step-btn');
    await expect(`!!document.querySelector('.queue-stepplan') && /(Queue stops here|Kuyruk burada durur)/.test(document.querySelector('.queue-stepplan').textContent) && !document.querySelector('.queue-step-confirm') && !!document.querySelector('.queue-step-recheck')`, 'engelli adım planı gösterilmedi ya da uygulama düğmesi göründü');
    // #421'i kuyruktan çıkar, #422'nin CI'ını yeşile çevir (demo): sıradaki adım "güncelle", onaylanınca "birleştir"
    await b.eval(`(async () => { const m = await import('/modules/api.js'); await m.apiCall('/api/branch/fix-ci', 'POST', { branchId: 'br-open-422' }); })()`);
    await b.eval(`[...document.querySelectorAll('#queue-candidates .queue-row')].find((r) => r.textContent.includes('#421')).querySelector('input[type=checkbox]').click()`);
    await expect(`!!document.querySelector('#queue-result .queue-step-btn') && document.querySelector('#queue-result .queue-step').textContent.includes('#422')`, '#422 kuyruğun başına geçmedi');
    await click('#queue-result .queue-step-btn');
    await expect(`!!document.querySelector('.queue-stepplan .queue-step-confirm') && /(update branch|dalı güncelle)/i.test(document.querySelector('.queue-stepplan').textContent)`, 'güncelleme adımı planı/onay düğmesi görünmedi');
    await click('.queue-stepplan .queue-step-confirm');
    await expect(`!document.querySelector('.queue-stepplan') && !!document.querySelector('#queue-result .queue-step-btn')`, 'güncellemeden sonra kuyruk yeniden çizilmedi');
    await click('#queue-result .queue-step-btn');
    await expect(`!!document.querySelector('.queue-stepplan .queue-step-confirm') && /(merge|birleştir)/i.test(document.querySelector('.queue-stepplan').textContent)`, 'güncellemeden sonra birleştirme adımı planlanmadı');
    await click('.queue-stepplan .queue-step-confirm');
    await expect(`![...document.querySelectorAll('#queue-candidates .queue-row')].some((r) => r.textContent.includes('#422')) && !document.querySelector('#queue-result').textContent.includes('#422 ')`, 'birleşen #422 kuyruktan kalkmadı');
    // Pencere ekrandan taşmaz: gövde kendi içinde kayar, kapat düğmesi hep erişilebilir
    await expect(`(() => { const c = document.querySelector('#queue-modal .modal-card'); const bd = document.querySelector('#queue-modal .modal-body'); return c.getBoundingClientRect().height <= window.innerHeight - 16 && getComputedStyle(bd).overflowY === 'auto'; })()`, 'kuyruk penceresi ekrandan taşıyor ya da gövdesi kaydırılamıyor');
    await click('#queue-close');
    await expect(hidden('#queue-modal'), 'Kuyruk penceresi kapanmadı');
  });
  await step('CI kontrolü "Detay": GitHub\'a gitmez, uygulama içinde panel açılır ve kapanır', async () => {
    await b.eval(`(async()=>{const m=await import('/modules/state.js'); const app=await import('/app.js'); const t=m.state.snapshot.branches.find((x)=>x.pr&&x.pr.ci); t.pr.ci.checks=[{name:'go (ubuntu)',status:'COMPLETED',conclusion:'SUCCESS',detailsUrl:'https://github.com/o/r/actions/runs/1/job/2'}]; app.selectBranch(t.id);})()`);
    await expect(`document.querySelector('.ci-link-btn[data-check-url]') !== null && document.querySelector('.ci-checks-list a[target="_blank"]') === null`, 'Detay düğmesi yok ya da hâlâ dışarı açılan bağlantı');
    await click('.ci-link-btn[data-check-url]');
    await expect(`(() => { const p = document.querySelector('.ci-check-detail'); return p && !p.hidden && p.textContent.trim().length > 0; })()`, 'Detay paneli açılmadı');
    await expect(`['done', 'error'].includes(document.querySelector('.ci-check-detail').dataset.state)`, 'Detay yüklemesi bitmedi');
    await click('.ci-link-btn[data-check-url]');
    await expect(`document.querySelector('.ci-check-detail').hidden === true`, 'Detay paneli kapanmadı');
    await b.eval(`window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))`); // denetçiyi kapat: sonraki adımlar temiz tuvalle başlasın
  });
  await step('Dal karşılaştırma penceresi: iki dal seçilir, fark gösterilir, kapanır', async () => {
    await click('#btn-compare');
    await expect(visible('#compare-modal'), 'Karşılaştırma penceresi açılmadı');
    await expect(`document.querySelectorAll('#compare-base option').length > 1 && document.getElementById('compare-base').value !== document.getElementById('compare-head').value`, 'karşılaştırma dal listesi/varsayılan çift yok');
    await expect(`document.querySelector('#compare-result .cmp-headline') !== null`, 'karşılaştırma sonucu görünmüyor');
    await click('#compare-swap');
    await expect(`document.querySelector('#compare-result .cmp-headline') !== null`, 'yön değişince sonuç kayboldu');
    await click('#compare-close');
    await expect(hidden('#compare-modal'), 'Karşılaştırma penceresi kapanmadı');
  });
  await step('Release Stüdyosu: TASLAK sürümde "Durdur & Sil" görünür, tıklayınca plan istenir (yayınlanmışta görünmez)', async () => {
    await click('#btn-release');
    await expect(visible('#release-modal'), 'Release penceresi açılmadı');
    await expect(`!!document.getElementById('rel-live-banner-slot')`, 'Release banner yuvası yok');
    await b.eval(`(async()=>{const m=await import('/modules/state.js'); const r=await import('/modules/release.js'); m.state.snapshot.repo.latestRelease={tag:'v9.9.9',state:'DRAFT',ciState:'RUNNING',checks:[],assets:[]}; r.refreshReleaseLiveBanner();})()`);
    await expect(`!!document.getElementById('rel-live-rollback')`, 'taslak sürümde Durdur & Sil düğmesi yok');
    await click('#rel-live-rollback');
    await expect(`(() => { const r = document.getElementById('rel-result'); return r && !r.hidden && r.textContent.trim().length > 0; })()`, 'geri alma planı sonucu görünmedi (simülasyonda engel metni beklenir)');
    await b.eval(`(async()=>{const m=await import('/modules/state.js'); const r=await import('/modules/release.js'); m.state.snapshot.repo.latestRelease={tag:'v0.10.18',state:'PUBLISHED',ciState:'SUCCESS',checks:[],assets:[]}; r.refreshReleaseLiveBanner();})()`);
    await expect(`!document.getElementById('rel-live-rollback')`, 'yayınlanmış sürümde Durdur & Sil görünmemeli');
    await b.eval(`(async()=>{const r=await import('/modules/release.js'); r.closeReleaseModal();})()`);
  });
  await step('Release Stüdyosu: CI\'ı düşmüş TASLAKTA "Yeniden Kes" görünür, tıklayınca geri alma planı istenir (yayınlanmış/yeşil taslakta görünmez)', async () => {
    await click('#btn-release');
    await expect(visible('#release-modal'), 'Release penceresi açılmadı');
    await b.eval(`(async()=>{const m=await import('/modules/state.js'); const r=await import('/modules/release.js'); m.state.snapshot.repo.latestRelease={tag:'v9.9.9-beta.1',state:'DRAFT',ciState:'SUCCESS',checks:[],assets:[]}; r.refreshReleaseLiveBanner();})()`);
    await expect(`!document.getElementById('rel-live-recut')`, 'CI düşmemiş taslakta Yeniden Kes görünmemeli');
    await b.eval(`(async()=>{const m=await import('/modules/state.js'); const r=await import('/modules/release.js'); m.state.snapshot.repo.latestRelease={tag:'v9.9.9-beta.1',state:'DRAFT',ciState:'FAILURE',checks:[],assets:[]}; r.refreshReleaseLiveBanner();})()`);
    await expect(`!!document.getElementById('rel-live-recut')`, 'CI\'ı düşmüş taslakta Yeniden Kes düğmesi yok');
    await click('#rel-live-recut');
    await expect(`(() => { const r = document.getElementById('rel-result'); return r && !r.hidden && r.textContent.trim().length > 0; })()`, 'yeniden kesme planı sonucu görünmedi (simülasyonda engel metni beklenir)');
    await b.eval(`(async()=>{const m=await import('/modules/state.js'); const r=await import('/modules/release.js'); m.state.snapshot.repo.latestRelease={tag:'v0.10.18',state:'PUBLISHED',ciState:'FAILURE',checks:[],assets:[]}; r.refreshReleaseLiveBanner();})()`);
    await expect(`!document.getElementById('rel-live-recut')`, 'yayınlanmış sürümde Yeniden Kes görünmemeli');
    await b.eval(`(async()=>{const r=await import('/modules/release.js'); r.closeReleaseModal();})()`);
  });
  await step('Merge sonrası main CI rozeti: birleşen PR\'ın merge düğümünde çıkar, tıklayınca kart açılır', async () => {
    await expect(`!!document.querySelector('#svg-canvas .svg-mainci-badge, svg .svg-mainci-badge')`, 'birleşme sonrası merge düğümünde main CI rozeti yok');
    await b.realClick('.svg-mainci-badge'); // GERÇEK fare: tuval kaydırma işleyicisi tıklamayı yutmamalı
    await expect(`!!document.querySelector('.mainci-card') && document.querySelector('.mainci-card').textContent.includes('main CI')`, 'rozete tıklayınca main CI kartı açılmadı');
    // main CI kartı da işleri tek tek gösterir ve her işin "Detay"ı uygulama içinde açılır (sunucu iş listesini canlı depoda doldurur; burada elle konur)
    await b.eval(`(async()=>{const m=await import('/modules/state.js'); const ins=await import('/modules/inspector.js'); m.state.snapshot.repo.mainCI.checks=[{name:'go (macos)',status:'QUEUED',conclusion:'',detailsUrl:'https://github.com/o/r/actions/runs/1/job/2'}]; ins.renderInspector({});})()`);
    await expect(`document.querySelector('.mainci-card .ci-link-btn[data-check-url]') !== null`, 'main CI kartında iş satırı için Detay düğmesi yok');
    await click('.mainci-card .ci-link-btn[data-check-url]');
    await expect(`(() => { const p = document.querySelector('.mainci-card .ci-check-detail'); return p && !p.hidden && p.textContent.trim().length > 0; })()`, 'main CI iş Detay paneli açılmadı');
  });
  await step('Çalışan kuyruk koşusu: PR kartında "kuyrukta/işleniyor" rozeti çıkar, durdurunca kalkar', async () => {
    const refresh = `(async () => { const api = await import('/modules/api.js'); const app = await import('/app.js'); app.applySnapshot(await api.apiCall('/api/snapshot')); return true; })()`;
    // #424'ün CI'ı sürüyor: koşu başlar ve bekler (rozet görünür kalır)
    await b.eval(`(async () => { const api = await import('/modules/api.js'); const plan = await api.apiCall('/api/queue/run/plan', 'POST', { branchIds: ['br-open-424'] }); await api.apiCall('/api/queue/run/start', 'POST', { branchIds: ['br-open-424'], confirm: plan.fingerprint }); })()`);
    await b.eval(refresh);
    await expect(`!!document.querySelector('.cap-queue-tag.current') && document.querySelector('.cap-queue-tag.current').textContent.includes('İşleniyor')`, 'çalışan koşudaki PR kartında "İşleniyor" rozeti yok');
    await expect(`!!document.querySelector('.svg-queue-target .svg-queue-target-path') && !!document.querySelector('.svg-queue-landing') && document.querySelector('.svg-queue-target-path').getAttribute('marker-end') === 'url(#queue-arrow)'`, 'işlenen PR için sarı kesik hedef çizgisi/hayalet düğüm yok');
    await b.eval(`(async () => { const api = await import('/modules/api.js'); await api.apiCall('/api/queue/run/stop', 'POST', {}); })()`);
    await b.eval(refresh);
    await expect(`!document.querySelector('.cap-queue-tag')`, 'durdurulan koşudan sonra rozet kalkmalı');
    await expect(`!document.querySelector('.svg-queue-target')`, 'durdurulan koşudan sonra hedef çizgisi kalkmalı');
  });
  await step('Koşu sürerken kuyruk penceresi planı yeniden HESAPLAMAZ; seçim kilitli; durdurunca plan bir kez yenilenir', async () => {
    const planCalls = `performance.getEntriesByType('resource').filter((e) => e.name.includes('/api/queue/plan')).length`;
    // #424'ün CI'ı sürüyor: koşu başlar ve bekler
    await b.eval(`(async () => { const api = await import('/modules/api.js'); const plan = await api.apiCall('/api/queue/run/plan', 'POST', { branchIds: ['br-open-424'] }); await api.apiCall('/api/queue/run/start', 'POST', { branchIds: ['br-open-424'], confirm: plan.fingerprint }); })()`);
    const before = await b.eval(planCalls);
    await click('#btn-queue');
    await expect(visible('#queue-modal'), 'Kuyruk penceresi açılmadı');
    await expect(`!!document.querySelector('.queue-run-note') && !!document.querySelector('.queue-run-stop')`, 'koşu sürerken plan yerine not + Durdur görünmeli');
    await expect(`[...document.querySelectorAll('#queue-candidates input[type=checkbox]')].every((c) => c.disabled)`, 'koşu sürerken PR seçimi kilitli olmalı');
    await b.sleep(800);
    const during = await b.eval(planCalls);
    if (during !== before) throw new Error(`koşu sürerken plan yeniden hesaplandı (${during - before} istek)`);
    await click('.queue-run-stop');
    await expect(`!!document.querySelector('#queue-result .queue-summary') && !document.querySelector('.queue-run-note')`, 'durdurunca plan yeniden gösterilmedi');
    await expect(`[...document.querySelectorAll('#queue-candidates input[type=checkbox]')].every((c) => !c.disabled)`, 'durdurunca PR seçimi açılmalı');
    await expect(`!!document.querySelector('#queue-run .queue-run-resume')`, 'durdurulan koşu kartında "▶ Kuyruğa Devam Et" düğmesi görünmedi');
    await click('#queue-run .queue-run-resume');
    await expect(`!!document.querySelector('#queue-run .queue-run-confirm')`, 'Devam Et tıklandığında kalan PR\'lar için onaylı koşu planı açılmadı');
    await click('#queue-close');
    await expect(hidden('#queue-modal'), 'Kuyruk penceresi kapanmadı');
  });
  await step('Tekil PR "CI bitince merge et": kuyrukla AYNI dil (köşe etiketi + "birleşecek" oku), iptalde kalkar (sunucu 1 PR lık koşusu)', async () => {
    const card = `[...document.querySelectorAll('.fo-capsule')].find((f) => f.textContent.includes('#424') && f.querySelector('[data-act="merge"]'))`;
    // #424'ün CI'ı sürüyor: düğme "CI Bitince Merge Et"
    await expect(`!!(${card}) && !document.querySelector('.cap-queue-tag')`, 'başlangıçta etiket olmamalı ve #424 kartı bulunmalı');
    await b.eval(`${card}.querySelector('[data-act="merge"]').click()`);
    await expect(`!!document.querySelector('.cap-queue-tag.current') && /İşleniyor|Kuyrukta/.test(document.querySelector('.cap-queue-tag.current').textContent)`, 'tekil otomatik merge (sunucu koşusu) kartında köşe etiketi yok', 15000);
    await expect(`!!document.querySelector('.svg-queue-target .svg-queue-target-path') && !!document.querySelector('.svg-queue-landing')`, 'tekil otomatik merge için "birleşecek" oku/hayalet düğüm yok');
    // Niyet satırı KARTIN İÇİNDE olmalı (dikdörtgeni kartın dikdörtgeninin içinde): kartın üst kenarına taşan etiket "arkada kalıyor" gibi görünüyordu.
    await expect(`(()=>{ const t=document.querySelector('.cap-queue-tag'); const c=t?.closest('.cap-card'); if(!t||!c) return false; const a=t.getBoundingClientRect(), b=c.getBoundingClientRect(); return a.left>=b.left-1 && a.right<=b.right+1 && a.top>=b.top-1 && a.bottom<=b.bottom+1; })()`, 'kuyruk niyet satırı kartın dışına taşıyor');
    // Köşe etiketinin zemini OPAK olmalı (yarı saydamsa kartın üst kenarı içinden görünür ve etiket "kartın arkasında" kalır).
    await expect(`(()=>{ const t=document.querySelector('.cap-queue-tag'); if(!t) return false; const c=getComputedStyle(t).backgroundColor; const m=c.match(/rgba?\\(([^)]+)\\)/); if(!m) return false; const p=m[1].split(',').map((x)=>x.trim()); return p.length===3 || Number(p[3])===1; })()`, 'köşe etiketinin arka planı yarı saydam: kartın kenarı içinden görünür');
    // Kesik hedef çizgisi KARTIN ARKASINDA başlamamalı: ilk noktası etiketli kartın dikdörtgeninin dışında olmalı.
    await expect(`(()=>{ const p=document.querySelector('.svg-queue-target-path'); const fo=document.querySelector('.cap-queue-tag')?.closest('.fo-capsule'); if(!p||!fo) return false; const s=p.getPointAtLength(0); const x=+fo.getAttribute('x'), y=+fo.getAttribute('y'), w=+fo.getAttribute('width'), h=+fo.getAttribute('height'); return !(s.x>=x&&s.x<=x+w&&s.y>=y&&s.y<=y+h); })()`, 'sarı kesik hedef çizgisi kartın arkasında başlıyor (ilk noktası kartın içinde)');
    await b.eval(`${card}.querySelector('[data-act="merge"]').click()`); // ikinci tıklama = İptal
    await expect(`!document.querySelector('.cap-queue-tag') && !document.querySelector('.svg-queue-target')`, 'iptal edince etiket ve ok kalkmalı');
  });
  await step('Kuyruğu çalıştır (3b): plan → onay → sunucu sırayla birleştirir → durum "Koşu bitti"', async () => {
    await b.eval(`(async () => { const m = await import('/modules/api.js'); await m.apiCall('/api/branch/fix-ci', 'POST', { branchId: 'br-open-424' }); })()`);
    await click('#btn-queue');
    await expect(visible('#queue-modal'), 'Kuyruk penceresi açılmadı');
    await expect(`!!document.querySelector('#queue-candidates .queue-row')`, 'kuyruk satırları görünmüyor');
    // çakışan #421'i kuyruktan çıkar: koşu yalnızca sorunsuz öneki içerir (ilk sorunda durur)
    await b.eval(`[...document.querySelectorAll('#queue-candidates .queue-row')].find((r) => r.textContent.includes('#421'))?.querySelector('input[type=checkbox]').click()`);
    await expect(`!!document.querySelector('.queue-run-btn') && !document.querySelector('.queue-run-btn').disabled`, '"Kuyruğu çalıştır" düğmesi görünmedi');
    await click('.queue-run-btn');
    await expect(`!!document.querySelector('#queue-run .queue-run-confirm') && /(in order|sırayla işlenecek)/.test(document.querySelector('#queue-run').textContent)`, 'koşu planı/onay düğmesi görünmedi');
    await click('#queue-run .queue-run-confirm');
    await expect(`document.querySelector('#queue-run') && /(Run completed|Run in progress|Koşu bitti|Koşu sürüyor)/i.test(document.querySelector('#queue-run').textContent)`, 'koşu durumu görünmedi');
    await expect(`/(Run completed|Koşu bitti)/i.test(document.querySelector('#queue-run').textContent)`, 'koşu bitmedi ("Koşu bitti" görünmedi)', 20000);
    await expect(`![...document.querySelectorAll('#queue-candidates .queue-row')].some((r) => r.textContent.includes('#424'))`, 'birleşen #424 kuyruktan kalkmadı');
    await click('#queue-close');
    await expect(hidden('#queue-modal'), 'Kuyruk penceresi kapanmadı');
  });
  await step('Son İşlemler sekmesi: tamamlanan işlemleri (başarılı günlük satırları) gösterir, hata göstermez', async () => {
    await click('#dock-tab-actions');
    await expect(`Number(document.getElementById('dock-action-count').textContent) > 0`, 'Son İşlemler sayacı 0: başarılı işlemler görünmüyor');
    await expect(`!!document.querySelector('#dock-actions-stream .dock-log-item.ok') && !document.querySelector('#dock-actions-stream .dock-log-item.danger') && !document.querySelector('#dock-actions-stream').textContent.includes('Henüz tamamlanmış')`, 'Son İşlemler listesi boş ya da hata içeriyor');
    await click('#dock-tab-radar');
  });
  await step('Hata Radarı: reddedilen yazan işlem kart olur, kapatılır, aynı hata yeniden olunca geri gelir', async () => {
    const refresh = `(async () => { const api = await import('/modules/api.js'); const app = await import('/app.js'); app.applySnapshot(await api.apiCall('/api/snapshot')); return true; })()`;
    const failMerge = `(async () => { const api = await import('/modules/api.js'); try { await api.apiCall('/api/branch/merge', 'POST', { branchId: 'br-open-421', strategy: 'merge' }); } catch { /* beklenen ret */ } })()`;
    await click('#dock-tab-radar');
    await b.eval(failMerge);
    await b.eval(refresh);
    await expect(`!!document.querySelector('#radar-list .radar-card.action-failure') && document.querySelector('#radar-list .radar-card.action-failure').textContent.includes('çakışma')`, 'reddedilen merge Hata Radarı kartı olmadı');
    const before = await b.eval(`Number(document.getElementById('dock-radar-count').textContent)`);
    await click('#radar-list .radar-card.action-failure .rc-dismiss');
    await expect(`!document.querySelector('#radar-list .radar-card.action-failure')`, 'kapatılan işlem hatası kartı kalkmadı');
    await expect(`Number(document.getElementById('dock-radar-count').textContent) === ${before - 1}`, 'radar sayacı kapatınca azalmadı');
    await b.eval(failMerge);
    await b.eval(refresh);
    await expect(`!!document.querySelector('#radar-list .radar-card.action-failure')`, 'aynı hata yeniden olunca kart geri gelmedi');
  });
  await step('Sürüm rozeti güncelleme kartını açar; "Yeni sürüm var mı?" denetler; ulaşılamayınca "güncel" DEMEZ', async () => {
    await click('#btn-update-check');
    await expect(visible('#security-update-modal'), 'sürüm rozeti pencereyi açmadı');
    await expect(`/Not checked yet|Henüz denetlenmedi/.test(document.getElementById('sec-update-status').textContent)`, 'denetim yapılmadan "güncel" yazıyor');
    await click('#btn-run-update-check');
    await expect(`document.getElementById('sec-update-status').textContent.includes('Denetlenemedi')`, 'ulaşılamayan sürüm kaynağı "denetlenemedi" demedi');
    await expect(hidden('#btn-apply-update'), 'denetlenemediyse "Güncelle" düğmesi GÖRÜNMEMELİ');
    // Kanal değişince yeni kanal HEMEN denetlenir (eski kanalın durumu yanıltmasın): durum metnini boşaltıp denetimin yeniden yazmasını bekle
    await b.eval(`document.getElementById('sec-update-status').textContent = 'eski-durum'`);
    await click('#sec-channel-beta');
    await expect(`document.getElementById('sec-channel-beta').getAttribute('aria-checked') === 'true'`, 'Beta kanalı seçilmedi');
    await expect(`document.getElementById('sec-update-status').textContent.includes('Denetlenemedi')`, 'kanal değişince yeni kanal denetlenmedi');
    await click('#sec-channel-stable');
    await expect(`document.getElementById('sec-channel-stable').getAttribute('aria-checked') === 'true'`, 'Stable kanalına geri dönülemedi');
    await click('#sec-close');
    await expect(hidden('#security-update-modal'), 'pencere kapanmadı');
  });
  await step('Koruma penceresi: plan görünür, "Temel" uygulanınca depo korumalı olur, pencere kapanır', async () => {
    await click('#btn-protect-branch');
    await expect(visible('#security-update-modal'), 'Koruma penceresi açılmadı');
    await expect(`document.querySelectorAll('#prot-changes li').length > 0`, 'plan satırları görünmüyor');
    await expect(`document.querySelectorAll('#prot-now .prot-now-row').length >= 5`, '"Şu an" kontrol listesi görünmüyor');
    await click('input[name="prot-profile"][value="temel"]');
    // Düğme plan gelene kadar gizlidir: GÖRÜNÜR olmasını beklemek, "Temel" planının geldiğinin kanıtıdır (önceki profilin
    // eski düğmesine tıklayıp yarışa girmeyelim).
    await expect(visible('#btn-enable-protection'), 'Uygula düğmesi görünmedi');
    await expect(`/Apply .*Change|Değişikliği Uygula/.test(document.getElementById('btn-enable-protection').textContent) && !document.getElementById('btn-enable-protection').disabled`, 'Uygula düğmesi açılmadı');
    await click('#btn-enable-protection');
    await expect(`/Protected|Korumalı/.test(document.getElementById('btn-protect-branch').textContent)`, 'uygulama sonrası düğme "Korumalı" olmadı');
    await expect(hidden('#btn-enable-protection'), 'uygulanacak bir şey kalmadı, Uygula düğmesi gizlenmeliydi');
    await click('#sec-close');
    await expect(hidden('#security-update-modal'), 'Koruma penceresi kapanmadı');
  });
  await step('Geride kalan PR: korumada "dal güncel olmalı" açıksa Merge → "Güncelle & Birleştir" (onaylı 1 PR\'lık koşu), plan otomatik açılır', async () => {
    const refresh = `(async () => { const api = await import('/modules/api.js'); const app = await import('/app.js'); app.applySnapshot(await api.apiCall('/api/snapshot')); return true; })()`;
    // Önceki adımlar #422'yi zaten birleştirdi: demo'yu başa al (geride kalan PR'lar geri gelir). "ci" profili dal güncel olmalı kuralını
    // açar; #422'nin CI'ı yeşile döner (kırmızı CI ayrı bir engel).
    await b.eval(`(async () => { const api = await import('/modules/api.js'); await api.apiCall('/api/simulation/reset', 'POST', {}); })()`);
    await b.eval(`(async () => { const api = await import('/modules/api.js'); const plan = await api.apiCall('/api/repo/protection/plan', 'POST', { profile: 'ci', checks: ['test'] }); await api.apiCall('/api/repo/protect', 'POST', { profile: 'ci', checks: ['test'], confirm: plan.fingerprint }); await api.apiCall('/api/branch/fix-ci', 'POST', { branchId: 'br-open-422' }); })()`);
    await b.eval(refresh);
    const card = `[...document.querySelectorAll('.fo-capsule')].find((f) => f.textContent.includes('#422') && f.querySelector('[data-act="merge"]'))`;
    await expect(`!!(${card}) && /Güncelle|Update/.test(${card}.querySelector('[data-act="merge"]').textContent)`, 'geride kalan PR için "Güncelle & Birleştir" düğmesi yok');
    await b.eval(`${card}.querySelector('[data-act="merge"]').click()`);
    await expect(visible('#queue-modal'), 'Güncelle & Birleştir kuyruk penceresini açmadı');
    await expect(`!!document.querySelector('#queue-run .queue-run-confirm') && /(1 PR|1 PR sırayla işlenecek)/.test(document.querySelector('#queue-run').textContent)`, 'yalnızca bu PR için koşu planı/onay düğmesi görünmedi');
    await click('#queue-run .queue-run-confirm');
    await expect(`/(Run completed|Koşu bitti)/i.test(document.querySelector('#queue-run').textContent)`, 'koşu bitmedi', 20000);
    await expect(`![...document.querySelectorAll('.fo-capsule')].some((f) => f.textContent.includes('#422') && f.querySelector('[data-act="merge"]'))`, 'birleşen PR kartta açık kalmamalı');
    await click('#queue-close');
    await expect(hidden('#queue-modal'), 'Kuyruk penceresi kapanmadı');
  });
  await step('Proje bağlama: başka projeyi gösteren sekmenin değiştirici isteği 409 ile REDDEDİLİR', async () => {
    // Gerçek tarayıcıda: sunucudaki etkin projeden farklı bir kimlikle gelen istek işlem yapmamalı ve etkin projeyi bildirmeli.
    await expect(`(async()=>{
      const m = await import('/modules/state.js');
      const r = await fetch('/api/branch/delete', { method: 'POST', credentials: 'same-origin',
        headers: { 'X-Requested-With': 'gitarc', 'Content-Type': 'application/json', 'X-GitArc-Repo': 'baska-bir-proje' },
        body: JSON.stringify({ branchId: 'x' }) });
      const j = await r.json();
      return r.status === 409 && j.code === 'repo_mismatch' && j.activeRepoId === m.state.snapshot.repo.id;
    })()`, 'yanlış proje kimliğiyle gelen istek 409 repo_mismatch ile reddedilmedi');
  });
  await step('Çakışma Stüdyosu radar kartından açılır ve kapanır', async () => {
    await expect(`!!document.querySelector('.radar-card button[data-act="studio"]')`, 'radarda çakışma kartı yok');
    await b.eval(`document.querySelector('.radar-card button[data-act="studio"]').click()`);
    await expect(visible('#conflict-studio-modal'), 'stüdyo açılmadı');
    // Strateji düğmeleri GERÇEKTEN tıklanır (işleyicileri kaybolmuştu; hiç yakalanmamıştı): seçim değişir, önizleme ve rozet güncellenir.
    await click('#studio-strategy-bar [data-strat="theirs"]');
    await expect(`document.querySelector('#studio-strategy-bar .strat-btn.active')?.getAttribute('data-strat') === 'theirs' && document.getElementById('studio-mode-badge').textContent.includes('Theirs')`, '"Sadece bu dalın kodu" düğmesi seçimi değiştirmedi');
    await click('#studio-strategy-bar [data-strat="ours"]');
    await expect(`document.querySelector('#studio-strategy-bar .strat-btn.active')?.getAttribute('data-strat') === 'ours'`, '"Main\'deki kod" düğmesi seçimi değiştirmedi');
    // DOSYA BAŞINA strateji: seçim yalnızca açık dosyayı etkiler; diğer dosya varsayılanında kalır; sekmelerde etiketler görünür.
    const tabStrats = () => b.eval(`[...document.querySelectorAll('#studio-file-tabs .studio-file-tab')].map((t) => t.querySelector('.studio-tab-strat')?.textContent || '')`);
    await expect(`document.querySelectorAll('#studio-file-tabs .studio-file-tab').length >= 2 && document.querySelectorAll('#studio-file-tabs .studio-tab-strat').length >= 2`, 'çok dosyalı çakışmada sekmelerde strateji etiketi yok');
    await click('#studio-strategy-bar [data-strat="theirs"]'); // 1. dosya → dal
    await b.eval(`document.querySelectorAll('#studio-file-tabs .studio-file-tab')[1].click()`);
    await expect(`document.querySelector('#studio-strategy-bar .strat-btn.active')?.getAttribute('data-strat') !== 'theirs'`, '1. dosyadaki seçim 2. dosyaya SIZDI (seçim dosya başına olmalı)');
    await b.eval(`document.querySelectorAll('#studio-file-tabs .studio-file-tab')[0].click()`);
    await expect(`document.querySelector('#studio-strategy-bar .strat-btn.active')?.getAttribute('data-strat') === 'theirs'`, '1. dosyaya dönünce seçim korunmadı');
    const labels = await tabStrats();
    if (!/^🚀 (branch|dal)$/.test(labels[0]) || labels[1] === labels[0]) throw new Error(`sekme etiketleri dosya başına olmalı: ${JSON.stringify(labels)}`);
    // "Tüm dosyalara uygula": etkin dosyanın stratejisi herkese yayılır
    await click('#studio-strat-all');
    await expect(`new Set([...document.querySelectorAll('#studio-file-tabs .studio-tab-strat')].map((x) => x.textContent)).size === 1`, '"Tüm dosyalara uygula" etiketleri eşitlemedi');
    // Elle yazınca YALNIZCA o dosyanın stratejisi "özel"e döner (yoksa yazılanlar uygulanmazdı)
    await b.eval(`(() => { const t = document.getElementById('studio-right-preview'); t.value = t.value + '\\n// elle'; t.dispatchEvent(new Event('input', { bubbles: true })); })()`);
    await expect(`document.querySelector('#studio-strategy-bar .strat-btn.active')?.getAttribute('data-strat') === 'custom'`, 'önizlemeye yazınca strateji "özel"e dönmedi');
    await expect(`(() => { const l = [...document.querySelectorAll('#studio-file-tabs .studio-tab-strat')].map((x) => x.textContent); return /^🤖 (custom|özel)$/.test(l[0]) && !/^🤖 (custom|özel)$/.test(l[1]); })()`, 'elle yazma yalnızca açık dosyayı "özel" yapmalı');
    await click('#studio-close');
    await expect(hidden('#conflict-studio-modal'), 'stüdyo kapanmadı');
  });
  await step('Toplu Yayınla (① Publish sekmesi): aday dallar listelenir, plan hesaplanır, tek tıkla yayınlanır, sonuç adım adım gösterilir', async () => {
    await click('#btn-queue');
    await expect(visible('#queue-modal'), 'Yayınla & Kuyruk penceresi açılmadı');
    await click('#queue-tab-publish');
    await expect(visible('#queue-pane-publish'), '① Publish sekmesi açılmadı');
    await expect(`document.querySelectorAll('#publish-body .publish-row').length >= 2 && !!document.querySelector('#publish-body .publish-go') && !document.querySelector('#publish-body .publish-go').disabled`, 'aday dallar ya da etkin "Yayınla" düğmesi yok');
    await expect(`document.querySelector('input[name="publish-mode"][value="serial"]')?.checked === true && document.querySelectorAll('input[name="publish-mode"]').length === 3`, 'yayın kip seçenekleri eksik ya da varsayılan serial değil');
    await click('input[name="publish-mode"][value="pr_only"]');
    // bir dalı çıkarınca plan yeniden hesaplanır (düğme metni dal sayısını söyler)
    await expect(`/2 (branch|dal)/i.test(document.querySelector('#publish-body .publish-go').textContent)`, 'düğme metni 2 dalı söylemiyor');
    await b.eval(`document.querySelector('#publish-body .publish-row input[type=checkbox]').click()`);
    await expect(`/1 (branch|dal)/i.test(document.querySelector('#publish-body .publish-go')?.textContent || '')`, 'dal çıkarılınca plan yenilenmedi');
    await b.eval(`document.querySelector('#publish-body .publish-row input[type=checkbox]').click()`);
    await expect(`/2 (branch|dal)/i.test(document.querySelector('#publish-body .publish-go')?.textContent || '')`, 'dal geri eklenince plan yenilenmedi');
    await click('#publish-body .publish-go');
    await expect(`!!document.querySelector('#publish-body .publish-result.ok') && document.querySelectorAll('#publish-body .publish-result .layer-line').length >= 2`, 'yayın sonucu (adım adım) görünmedi');
    await expect(`/(Published|Yayınlandı)/i.test(document.querySelector('#publish-body .publish-result').textContent)`, 'sonuç "Yayınlandı" demiyor');
    await click('#queue-close');
    await expect(hidden('#queue-modal'), 'Yayınla & Kuyruk penceresi kapanmadı');
  });
  await step('konsolda hata yok', async () => noConsoleErrors());

  console.log('Canlı depo (birleşmiş dal):');
  await b.goto(liveUrl);
  await step('gerçek depo canlı kipte açılır, demo şeridi yok', async () => {
    await expect(`(async()=>{const m=await import('/modules/state.js'); return m.state.snapshot?.repo?.mode==='live';})()`, 'canlı kipte açılmadı');
    await expect(hidden('#demo-banner'), 'canlı depoda demo şeridi görünmemeli');
  });
  await step('üst çubukta "Şu an" çipi görünür ve gerçek dalı (main) gösterir', async () => {
    await expect(`(() => { const c = document.getElementById('head-chip'); return !!c && !c.hidden && c.textContent.includes('main') && c.classList.contains('on-default'); })()`, 'üst çubuk dal çipi yok ya da yanlış dalı gösteriyor');
  });
  await step('birleşmiş dalı seçince "Değişen Dosyalar" satırları yüklenir', async () => {
    await b.eval(`(async()=>{const m=await import('/modules/state.js'); const app=await import('/app.js'); const t=m.state.snapshot.branches.find((x)=>x.state==='merged'); app.selectBranch(t.id);})()`);
    await expect(`document.querySelectorAll('.merged-file-row').length > 0`, 'dosya satırı yüklenmedi');
  });
  await step('dosya satırına tıklayınca Diff penceresi AÇILIR ve +/- satırları görünür', async () => {
    await click('.merged-file-row');
    await expect(visible('#diff-viewer-modal'), 'Diff penceresi açılmadı');
    await expect(`document.querySelectorAll('#diff-viewer-container .diff-file-card').length > 0 && document.querySelectorAll('#diff-viewer-container .diff-add').length > 0`, 'diff içeriği (eklenen satırlar) yok');
  });
  await step('Diff penceresi kapanır', async () => {
    await click('#diff-modal-close');
    await expect(hidden('#diff-viewer-modal'), 'Diff penceresi kapanmadı');
  });
  await step('"Diff Gör" düğmesi de pencereyi açar', async () => {
    await click('#act-branch-diff, #studio-act-diff');
    await expect(visible('#diff-viewer-modal'), '"Diff Gör" pencereyi açmadı');
    await click('#diff-modal-close');
  });
  await step('konsolda hata yok', async () => noConsoleErrors());
  if (freshUrl) {
    console.log('Taze depo (hiç commit/dal yok):');
    await b.goto(freshUrl);
    await step('taze depo çökmeden açılır: canlı depo, proje-yok paneli yok, kapsül yok, konsolda hata yok', async () => {
      await expect(`!document.body.classList.contains('no-project')`, 'taze depo "proje yok" sayıldı');
      await expect(`!!document.querySelector('#rail-svg') && document.querySelectorAll('#rail-svg .fo-capsule').length === 0`, 'taze depoda tuval çizilmedi ya da olmayan kapsül var');
      await expect(`document.getElementById('kpi-pills').children.length > 0`, 'KPI şeridi boş: arayüz yüklenmedi');
      await expect(hidden('#demo-banner'), 'taze depoda demo şeridi görünmemeli');
      noConsoleErrors();
    });
  }
} finally {
  b.close();
}

console.log(`\nToplam ${((Date.now() - t00) / 1000).toFixed(1)}s`);
if (failures.length) { console.log(`${failures.length} adım KALDI: ${failures.join(' · ')}`); process.exit(1); }
console.log('Hepsi geçti.');
process.exit(0); // Chrome süreci kapanırken beklemeyelim
