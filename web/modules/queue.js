// web/modules/queue.js - Merge kuyruğu penceresi: PR'ları seç, sırala, planı gör (salt okunur); sıradaki adımı (güncelle / birleştir) onayla.
// Plan sunucuda (internal/gitengine/queue.go) hesaplanır; burada yalnızca gösterilir. PR başlıkları/dal adları/dosya yolları
// güvenilmeyen metindir: yalnızca textContent / DOM API ile yazılır.
import { state, el } from './state.js';
import { apiCall } from './api.js';
import { showToast, runWithBtnBusy } from './utils.js';
import { t, getLang } from './i18n.js';
import { loadPublishTab } from './publish.js';
import { loadFastMergeTab, resetFastMergeState } from './fast-merge.js';
import { openConflictStudio } from './conflict-studio.js';
import { buildCIFailurePrompt } from './dock.js';

const view = { order: [], included: new Set(), seq: 0, stepSeq: 0, onApply: null, activeTab: 'merge', lastPlan: null };

/** Toplu yayınlanabilir yerel dalların tahmini sayısı (sekme rozeti ve varsayılan sekme seçimi için saf yardımcı). */
export function publishCandidatesCount(snap) {
  return (snap?.branches || []).filter((b) => {
    if (b.state !== 'open' || b.historyOnly || b.longLived || b.isLongLived || b.prunable || b.hasLocal === false || b.id === 'local-spine-unpushed' || b.id === 'local-wip-working-tree') return false;
    const hasPR = Boolean(b.pr && b.pr.number > 0);
    if (!hasPR) return (b.aheadMain || 0) > 0;
    return (b.unpushedCommits || 0) > 0;
  }).length;
}

/** Pencere açılırken hangi sekmenin öne geleceği (saf karar): aktif koşu veya açık PR varsa ② Merge Queue; yoksa ve yayınlanacak yerel dal varsa ① Publish. */
export function defaultQueueTab(snap, opts = {}) {
  if (opts.tab === 'publish' || opts.tab === 'merge' || opts.tab === 'fast') return opts.tab;
  if (opts.only || opts.autoPlan || snap?.repo?.queueRun?.status === 'running') return 'merge';
  if (queueCandidates(snap).length > 0) return 'merge';
  if (publishCandidatesCount(snap) > 0) return 'publish';
  return 'merge';
}

/** Canlı ama GitHub-dışı (yerel bare / self-hosted) depo mu? (`prs` adımı atlanmışsa). */
export function isNonGitHubLive(snap) {
  return snap?.repo?.mode === 'live' && (snap?.repo?.syncSteps || []).some((s) => s.id === 'prs' && s.state === 'skipped');
}

const DEFAULT_QUEUE_FETCH_LIMIT = 20;
const DEFAULT_QUEUE_BATCH_SIZE = 20;
const QUEUE_FETCH_LIMITS = [20, 30, 50, 100];
const QUEUE_BATCH_SIZES = [10, 20, 30, 50, 100];

/** Proje başına açık PR / dal çekme limiti (varsayılan 20). */
export function queueFetchLimitOf(snap) {
  const v = Number(snap?.repo?.queueFetchLimit || 0);
  return QUEUE_FETCH_LIMITS.includes(v) ? v : DEFAULT_QUEUE_FETCH_LIMIT;
}

/** Proje başına kuyruk parti boyutu (varsayılan 20, her zaman fetchLimit <=). */
export function queueBatchSizeOf(snap) {
  const fl = queueFetchLimitOf(snap);
  const v = Number(snap?.repo?.queueBatchSize || 0);
  const bs = QUEUE_BATCH_SIZES.includes(v) ? v : DEFAULT_QUEUE_BATCH_SIZE;
  return Math.min(bs, fl);
}

/** Kuyruğa girebilecek TÜM dallar (parti boyutu ile kesilmemiş): önce açık PR'lar; yoksa GitHub-dışı canlı depoda açık uzak/öndeki dallar. */
export function queueCandidatesAll(snap) {
  const branches = snap?.branches || [];
  const prs = branches
    .filter((b) => b.state === 'open' && !b.historyOnly && b.pr && b.pr.number > 0)
    .sort((a, b) => a.pr.number - b.pr.number);
  if (prs.length > 0 || !isNonGitHubLive(snap)) return prs;
  return branches
    .filter((b) => (
      b.state === 'open'
      && !b.historyOnly
      && !b.longLived
      && !b.isLongLived
      && !b.prunable
      && b.id !== 'local-wip-working-tree'
      && b.id !== 'local-spine-unpushed'
      && (b.hasRemote || (b.aheadMain || 0) > 0)
    ))
    .sort((a, b) => (a.name || '').localeCompare(b.name || ''));
}

/** Kuyruğun bu partisine (proje başına queueBatchSize, varsayılan 20) girecek dallar. */
export function queueCandidates(snap) {
  return queueCandidatesAll(snap).slice(0, queueBatchSizeOf(snap));
}

/** Parti / pencere / toplam kuyruk özeti (saf model): sekme rozeti ("20/32/232", "20/32" veya "4") ve sonraki parti bilgisi. */
export function queueBatchSummary(snap) {
  const windowTotal = queueCandidatesAll(snap).length;
  const batch = Math.min(windowTotal, queueBatchSizeOf(snap));
  const remoteTotal = isNonGitHubLive(snap) ? (snap?.repo?.totalRemoteBranches || 0) : 0;
  const total = Math.max(windowTotal, remoteTotal);
  let tabBadge = String(batch);
  if (total > windowTotal && windowTotal > batch) {
    tabBadge = `${batch}/${windowTotal}/${total}`;
  } else if (total > batch) {
    tabBadge = `${batch}/${total}`;
  }
  return {
    batch,
    windowTotal,
    total,
    hasMore: total > batch,
    tabBadge,
  };
}

/** Rozet sayısının (örn. "50/89/185" veya "20/45") insan tarafından okunabilir kısa açıklaması (saf model). */
export function queueBatchExplainText(snap) {
  const s = queueBatchSummary(snap);
  if (!s.hasMore) return '';
  const fl = queueFetchLimitOf(snap);
  const en = getLang() === 'en';
  if (s.total > s.windowTotal && s.windowTotal > s.batch) {
    return en
      ? `Badge (${s.tabBadge}): ${s.batch} planned in this batch · ${s.windowTotal} eligible in the ${fl}-item window · ${s.total} total open on remote`
      : `Rozet (${s.tabBadge}): ${s.batch} bu partide planlanan · ${s.windowTotal} çekilen (${fl}) penceredeki uygun dal · ${s.total} uzaktaki toplam açık dal`;
  }
  return en
    ? `Badge (${s.tabBadge}): ${s.batch} planned in this batch · ${s.total} total eligible`
    : `Rozet (${s.tabBadge}): ${s.batch} bu partide planlanan · ${s.total} toplam uygun dal`;
}

/** Birleşen/kapanan PR'ları sıradan ve seçimden çıkarır (aksi hâlde plan isteği artık açık olmayan dalı sorar ve 400 döner). */
export function pruneQueueView(order, included, snap) {
  const open = new Set(queueCandidates(snap).map((b) => b.id));
  return { order: order.filter((id) => open.has(id)), included: new Set([...included].filter((id) => open.has(id))) };
}

/** CI durumunun satırı ve tonu (saf). CANCELLED = GitHub işi iptal etti (çoğu kez runner bulunamadı): test hatası DEĞİL → kırmızı değil, uyarı tonu.
 *  Bilinmeyen/yeni bir değer güvenle düz metin olarak gösterilir (hata vermez). */
export function ciLineModel(ci) {
  const v = String(ci || '').toUpperCase();
  if (!v) return { text: 'CI: bilinmiyor (yeşil varsayılmaz)', tone: '' };
  if (v === 'CANCELLED') return { text: 'CI: iptal edildi (test hatası değil; çoğu kez GitHub runner kapasitesi)', tone: 'warn' };
  return { text: `CI: ${ci}`, tone: v === 'FAILURE' ? 'danger' : '' };
}

/** Adımın görünümü: durum rozeti metni/tonu ve ayrıntı satırları (saf model, testlenebilir). */
export function queueStepModel(it) {
  const status = it.status === 'clean'
    ? { text: t('queue.clean'), tone: 'ok' }
    : it.status === 'conflict'
      ? { text: t('queue.conflict'), tone: 'warn' }
      : { text: t('queue.unknown'), tone: '' };
  const details = [];
  if (it.status !== 'clean' && it.reason) details.push(it.reason);
  if (it.conflictFiles?.length) details.push(`Çakışan dosyalar: ${it.conflictFiles.join(', ')}`);
  if (it.unpushedCommits > 0) details.push(`⚠ Yerelde ${it.unpushedCommits} commit pushlanmamış: bu plan GitHub'daki PR ucunu simüle eder (yereldeki çözüm/commit'ler planda yok). Önce pushlayın.`);
  if (it.afterBlocker) details.push('Kuyruk daha önce durduğu için bu dal engel aşılana kadar bekler.');
  if (it.behind > 0) details.push(`main'in ${it.behind} commit gerisinde`);
  const ciLine = ciLineModel(it.ci);
  details.push(ciLine.text);
  if (it.review) details.push(`İnceleme: ${it.review}`);
  return { status, details, ciLine: ciLine.text, ciTone: ciLine.tone };
}

/** Kuyruk planı satırındaki bağlamsal aksiyonlar (saf model, testlenebilir):
 *  - Çakışma (`conflict`): ⚡ Çöz + 🌿 Dala Geç (-team modunda gizli)
 *  - CI kırık (`FAILURE`): ↻ Tekrar Dene + 🤖 AI İstemi + 🌿 Dala Geç (-team modunda gizli)
 *  - CI iptal (`CANCELLED`, test hatası değil): yalnızca ↻ Tekrar Dene
 *  - Temiz / geride: ek satır içi buton yok (kuyruk sırayla işler). */
export function queueItemActions(it, opts = {}) {
  if (!it) return [];
  const teamMode = Boolean(opts.teamMode);
  const isConflict = it.status === 'conflict';
  const isCIFailed = String(it.ci || '').toUpperCase() === 'FAILURE';
  const isCICancelled = String(it.ci || '').toUpperCase() === 'CANCELLED';
  const actions = [];
  if (isConflict) {
    actions.push({ kind: 'resolve', label: t('queue.act.resolve'), tone: 'warn' });
  }
  if (isCIFailed) {
    actions.push({ kind: 'rerun', label: t('queue.act.rerun'), tone: 'ghost' });
    actions.push({ kind: 'ai_prompt', label: t('queue.act.aiPrompt'), tone: 'ghost' });
  }
  if (isCICancelled) {
    // İptal edilen iş test hatası değildir: çözüm yeniden koşturmak (AI istemi / dala geçmek gerekmez).
    actions.push({ kind: 'rerun', label: t('queue.act.rerun'), tone: 'ghost' });
  }
  if ((isConflict || isCIFailed) && !teamMode) {
    actions.push({ kind: 'checkout', label: t('queue.act.checkout'), tone: 'ghost' });
  }
  return actions;
}

/** Kuyruk planından hedef çakışan dal için özyinelemeli Çakışma Stüdyosu bağlamı (saf model):
 *  - priorBranchIds: hedef daldan önce gelen ve temiz birleşen dallar (virtualBase = main + priors)
 *  - conflictIndex / conflictTotal / hasNext: kuyruktaki çakışma ilerleme göstergesi. */
export function buildQueueStudioContext(plan, targetBranchId) {
  const items = plan?.items || [];
  const targetIdx = items.findIndex((x) => x.branchId === targetBranchId || x.branch === targetBranchId);
  const priorBranchIds = [];
  if (targetIdx > 0) {
    for (let i = 0; i < targetIdx; i += 1) {
      if (items[i].status === 'clean' && items[i].branchId) {
        priorBranchIds.push(items[i].branchId);
      }
    }
  }
  const conflicts = items.filter((x) => x.status === 'conflict');
  const cIdx = conflicts.findIndex((x) => x.branchId === targetBranchId || x.branch === targetBranchId);
  return {
    targetBranchId,
    priorBranchIds,
    conflictIndex: cIdx >= 0 ? cIdx : 0,
    conflictTotal: conflicts.length,
    hasNext: conflicts.length > 1,
  };
}
/** Durmuş / engellenmiş / kesilmiş bir koşudan geriye kalan (hâlâ açık) PR dallarının sıralı ID listesi (saf model). */
export function resumableBranchIds(runObj, snap) {
  if (!runObj || !['blocked', 'timeout', 'interrupted', 'stopped'].includes(runObj.status)) return [];
  const items = runObj.items || [];
  const merged = Math.max(0, Math.min(runObj.merged || 0, items.length));
  const remaining = items.slice(merged);
  if (!remaining.length) return [];
  const cands = queueCandidates(snap);
  const byId = new Set(cands.map((b) => b.id));
  const byName = new Map(cands.map((b) => [b.name, b.id]));
  const out = [];
  remaining.forEach((it) => {
    if (it.branchId && byId.has(it.branchId)) out.push(it.branchId);
    else if (it.branch && byName.has(it.branch)) out.push(byName.get(it.branch));
  });
  return out;
}

/** Kuyruk adımı planının görünümü (saf model): başlık, satırlar, uygulanabilir mi ve onay düğmesi metni. */
export function stepPlanModel(plan) {
  const lines = [];
  if (plan.reason) lines.push(plan.reason);
  lines.push(plan.ci && plan.ci !== 'UNKNOWN' ? ciLineModel(plan.ci).text : 'CI: bilinmiyor (yeşil varsayılmaz)');
  if (plan.review) lines.push(`İnceleme: ${plan.review}`);
  const refLabel = plan.pr > 0 ? `#${plan.pr}` : (plan.branch || '');
  if (plan.action === 'merge') lines.push(plan.pr > 0
    ? `PR #${plan.pr} merge commit ile main'e birleştirilir; dal ucu (${(plan.headSha || '').slice(0, 7)}) değişmişse GitHub reddeder. Koruma atlatılmaz.`
    : `${refLabel} izole worktree içinde merge commit ile ana dala birleştirilir (${(plan.headSha || '').slice(0, 7)}).`);
  if (plan.action === 'update') lines.push("Ana dal dalın içine merge edilir ve UZAK PR dalına push edilir (CI yeniden başlar). Birleştirme bir sonraki adımdır.");
  (plan.notes || []).forEach((n) => lines.push(n));
  const en = getLang() === 'en';
  const title = en
    ? ({ update: '↻ Next step: update branch', merge: '✓ Next step: merge', wait: '⏳ Wait for now', blocked: '⛔ Queue stops here' }[plan.action] || 'Next step')
    : ({ update: '↻ Sıradaki adım: dalı güncelle', merge: '✓ Sıradaki adım: birleştir', wait: '⏳ Şimdilik bekle', blocked: '⛔ Kuyruk burada durur' }[plan.action] || 'Sıradaki adım');
  const confirmText = en
    ? (plan.action === 'merge' ? `Confirm: merge ${refLabel}` : 'Confirm: update branch & push')
    : (plan.action === 'merge' ? `Onayla: ${refLabel} birleştir` : 'Onayla: dalı güncelle ve push et');
  return { title, lines, canApply: (plan.action === 'update' || plan.action === 'merge') && Boolean(plan.fingerprint), confirmText };
}

/** Otomatik koşu planının görünümü (saf model): satırlar, başlatılabilir mi ve onay düğmesi metni. */
export function runPlanModel(plan) {
  const lines = [];
  (plan.items || []).forEach((it) => lines.push(`${it.position}. ${it.pr > 0 ? `#${it.pr} ` : ''}${it.branch}`));
  if (!plan.startable && plan.reason) lines.push(`Başlatılamaz: ${plan.reason}`);
  (plan.excluded || []).forEach((it) => lines.push(`✗ koşuya girmez: ${it.pr > 0 ? `#${it.pr} ` : ''}${it.branch}`));
  (plan.notes || []).forEach((n) => lines.push(n));
  const en = getLang() === 'en';
  const n = (plan.items || []).length;
  return {
    title: plan.startable
      ? (en ? `▶ ${n} PR(s) will be processed in order` : `▶ ${n} PR sırayla işlenecek`)
      : (en ? '⛔ Cannot start run' : '⛔ Koşu başlatılamaz'),
    lines,
    canStart: Boolean(plan.startable && plan.fingerprint),
    confirmText: en ? `Confirm: update & merge ${n} PR(s) in order` : `Onayla: ${n} PR'ı sırayla güncelle ve birleştir`,
  };
}

const RUN_TONES = { running: 'warn', completed: 'ok', stopped: '', blocked: 'warn', timeout: 'warn', interrupted: 'warn' };
const RUN_TITLES = {
  running: '⏳ Koşu sürüyor', completed: '✓ Son koşu bitti', stopped: '■ Son koşu durduruldu',
  blocked: '⛔ Son koşu ilk sorunda durdu', timeout: '⏱ Son koşu zaman aşımında durdu', interrupted: '⚠ Son koşu yarım kaldı',
};

/** Kısa satır için başlığın simgesiz, "Son " öneksiz hâli: "⛔ Son koşu ilk sorunda durdu" → "Koşu ilk sorunda durdu". */
function compactLabel(title) {
  const t = title.replace(/^\S+\s+(Son\s+)?/, '');
  return t.charAt(0).toUpperCase() + t.slice(1);
}

/** Koşu durumunun görünümü (saf model). `lines` düz metin özeti, `steps` PR başına adım durumu, `events` zaman çizelgesi. */
export function runStatusModel(run) {
  if (!run) return null;
  const items = run.items || [];
  const total = items.length;
  const merged = Math.min(run.merged || 0, total);
  const lines = [];
  if (run.status === 'running' && total) {
    const idx = Math.min(run.current || 0, total - 1);
    const cur = items[idx];
    lines.push(`İşlenen: ${idx + 1}/${total} · #${cur.pr} ${cur.branch} · ${run.merged || 0} birleşti`);
  } else {
    lines.push(`${run.merged || 0}/${total} PR birleştirildi`);
  }
  if (run.stopReason) lines.push(run.stopReason);
  const events = (run.events || []).slice(-60).map((e) => ({ time: (e.time || '').slice(11, 19), kind: e.kind || 'info', message: e.message || '', branch: e.branch || '' }));
  events.slice(-8).forEach((e) => lines.push(`${e.time} ${e.message}`.trim()));

  // Adım görünümü: sıra sıralı ilerlediği için ilk `merged` PR bitmiştir, `merged`. PR şu anki/duran PR'dır.
  const status = run.status;
  const steps = items.map((it, i) => {
    let st = 'waiting';
    if (i < merged) st = 'done';
    else if (i === merged && status === 'running') st = 'current';
    else if (i === merged && (status === 'blocked' || status === 'timeout')) st = 'failed';
    else if (i === merged && (status === 'stopped' || status === 'interrupted')) st = 'stopped';
    return { label: `${it.pr > 0 ? `#${it.pr} ` : ''}${it.branch}`, branch: it.branch, state: st };
  });
  // Şu anki PR'ın aşaması: son olayına bakılır
  let phase = '';
  if (status === 'running' && steps[merged]) {
    const last = [...events].reverse().find((e) => e.branch === steps[merged].branch && e.kind !== 'info');
    phase = !last ? 'planlanıyor' : (last.kind === 'update' || last.kind === 'wait') ? 'CI bekleniyor' : 'planlanıyor';
  }
  const lastEv = events[events.length - 1];
  return {
    title: RUN_TITLES[status] || status,
    tone: RUN_TONES[status] ?? '',
    status,
    running: status === 'running',
    counter: `${run.merged || 0}/${total}`,
    lines,
    steps,
    phase,
    events,
    stopReason: run.stopReason || '',
    compactLine: `Son koşu: ${compactLabel(RUN_TITLES[status] || status)} · ${run.merged || 0}/${total} PR${lastEv && lastEv.time ? ` · ${lastEv.time}` : ''}`,
    resumable: ['blocked', 'timeout', 'interrupted', 'stopped'].includes(status),
    // Biten koşu bir GEÇMİŞ kaydıdır: yukarıdaki plan sonradan değişmiş olabilir. Saat ve ipucuyla çelişki gibi görünmesi önlenir.
    when: status === 'running' ? '' : (run.finishedAt || '').slice(11, 19),
    hint: ['blocked', 'timeout', 'interrupted'].includes(status) ? 'Bu bir önceki koşunun kaydıdır. Sorunu giderdiyseniz planı yeniden hesaplayın; plan temizse koşuyu yeniden başlatın.' : '',
  };
}

/** Plan başlığı: kuyruğun nerede durduğunu tek cümlede söyler. */
export function queueSummaryText(plan) {
  if (!plan || !plan.items?.length) return t('queue.summaryEmpty');
  if (plan.stopsAt === 0) return getLang() === 'en'
    ? `✓ All ${plan.items.length} branch(es) merge cleanly in order.`
    : `✓ ${plan.items.length} dalın tamamı sırayla temiz birleşir.`;
  return getLang() === 'en'
    ? `${plan.mergeable} branch(es) merge cleanly; queue stops at #${plan.stopsAt}.`
    : `${plan.mergeable} dal sorunsuz birleşir; kuyruk ${plan.stopsAt}. sırada durur.`;
}

function appendText(parent, tag, text, cls) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  n.textContent = text;
  parent.appendChild(n);
  return n;
}

/** Açık PR listesi sınıra dayandıysa kuyruk penceresinde uyarı metni (yoksa ""): fazlası burada görünmeyebilir, sessizce eksik kalmasın. */
export function openPRsTruncationNote(snap) {
  const lim = queueFetchLimitOf(snap);
  return snap?.repo?.openPRsTruncated
    ? `Not: GitHub'dan yalnızca ilk ${lim} açık PR okunuyor; daha fazla açık PR varsa burada görünmeyebilir. Birleşenler kuyruktan kalkınca kalanlar listelenir.`
    : '';
}

function renderQueueLimitsBar(box) {
  const snap = state.snapshot;
  const fl = queueFetchLimitOf(snap);
  const bs = queueBatchSizeOf(snap);
  const bar = document.createElement('div');
  bar.className = 'queue-limits-bar';

  const mkSelect = (labelText, options, current, disableGt, onChange) => {
    const lbl = document.createElement('label');
    lbl.className = 'queue-limits-field';
    appendText(lbl, 'span', labelText, 'queue-limits-lbl');
    const sel = document.createElement('select');
    sel.className = 'select-control sm mono';
    sel.disabled = run.active;
    options.forEach((n) => {
      const opt = document.createElement('option');
      opt.value = String(n);
      opt.textContent = String(n);
      if (n === current) opt.selected = true;
      if (disableGt && n > disableGt) opt.disabled = true;
      sel.appendChild(opt);
    });
    sel.addEventListener('change', () => onChange(Number(sel.value)));
    lbl.appendChild(sel);
    return lbl;
  };

  const applyLimits = async (nextFetch, nextBatch) => {
    const clampedBatch = Math.min(nextBatch, nextFetch);
    try {
      const nextSnap = state.offlineMode && window.LocalFallbackEngine?.setQueueLimits
        ? window.LocalFallbackEngine.setQueueLimits(nextFetch, clampedBatch)
        : await apiCall('/api/queue/limits', 'POST', { fetchLimit: nextFetch, batchSize: clampedBatch });
      if (view.onApply && nextSnap) view.onApply(nextSnap);
      else state.snapshot = nextSnap;
      updateQueueTabCounts();
      const list = queueCandidates(state.snapshot);
      view.order = list.map((b) => b.id);
      view.included = new Set(view.order);
      renderCandidates();
      refreshQueuePlan();
      showToast(t('queue.limits.saved').replace('{f}', String(nextFetch)).replace('{b}', String(clampedBatch)), 'ok');
    } catch (err) {
      showToast(err?.message || String(err), 'danger');
      renderCandidates();
    }
  };

  bar.appendChild(mkSelect(t('queue.limits.fetch'), QUEUE_FETCH_LIMITS, fl, 0, (val) => applyLimits(val, bs)));
  bar.appendChild(mkSelect(t('queue.limits.batch'), QUEUE_BATCH_SIZES, bs, fl, (val) => applyLimits(fl, val)));
  if (view.order.length > 0) {
    const allSelected = view.included.size >= view.order.length;
    const toggleAll = document.createElement('button');
    toggleAll.type = 'button';
    toggleAll.className = 'btn ghost sm queue-toggle-all';
    toggleAll.disabled = run.active;
    toggleAll.textContent = allSelected ? t('queue.selectNone') : t('queue.selectAll');
    toggleAll.addEventListener('click', () => {
      if (allSelected) view.included.clear();
      else view.included = new Set(view.order);
      renderCandidates();
      refreshQueuePlan();
    });
    bar.appendChild(toggleAll);
  }
  if (fl >= 50) {
    appendText(bar, 'span', t('queue.limits.slowHint'), 'queue-limits-hint');
  }
  box.appendChild(bar);
  const explain = queueBatchExplainText(snap);
  if (explain) appendText(box, 'div', explain, 'queue-limits-explain');
}

function renderCandidates() {
  const box = el.queueCandidates;
  if (!box) return;
  box.textContent = '';
  renderQueueLimitsBar(box);
  const byId = Object.fromEntries(queueCandidates(state.snapshot).map((b) => [b.id, b]));
  const truncNote = openPRsTruncationNote(state.snapshot);
  if (truncNote) appendText(box, 'div', truncNote, 'prot-note');
  if (!view.order.length) {
    appendText(box, 'div', t('modal.queue.empty'), 'prot-note');
    return;
  }
  view.order.forEach((id, idx) => {
    const b = byId[id];
    if (!b) return;
    const row = document.createElement('div');
    row.className = 'queue-row';
    const cb = document.createElement('input');
    cb.type = 'checkbox';
    cb.checked = view.included.has(id);
    cb.disabled = run.active; // koşu sürerken sıra/seçim değişmez (koşu başladığı plana göre ilerler)
    cb.setAttribute('aria-label', `${b.name} kuyrukta`);
    cb.addEventListener('change', () => { if (cb.checked) view.included.add(id); else view.included.delete(id); refreshQueuePlan(); });
    row.appendChild(cb);
    appendText(row, 'span', b.pr?.number > 0 ? `#${b.pr.number}` : '🌿', 'queue-pr');
    const main = document.createElement('div');
    main.className = 'queue-row-main';
    appendText(main, 'span', b.name, 'queue-branch mono');
    if (b.pr?.title || b.summary) appendText(main, 'span', b.pr?.title || b.summary || '', 'queue-title');
    row.appendChild(main);
    const arrows = document.createElement('div');
    arrows.className = 'queue-row-arrows';
    const mk = (label, delta, disabled) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'btn ghost sm queue-arrow-btn';
      btn.textContent = label;
      btn.disabled = disabled;
      btn.addEventListener('click', () => {
        const j = idx + delta;
        [view.order[idx], view.order[j]] = [view.order[j], view.order[idx]];
        renderCandidates();
        refreshQueuePlan();
      });
      arrows.appendChild(btn);
    };
    mk('▲', -1, run.active || idx === 0);
    mk('▼', 1, run.active || idx === view.order.length - 1);
    row.appendChild(arrows);
    box.appendChild(row);
  });
}

function renderPlan(plan, errorText) {
  view.lastPlan = errorText ? null : (plan || null);
  const box = el.queueResult;
  if (!box) return;
  box.textContent = '';
  if (errorText) {
    appendText(box, 'div', errorText, 'prot-note');
    return;
  }
  const resHead = document.createElement('div');
  resHead.className = 'queue-result-head';
  appendText(resHead, 'div', queueSummaryText(plan), `queue-summary ${plan.stopsAt === 0 && plan.items.length ? 'ok' : 'warn'}`);
  if (plan.mergeable > 0) {
    const runBtn = document.createElement('button');
    runBtn.type = 'button';
    runBtn.className = 'btn emerald sm queue-run-btn';
    runBtn.textContent = t('modal.queue.runBtn');
    runBtn.disabled = Boolean(run.active);
    runBtn.addEventListener('click', () => showRunPlan());
    resHead.appendChild(runBtn);
  }
  box.appendChild(resHead);
  plan.items.forEach((it) => {
    const m = queueStepModel(it);
    const step = document.createElement('div');
    step.className = `queue-step${it.afterBlocker ? ' after-blocker' : ''}`;
    const head = document.createElement('div');
    head.className = 'queue-step-head';
    appendText(head, 'span', `${it.position}.`, 'queue-pos');
    appendText(head, 'span', it.pr > 0 ? `#${it.pr} ${it.branch}` : it.branch, 'queue-branch mono');
    appendText(head, 'span', m.status.text, `chip ${m.status.tone}`.trim());
    step.appendChild(head);
    const metaItems = [];
    const noteItems = [];
    m.details.forEach((d) => {
      if (d === m.ciLine || d.startsWith('İnceleme:') || d.startsWith('Review:')) metaItems.push(d);
      else noteItems.push(d);
    });
    if (metaItems.length) {
      const metaRow = document.createElement('div');
      metaRow.className = 'queue-step-meta';
      metaItems.forEach((d) => {
        const cls = d === m.ciLine && m.ciTone ? `queue-meta-tag ${m.ciTone}` : 'queue-meta-tag';
        appendText(metaRow, 'span', d, cls);
      });
      step.appendChild(metaRow);
    }
    noteItems.forEach((d) => appendText(step, 'div', d, 'queue-detail'));
    const rowActs = queueItemActions(it, { teamMode: Boolean(state.snapshot?.repo?.teamMode) });
    const hasStepBtn = it.position === 1 && (it.pr > 0 || isNonGitHubLive(state.snapshot));
    if (hasStepBtn || rowActs.length) {
      const actBar = document.createElement('div');
      actBar.className = 'queue-step-actions';
      if (hasStepBtn) {
        const stepBtn = document.createElement('button');
        stepBtn.type = 'button';
        stepBtn.className = 'btn ghost sm queue-step-btn';
        stepBtn.textContent = t('modal.queue.stepBtn');
        stepBtn.addEventListener('click', () => showStepPlan(it, step));
        actBar.appendChild(stepBtn);
      }
      rowActs.forEach((act) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = `btn ${act.tone} sm queue-act-btn queue-act-${act.kind}`;
        btn.textContent = act.label;
        btn.dataset.queueAct = act.kind;
        btn.dataset.branchId = it.branchId || '';
        btn.addEventListener('click', () => handleQueueItemAction(act.kind, it, btn));
        actBar.appendChild(btn);
      });
      step.appendChild(actBar);
    }
    box.appendChild(step);
  });
  (plan.notes || []).forEach((n) => appendText(box, 'div', n, 'prot-note'));
}

async function openQueueConflictStudio(branchId, visited = new Set()) {
  visited.add(branchId);
  const ctx = buildQueueStudioContext(view.lastPlan, branchId);
  await openConflictStudio(branchId, {
    ...ctx,
    onResolved: async (snap) => {
      if (view.onApply && snap) view.onApply(snap);
      await refreshQueuePlan();
      const nextConflict = (view.lastPlan?.items || []).find((x) => x.status === 'conflict' && !visited.has(x.branchId));
      if (nextConflict) {
        await openQueueConflictStudio(nextConflict.branchId, visited);
      } else if (view.lastPlan && view.lastPlan.stopsAt === 0 && view.lastPlan.items?.length > 0) {
        showToast('✓ Kuyruktaki tüm çakışmalar çözüldü; ▶ Kuyruğu çalıştır ile birleştirebilirsiniz', 'ok');
      }
    },
  });
}

async function handleQueueItemAction(kind, it, btn) {
  const branchObj = (state.snapshot?.branches || []).find((b) => b.id === it.branchId || b.name === it.branch) || null;
  if (kind === 'resolve') {
    await openQueueConflictStudio(it.branchId);
    return;
  }
  if (kind === 'checkout') {
    await runWithBtnBusy(btn, '⏳ ...', async () => {
      try {
        const snap = state.offlineMode && window.LocalFallbackEngine
          ? window.LocalFallbackEngine.checkoutBranch(it.branchId)
          : await apiCall('/api/branch/checkout', 'POST', { branchId: it.branchId });
        if (view.onApply && snap) view.onApply(snap);
        showToast(`✓ '${it.branch}' dalına geçildi`, 'ok');
      } catch (err) {
        showToast(err.message || String(err), 'danger');
      }
    });
    return;
  }
  if (kind === 'rerun') {
    await runWithBtnBusy(btn, '⏳ ...', async () => {
      try {
        const url = branchObj?.pr?.ci?.url || '';
        const snap = state.offlineMode && window.LocalFallbackEngine
          ? window.LocalFallbackEngine.rerunFailedCI(it.branchId)
          : await apiCall('/api/ci/rerun', 'POST', { url, branchId: it.branchId });
        if (view.onApply && snap) view.onApply(snap);
        showToast(t('radar.toast.ciRerunning'), 'ok');
        refreshQueuePlan();
      } catch (err) {
        showToast(`CI yeniden tetiklenemedi: ${err.message || err}`, 'danger');
      }
    });
    return;
  }
  if (kind === 'ai_prompt') {
    const prompt = buildCIFailurePrompt(
      { kind: 'ci_failure', branchId: it.branchId, branchName: it.branch, url: branchObj?.pr?.ci?.url || '' },
      branchObj,
      state.snapshot?.repo,
    );
    try {
      await navigator.clipboard.writeText(prompt);
      showToast(t('radar.toast.aiPromptCopied'), 'ok');
    } catch {
      showToast('Pano izni verilemedi', 'warn');
    }
  }
}

async function stepPlanCall(branchId) {
  if (state.offlineMode && window.LocalFallbackEngine) return window.LocalFallbackEngine.queueStepPlan(branchId);
  return apiCall('/api/queue/step/plan', 'POST', { branchId });
}

async function stepApplyCall(branchId, confirm) {
  if (state.offlineMode && window.LocalFallbackEngine) return window.LocalFallbackEngine.queueStep(branchId, confirm);
  return apiCall('/api/queue/step', 'POST', { branchId, confirm });
}

/** Kuyruğun sıradaki dalı için TEK adımı (güncelle / birleştir) planlar; "Onayla" yalnızca gösterilen planın parmak iziyle uygular. */
async function showStepPlan(it, step) {
  const my = ++view.stepSeq;
  step.querySelector('.queue-stepplan')?.remove();
  const panel = document.createElement('div');
  panel.className = 'queue-update queue-stepplan';
  step.appendChild(panel);
  appendText(panel, 'div', '⏳ Adım planı hesaplanıyor (GitHub CI durumu okunuyor)...', 'prot-note');
  try {
    const plan = await stepPlanCall(it.branchId);
    if (my !== view.stepSeq) return;
    const m = stepPlanModel(plan);
    panel.textContent = '';
    appendText(panel, 'div', m.title, 'queue-update-title');
    m.lines.forEach((l) => appendText(panel, 'div', l, 'queue-detail'));
    if (m.canApply) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'btn warn sm queue-step-confirm';
      btn.textContent = m.confirmText;
      btn.addEventListener('click', () => runWithBtnBusy(btn, plan.action === 'merge' ? 'Birleştiriliyor...' : 'Güncelleniyor...', async () => {
        try {
          const snap = await stepApplyCall(it.branchId, plan.fingerprint);
          if (view.onApply) view.onApply(snap);
          showToast(plan.action === 'merge' ? `✓ ${plan.pr > 0 ? `#${plan.pr} ` : ''}${it.branch} birleştirildi` : `↻ ${it.branch} güncellendi`, 'ok');
        } catch (err) {
          showToast(err.message, 'danger');
        }
        refreshQueuePlan();
      }));
      panel.appendChild(btn);
    } else {
      const again = document.createElement('button');
      again.type = 'button';
      again.className = 'btn ghost sm queue-step-recheck';
      again.textContent = '↻ Yeniden kontrol et';
      again.addEventListener('click', () => showStepPlan(it, step));
      panel.appendChild(again);
    }
  } catch (err) {
    if (my !== view.stepSeq) return;
    panel.textContent = '';
    appendText(panel, 'div', err.message || String(err), 'prot-note');
  }
}

const run = { timer: null, panel: null, active: false, seq: 0, planSeq: 0, dismissed: new Set(), expanded: new Set(), shownId: '' };

function ensureRunPanel() {
  if (run.panel && run.panel.isConnected) return run.panel;
  const p = document.createElement('div');
  p.className = 'queue-run';
  p.id = 'queue-run';
  const grid = el.queueResult?.closest('.queue-merge-grid');
  if (grid && grid.parentNode) grid.parentNode.insertBefore(p, grid);
  else el.queueResult?.parentNode?.insertBefore(p, el.queueResult);
  run.panel = p;
  return p;
}

function selectedIds() { return view.order.filter((id) => view.included.has(id)); }

async function runPlanCall(ids) {
  if (state.offlineMode && window.LocalFallbackEngine) return window.LocalFallbackEngine.queueRunPlan(ids);
  return apiCall('/api/queue/run/plan', 'POST', { branchIds: ids });
}
async function runStartCall(ids, confirm) {
  if (state.offlineMode && window.LocalFallbackEngine) return window.LocalFallbackEngine.queueRun(ids, confirm);
  return apiCall('/api/queue/run/start', 'POST', { branchIds: ids, confirm });
}
async function runStopCall() {
  if (state.offlineMode && window.LocalFallbackEngine) return window.LocalFallbackEngine.queueRunStop();
  return apiCall('/api/queue/run/stop', 'POST', {});
}
async function runStatusCall() {
  if (state.offlineMode && window.LocalFallbackEngine) return window.LocalFallbackEngine.queueRunStatus();
  return apiCall('/api/queue/run/status', 'GET');
}

function stopRunPolling() {
  if (run.timer) clearInterval(run.timer);
  run.timer = null;
}

const EVENT_ICONS = { update: '↻', merge: '✓', wait: '⏳', stop: '■', info: '•' };
const STEP_MARKS = { done: '✓', current: '⏳', waiting: '○', failed: '✗', stopped: '■' };

/** Koşu durumunu çizer. Biten koşu (yeni oturumda) tek satıra iner; dikkat isteyen durumlar tam gösterilir. */
function renderRun(runObj, opts = {}) {
  const panel = ensureRunPanel();
  const m = runStatusModel(runObj);
  // Poll her 3 sn yeniden çizer: günlüğün kaydırma konumunu koru (altındaysa altta kal).
  const oldLog = panel.querySelector('.queue-run-log');
  const atBottom = !oldLog || oldLog.scrollTop + oldLog.clientHeight >= oldLog.scrollHeight - 8;
  const oldTop = oldLog ? oldLog.scrollTop : 0;
  panel.textContent = '';
  if (!m || run.dismissed.has(runObj.id)) { const was = run.active; run.active = false; if (was) renderCandidates(); return; }
  const wasActive = run.active;
  run.active = m.running;
  run.shownId = runObj.id;
  if (wasActive !== run.active) renderCandidates();

  if (opts.compact && m.status === 'completed' && !run.expanded.has(runObj.id)) {
    const row = document.createElement('div');
    row.className = 'queue-run-compact';
    appendText(row, 'span', `✓ ${m.compactLine}`, 'queue-run-compact-text');
    const more = document.createElement('button');
    more.type = 'button';
    more.className = 'btn ghost sm';
    more.textContent = 'ayrıntı';
    more.addEventListener('click', () => { run.expanded.add(runObj.id); renderRun(runObj, opts); });
    const x = document.createElement('button');
    x.type = 'button';
    x.className = 'btn ghost sm queue-run-dismiss';
    x.textContent = '×';
    x.setAttribute('aria-label', 'Son koşu bilgisini gizle');
    x.addEventListener('click', () => { run.dismissed.add(runObj.id); renderRun(runObj, opts); });
    row.append(more, x);
    panel.appendChild(row);
    return;
  }

  const card = document.createElement('div');
  card.className = `queue-run-card ${m.tone}`.trim();
  const head = document.createElement('div');
  head.className = 'queue-run-head';
  appendText(head, 'span', m.when ? `${m.title} · ${m.when}` : m.title, 'queue-update-title');
  appendText(head, 'span', m.counter, `chip ${m.tone}`.trim());
  card.appendChild(head);

  // Adımlar: PR başına belirgin kutucuk (✓ bitti · ⏳ şimdi · ○ sırada · ✗ burada durdu)
  const steps = document.createElement('div');
  steps.className = 'queue-run-steps';
  m.steps.forEach((st) => {
    const pill = document.createElement('span');
    pill.className = `queue-run-step ${st.state}`;
    appendText(pill, 'span', STEP_MARKS[st.state] || '○', 'queue-run-mark');
    appendText(pill, 'span', st.label, 'queue-run-label');
    if (st.state === 'current' && m.phase) appendText(pill, 'span', m.phase, 'queue-run-phase');
    steps.appendChild(pill);
  });
  card.appendChild(steps);
  if (m.stopReason) appendText(card, 'div', m.stopReason, 'queue-run-reason');
  if (m.hint) appendText(card, 'div', m.hint, 'layer-line queue-run-hint');

  // Olay günlüğü: kendi içinde kaydırılır (modalı büyütmez)
  const log = document.createElement('div');
  log.className = 'queue-run-log';
  log.setAttribute('role', 'log');
  m.events.forEach((e) => {
    const row = document.createElement('div');
    row.className = `queue-run-ev ${e.kind}`;
    appendText(row, 'span', e.time, 'queue-run-time');
    appendText(row, 'span', EVENT_ICONS[e.kind] || '•', 'queue-run-icon');
    appendText(row, 'span', e.message, 'queue-run-msg');
    log.appendChild(row);
  });
  card.appendChild(log);
  log.scrollTop = atBottom ? log.scrollHeight : oldTop;

  const actions = document.createElement('div');
  actions.className = 'queue-run-actions';
  if (m.running) {
    const stop = document.createElement('button');
    stop.type = 'button';
    stop.className = 'btn danger sm queue-run-stop';
    stop.textContent = '■ Durdur';
    stop.addEventListener('click', () => runWithBtnBusy(stop, 'Durduruluyor...', async () => {
      try { renderRun(await runStopCall()); await finishRunUI(); } catch (err) { showToast(err.message, 'danger'); }
    }));
    actions.appendChild(stop);
  } else {
    const remainingIds = m.resumable ? resumableBranchIds(runObj, state.snapshot) : [];
    if (remainingIds.length > 0) {
      const resume = document.createElement('button');
      resume.type = 'button';
      resume.className = 'btn emerald sm queue-run-resume';
      resume.textContent = `${t('queue.resumeBtn')} (${remainingIds.length})`;
      resume.addEventListener('click', () => {
        // Kalan sırayı koruyarak seçim listesini hizala ve taze parmak iziyle koşu planı aç.
        const remSet = new Set(remainingIds);
        const others = view.order.filter((id) => !remSet.has(id));
        view.order = [...remainingIds, ...others];
        view.included = new Set(remainingIds);
        renderCandidates();
        showRunPlan(remainingIds);
      });
      actions.appendChild(resume);
    }
    const rem = m.status === 'completed' ? queueBatchSummary(state.snapshot) : { batch: 0, total: 0, tabBadge: '' };
    if (rem.total > 0) {
      const nextBtn = document.createElement('button');
      nextBtn.type = 'button';
      nextBtn.className = 'btn emerald sm queue-run-next-batch';
      nextBtn.textContent = `${t('queue.nextBatchBtn')} (${rem.tabBadge})`;
      nextBtn.addEventListener('click', async () => {
        run.dismissed.add(runObj.id);
        const nextCands = queueCandidates(state.snapshot);
        view.order = nextCands.map((b) => b.id);
        view.included = new Set(view.order);
        updateQueueTabCounts();
        renderCandidates();
        renderRun(null);
        await refreshQueuePlan();
        if (view.lastPlan && view.lastPlan.mergeable > 0) showRunPlan();
      });
      actions.appendChild(nextBtn);
    }
    const hide = document.createElement('button');
    hide.type = 'button';
    hide.className = 'btn ghost sm queue-run-dismiss';
    hide.textContent = 'Gizle';
    hide.addEventListener('click', () => { run.dismissed.add(runObj.id); renderRun(runObj, opts); });
    actions.appendChild(hide);
  }
  card.appendChild(actions);
  panel.appendChild(card);
}

/** Koşu bitti/durdu: anlık görüntüyü tazele ve kuyruk planını BİR kez yeniden hesapla (koşu sürerken plan yenilenmez). */
async function finishRunUI() {
  try {
    const snap = state.offlineMode && window.LocalFallbackEngine
      ? window.LocalFallbackEngine.snapshot()
      : await apiCall('/api/snapshot');
    if (view.onApply && snap) view.onApply(snap);
  } catch { /* çevrimdışı */ }
  updateQueueTabCounts();
  refreshQueuePlan();
}

async function pollRun() {
  const my = ++run.seq;
  try {
    const r = await runStatusCall();
    if (my !== run.seq) return;
    renderRun(r);
    if (r && r.status !== 'running') {
      stopRunPolling();
      await finishRunUI();
    }
  } catch { /* geçici hata: sonraki turda yeniden denenir */ }
}

function startRunPolling() {
  stopRunPolling();
  run.timer = setInterval(pollRun, 3000);
}

/** Koşu planını gösterir; "Onayla" yalnızca gösterilen planın parmak iziyle başlatır. */
async function showRunPlan(overrideIds = null) {
  const my = ++run.planSeq;
  const panel = ensureRunPanel();
  const ids = Array.isArray(overrideIds) ? overrideIds : selectedIds();
  panel.textContent = '';
  appendText(panel, 'div', '⏳ Koşu planı hesaplanıyor...', 'prot-note');
  try {
    const plan = await runPlanCall(ids);
    if (my !== run.planSeq) return;
    const m = runPlanModel(plan);
    panel.textContent = '';
    const card = document.createElement('div');
    card.className = `queue-run-plan-card ${m.canStart ? 'warn' : ''}`.trim();

    const planHead = document.createElement('div');
    planHead.className = 'queue-run-plan-head';
    appendText(planHead, 'div', m.title, 'queue-update-title');
    const actRow = document.createElement('div');
    actRow.className = 'queue-run-actions';
    if (m.canStart) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'btn warn sm queue-run-confirm';
      btn.textContent = m.confirmText;
      btn.addEventListener('click', () => runWithBtnBusy(btn, 'Koşu başlatılıyor...', async () => {
        try {
          const started = await runStartCall(ids, plan.fingerprint);
          renderRun(started);
          if (started && started.status === 'running') { startRunPolling(); refreshQueuePlan(); } else await finishRunUI();
          showToast('▶ Kuyruk koşusu başladı; ilk sorunda durur', 'ok');
        } catch (err) {
          showToast(err.message, 'danger');
        }
      }));
      actRow.appendChild(btn);
    }
    const cancelBtn = document.createElement('button');
    cancelBtn.type = 'button';
    cancelBtn.className = 'btn ghost sm';
    cancelBtn.textContent = t('common.cancel');
    cancelBtn.addEventListener('click', () => { panel.textContent = ''; });
    actRow.appendChild(cancelBtn);
    planHead.appendChild(actRow);
    card.appendChild(planHead);

    if ((plan.items || []).length || (plan.excluded || []).length) {
      const pills = document.createElement('div');
      pills.className = 'queue-run-steps';
      (plan.items || []).forEach((it) => {
        const pill = document.createElement('span');
        pill.className = 'queue-run-step waiting';
        appendText(pill, 'span', `${it.position}.`, 'queue-run-mark');
        appendText(pill, 'span', `${it.pr > 0 ? `#${it.pr} ` : ''}${it.branch}`, 'queue-run-label');
        pills.appendChild(pill);
      });
      (plan.excluded || []).forEach((it) => {
        const pill = document.createElement('span');
        pill.className = 'queue-run-step failed';
        appendText(pill, 'span', '✗', 'queue-run-mark');
        appendText(pill, 'span', `${it.pr > 0 ? `#${it.pr} ` : ''}${it.branch}`, 'queue-run-label');
        pills.appendChild(pill);
      });
      card.appendChild(pills);
    }

    if (!plan.startable && plan.reason) {
      appendText(card, 'div', plan.reason, 'queue-run-reason');
    }

    appendText(card, 'div', t('queue.disclaimer'), 'queue-detail queue-disclaimer');

    if ((plan.notes || []).length) {
      const det = document.createElement('details');
      det.className = 'queue-run-notes-details';
      appendText(det, 'summary', t('queue.runRules'), 'queue-run-notes-summary');
      const body = document.createElement('div');
      body.className = 'queue-run-notes-body';
      plan.notes.forEach((n) => appendText(body, 'div', n, 'queue-detail'));
      det.appendChild(body);
      card.appendChild(det);
    }

    panel.appendChild(card);
    if (typeof card.scrollIntoView === 'function') card.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    card.querySelector('.queue-run-confirm')?.focus?.();
  } catch (err) {
    if (my !== run.planSeq) return;
    panel.textContent = '';
    appendText(panel, 'div', err.message || String(err), 'prot-note');
  }
}

/** Pencere açılınca: sürmekte olan (ya da yeni biten/yarım kalan) bir koşu varsa gösterir ve izler. */
async function restoreRun() {
  try {
    const r = await runStatusCall();
    if (!r) { renderRun(null); return; }
    const recent = r.finishedAt ? (Date.now() - Date.parse(r.finishedAt)) < 30 * 60 * 1000 : true;
    if (r.status === 'running' || recent) renderRun(r, { compact: true }); else renderRun(null);
    if (r.status === 'running') startRunPolling();
  } catch { /* koşu bilgisi yok */ }
}

async function planCall(ids) {
  if (state.offlineMode && window.LocalFallbackEngine) return window.LocalFallbackEngine.queuePlan(ids);
  return apiCall('/api/queue/plan', 'POST', { branchIds: ids });
}

/** Seçili dalların planını sunucudan ister ve çizer. Eski yanıt (hızlı tıklama) yenisini ezmez. */
/** Koşu sürerken plan alanında yalnızca kısa bir not (eski/bayat plan gösterilmez). */
function renderRunNote() {
  const box = el.queueResult;
  if (!box) return;
  box.textContent = '';
  appendText(box, 'div', 'Koşu sürüyor: PR\'lar sırayla işleniyor. Kuyruk planı koşu bitince ya da durdurulunca yenilenir.', 'prot-note queue-run-note');
}

/** Tekil "CI Bitince Merge Et": 1 PR'lık sunucu koşusu planlayıp başlatır (yenilemede kaybolmaz, geride kalanı günceller).
 *  Kullanıcının tıklaması onaydır; parmak izi planın o anki ucuna bağlıdır. Başlatılamazsa nedenini döndürür. */
export async function startSingleMergeRun(branchId) {
  const plan = await runPlanCall([branchId]);
  if (!plan || !plan.startable || !plan.fingerprint) return { started: false, reason: plan?.reason || 'koşu başlatılamıyor' };
  const started = await runStartCall([branchId], plan.fingerprint);
  return { started: true, run: started };
}
export async function stopMergeRun() { return runStopCall(); }

export async function refreshQueuePlan() {
  const my = ++view.seq;
  const pruned = pruneQueueView(view.order, view.included, state.snapshot);
  view.order = pruned.order;
  view.included = pruned.included;
  renderCandidates();
  // Koşu sürerken plan HESAPLANMAZ: her birleşmeden sonra kuyruğu yeniden simüle etmek gereksiz ve yavaştı ("Plan
  // hesaplanıyor…" altta takılı görünüyordu). Koşu bitince/durunca bir kez yenilenir (finishRunUI).
  if (run.active) { renderRunNote(); return; }
  const ids = view.order.filter((id) => view.included.has(id));
  if (!ids.length) {
    renderPlan({ items: [], stopsAt: 0, notes: [] });
    return;
  }
  if (el.queueResult) { el.queueResult.textContent = ''; appendText(el.queueResult, 'div', t('modal.queue.calculating'), 'prot-note'); }
  try {
    const plan = await planCall(ids);
    if (my === view.seq) renderPlan(plan);
  } catch (err) {
    if (my === view.seq) renderPlan(null, err.message || String(err));
  }
}

function updateQueueTabCounts() {
  if (el.queueTabPublishCount) el.queueTabPublishCount.textContent = String(publishCandidatesCount(state.snapshot));
  if (el.queueTabMergeCount) {
    const s = queueBatchSummary(state.snapshot);
    el.queueTabMergeCount.textContent = s.tabBadge;
    el.queueTabMergeCount.title = queueBatchExplainText(state.snapshot);
  }
  if (el.queueTabFastCount) {
    const openPRCount = (state.snapshot?.branches || []).filter((b) => b.state === 'open' && !b.historyOnly && b.pr && b.pr.number > 0).length;
    el.queueTabFastCount.textContent = String(openPRCount);
  }
}

export function switchQueueTab(tab) {
  const next = tab === 'publish' || tab === 'fast' ? tab : 'merge';
  view.activeTab = next;
  const isPub = next === 'publish';
  const isMerge = next === 'merge';
  const isFast = next === 'fast';
  if (el.queueTabPublish) {
    el.queueTabPublish.classList.toggle('active', isPub);
    el.queueTabPublish.setAttribute('aria-selected', String(isPub));
  }
  if (el.queueTabMerge) {
    el.queueTabMerge.classList.toggle('active', isMerge);
    el.queueTabMerge.setAttribute('aria-selected', String(isMerge));
  }
  if (el.queueTabFast) {
    el.queueTabFast.classList.toggle('active', isFast);
    el.queueTabFast.setAttribute('aria-selected', String(isFast));
  }
  if (el.queuePanePublish) el.queuePanePublish.hidden = !isPub;
  if (el.queuePaneMerge) el.queuePaneMerge.hidden = !isMerge;
  if (el.queuePaneFast) el.queuePaneFast.hidden = !isFast;
  updateQueueTabCounts();
  if (isPub) {
    loadPublishTab(view.onApply, { onSwitchToMerge: () => switchQueueTab('merge') });
  } else if (isFast) {
    loadFastMergeTab(view.onApply);
  } else {
    const cands = queueCandidates(state.snapshot);
    view.order = cands.map((b) => b.id);
    if (!view.included.size) view.included = new Set(view.order);
    renderCandidates();
    restoreRun().then(() => refreshQueuePlan());
  }
}

/** opts.only: yalnızca bu PR kuyruğa girer (örn. kartın "Güncelle & Birleştir" düğmesi: 1 PR'lık koşu); opts.autoPlan: pencere açılınca
 *  koşu planını doğrudan göster (kullanıcı yalnızca onaylar). Süren bir koşu varsa plan gösterilmez. */
export function openQueueModal(onApplySnapshot = null, opts = {}) {
  view.onApply = onApplySnapshot;
  const cands = queueCandidates(state.snapshot);
  view.order = cands.map((b) => b.id);
  view.included = new Set(opts.only && view.order.includes(opts.only) ? [opts.only] : view.order);
  if (el.queueModal) el.queueModal.hidden = false;
  const tab = defaultQueueTab(state.snapshot, opts);
  updateQueueTabCounts();
  if (tab === 'publish' || tab === 'fast') {
    switchQueueTab(tab);
    return;
  }
  view.activeTab = 'merge';
  if (el.queueTabPublish) { el.queueTabPublish.classList.remove('active'); el.queueTabPublish.setAttribute('aria-selected', 'false'); }
  if (el.queueTabMerge) { el.queueTabMerge.classList.add('active'); el.queueTabMerge.setAttribute('aria-selected', 'true'); }
  if (el.queueTabFast) { el.queueTabFast.classList.remove('active'); el.queueTabFast.setAttribute('aria-selected', 'false'); }
  if (el.queuePanePublish) el.queuePanePublish.hidden = true;
  if (el.queuePaneMerge) el.queuePaneMerge.hidden = false;
  if (el.queuePaneFast) el.queuePaneFast.hidden = true;
  renderCandidates();
  // Önce süren bir koşu var mı bak: varsa plan hesaplanmaz (renderRunNote), yoksa bir kez hesaplanır.
  restoreRun().then(async () => {
    await refreshQueuePlan();
    if (opts.autoPlan && !run.active && view.included.size) showRunPlan();
  });
}

export function resetQueueState() {
  stopRunPolling();
  run.active = false;
  run.shownId = '';
  run.dismissed.clear();
  run.expanded.clear();
  run.seq++;
  run.planSeq++;
  resetFastMergeState();
}

export function closeQueueModal() {
  stopRunPolling();
  if (el.queueModal) el.queueModal.hidden = true;
}
