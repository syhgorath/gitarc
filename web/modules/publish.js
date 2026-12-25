// web/modules/publish.js - "Toplu Yayınla" penceresi: yerel dalları TEK onayla pushla (+PR aç), istenirse kuyruk koşusunu başlat.
// Plan sunucuda (internal/gitengine/publish.go) hesaplanır ve salt okunurdur; burada yalnızca gösterilir. Dal adları, başlıklar ve nedenler
// güvenilmeyen metindir: yalnızca textContent / DOM API ile yazılır.
import { state, el } from './state.js';
import { apiCall } from './api.js';
import { showToast } from './utils.js';
import { t, getLang } from './i18n.js';

const view = { order: [], included: new Set(), plan: null, running: false, mode: 'serial', onApply: null, onSwitchToMerge: null, seq: 0 };

/** Saf: yayın kipini normalize eder ('serial' | 'pr_only' | 'batch_queue'). Geriye dönük boolean desteği korunur. */
export function normalizePublishMode(modeOrBool) {
  if (modeOrBool === true) return 'batch_queue';
  if (modeOrBool === false) return 'pr_only';
  const v = String(modeOrBool || '').trim().toLowerCase();
  if (v === 'serial' || v === 'pr_only' || v === 'batch_queue') return v;
  return 'serial';
}

/** Saf: bir plan satırının görünümü. */
export function publishRowModel(it) {
  const en = getLang() === 'en';
  if (it.action === 'blocked') return { badge: en ? '⛔ Blocked' : '⛔ Yayınlanamaz', tone: 'warn', text: it.reason || '' };
  if (it.action === 'push') {
    return {
      badge: en ? '⬆ Push' : '⬆ Pushla',
      tone: 'ok',
      text: en
        ? `${it.commits || '?'} local commit(s) to push${it.pr ? `; updates PR #${it.pr}` : ''} (no new PR)`
        : `${it.commits || '?'} yerel commit pushlanır${it.pr ? `; PR #${it.pr} güncellenir` : ''} (yeni PR açılmaz)`,
    };
  }
  return {
    badge: en ? '🚀 Push + Open PR' : '🚀 Pushla + PR aç',
    tone: 'ok',
    text: en
      ? `${it.commits || '?'} commit(s) to push, opens PR: ${it.title || ''}`
      : `${it.commits || '?'} commit pushlanır, PR açılır: ${it.title || ''}`,
  };
}

/** Saf: onay düğmesinin metni ve etkin mi. */
export function publishActionModel(plan, modeOrBool) {
  const en = getLang() === 'en';
  const mode = normalizePublishMode(modeOrBool);
  const n = plan?.items?.length || 0;
  if (!plan || !plan.publishable || n === 0) {
    return { enabled: false, label: en ? '🚀 Publish' : '🚀 Yayınla', hint: plan?.reason || (en ? 'Select branches to publish.' : 'Yayınlanacak dal seçin.') };
  }
  const prs = plan.items.filter((i) => i.action === 'push_pr').length;
  if (mode === 'serial') {
    const parts = [en ? `${n} branch(es)` : `${n} dal`];
    if (prs) parts.push(en ? `${prs} PR(s)` : `${prs} PR`);
    parts.push(en ? '1 PR/CI at a time' : 'aynı anda 1 PR/CI');
    return {
      enabled: true,
      label: `${en ? '⚡ Publish & Merge One-by-One' : '⚡ Tek Tek Yayınla & Birleştir'}: ${parts.join(' · ')}`,
      hint: '',
    };
  }
  const parts = [en ? `${n} branch(es) to push` : `${n} dal pushlanır`];
  if (prs) parts.push(en ? `${prs} PR(s) to open` : `${prs} PR açılır`);
  if (mode === 'batch_queue') parts.push(en ? 'starts merge queue (stops at first issue)' : 'kuyruk koşusu başlar (ilk sorunda durur)');
  return { enabled: true, label: `${en ? '🚀 Publish' : '🚀 Yayınla'}: ${parts.join(' · ')}`, hint: '' };
}

/** Saf: yürütme sonucunun satırları (adım adım). */
export function publishResultModel(res) {
  const lines = (res?.steps || []).map((s) => ({ ok: s.ok, text: `${s.ok ? '✓' : '✗'} ${s.branch}${s.pr ? ` (#${s.pr})` : ''}: ${s.message}` }));
  const tail = res?.queueNote ? [{ ok: Boolean(res.queueStarted), text: `${res.queueStarted ? '🚦' : 'ℹ'} ${res.queueNote}` }] : [];
  return { lines: [...lines, ...tail], completed: Boolean(res?.completed), queueStarted: Boolean(res?.queueStarted) };
}

function appendText(parent, tag, text, cls) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  n.textContent = text;
  parent.appendChild(n);
  return n;
}

async function loadPlan(ids) {
  const my = ++view.seq;
  try {
    const plan = state.offlineMode && window.LocalFallbackEngine?.publishPlan
      ? window.LocalFallbackEngine.publishPlan(ids)
      : await apiCall('/api/publish/plan', 'POST', { branchIds: ids });
    if (my !== view.seq) return;
    view.plan = plan;
  } catch (err) {
    if (my !== view.seq) return;
    view.plan = null;
    renderPublish(err?.message === 'offline' ? 'Toplu yayın için çalışan GitArc sunucusu gerekir (çevrimdışı modda kullanılamaz).' : `Plan alınamadı: ${err?.message || err}`);
    return;
  }
  renderPublish();
}

function selectedIds() {
  return view.order.filter((id) => view.included.has(id));
}

function move(id, delta) {
  const i = view.order.indexOf(id);
  const j = i + delta;
  if (i < 0 || j < 0 || j >= view.order.length) return;
  [view.order[i], view.order[j]] = [view.order[j], view.order[i]];
  loadPlan(selectedIds());
  renderPublish();
}

function renderPublish(errorText = '') {
  const box = el.publishBody;
  if (!box) return;
  box.textContent = '';
  if (errorText) { appendText(box, 'div', errorText, 'layer-line'); return; }
  const plan = view.plan;
  if (!plan) { appendText(box, 'div', t('modal.publish.calculating'), 'layer-line'); return; }
  if (view.order.length === 0) {
    appendText(box, 'div', t('modal.publish.empty'), 'layer-line');
    return;
  }
  const rows = document.createElement('div');
  rows.className = 'publish-rows';
  const byId = new Map((plan.items || []).map((it) => [it.branchId, it]));
  view.order.forEach((id) => {
    const it = byId.get(id) || view.known?.get(id);
    if (!it) return;
    const m = publishRowModel(it);
    const row = document.createElement('div');
    row.className = 'diag-card publish-row';
    const head = document.createElement('label');
    head.className = 'publish-row-head';
    const cb = document.createElement('input');
    cb.type = 'checkbox';
    cb.checked = view.included.has(id);
    cb.addEventListener('change', () => {
      if (cb.checked) view.included.add(id); else view.included.delete(id);
      loadPlan(selectedIds());
    });
    appendText(head, 'code', it.branch);
    appendText(head, 'span', m.badge, `chip ${m.tone}`.trim());
    head.prepend(cb);
    const top = document.createElement('div');
    top.className = 'publish-row-top';
    top.append(head);
    if (view.order.length > 1) {
      const up = document.createElement('button');
      up.type = 'button'; up.className = 'btn ghost sm'; up.textContent = '▲'; up.title = 'Yukarı (daha önce birleşir)';
      up.addEventListener('click', () => move(id, -1));
      const dn = document.createElement('button');
      dn.type = 'button'; dn.className = 'btn ghost sm'; dn.textContent = '▼'; dn.title = 'Aşağı';
      dn.addEventListener('click', () => move(id, 1));
      top.append(up, dn);
    }
    row.appendChild(top);
    appendText(row, 'div', m.text, 'layer-line');
    rows.appendChild(row);
  });
  box.appendChild(rows);

  const modesWrap = document.createElement('div');
  modesWrap.className = 'publish-modes';
  modesWrap.setAttribute('role', 'radiogroup');
  const modeDefs = [
    { id: 'serial', title: t('modal.publish.modeSerial'), sub: t('modal.publish.modeSerialSub') },
    { id: 'pr_only', title: t('modal.publish.modePrOnly'), sub: t('modal.publish.modePrOnlySub') },
    { id: 'batch_queue', title: t('modal.publish.modeBatch'), sub: t('modal.publish.modeBatchSub') },
  ];
  modeDefs.forEach((md) => {
    const lab = document.createElement('label');
    lab.className = `publish-mode-opt${view.mode === md.id ? ' active' : ''}`;
    const rb = document.createElement('input');
    rb.type = 'radio';
    rb.name = 'publish-mode';
    rb.value = md.id;
    rb.checked = view.mode === md.id;
    rb.addEventListener('change', () => {
      if (rb.checked) {
        view.mode = md.id;
        renderPublish();
      }
    });
    const body = document.createElement('div');
    body.className = 'publish-mode-body';
    appendText(body, 'span', md.title, 'publish-mode-title');
    appendText(body, 'span', md.sub, 'publish-mode-sub');
    lab.append(rb, body);
    modesWrap.appendChild(lab);
  });
  box.appendChild(modesWrap);

  const act = publishActionModel(plan, view.mode);
  if (act.hint) appendText(box, 'div', act.hint, 'layer-line publish-hint');
  const go = document.createElement('button');
  go.type = 'button';
  go.className = `btn primary publish-go${view.running ? ' btn-busy' : ''}`;
  go.textContent = view.running ? t('modal.publish.running') : act.label;
  go.disabled = !act.enabled || view.running;
  go.addEventListener('click', runPublish);
  box.appendChild(go);
}

async function runPublish() {
  const plan = view.plan;
  if (!plan?.publishable || view.running) return;
  const chosenMode = view.mode;
  view.running = true;
  renderPublish();
  try {
    const res = state.offlineMode && window.LocalFallbackEngine?.publishRun
      ? window.LocalFallbackEngine.publishRun(selectedIds(), plan.fingerprint, chosenMode)
      : await apiCall('/api/publish/run', 'POST', {
        branchIds: selectedIds(),
        confirm: plan.fingerprint,
        mode: chosenMode,
        startQueue: chosenMode !== 'pr_only',
      });
    if (res.snapshot && view.onApply) view.onApply(res.snapshot);
    if (chosenMode === 'serial' && res.queueStarted && view.onSwitchToMerge) {
      view.running = false;
      showToast(getLang() === 'en' ? '⚡ Serial publish pipeline started (1 PR/CI at a time)' : '⚡ Tek-tek boru hattı başladı (aynı anda 1 PR/CI)', 'ok');
      view.onSwitchToMerge();
      return;
    }
    showResult(res);
  } catch (err) {
    showToast(err?.message || String(err), 'danger');
    view.running = false;
    loadPlan(selectedIds());
  }
}

function showResult(res) {
  view.running = false;
  const box = el.publishBody;
  if (!box) return;
  box.textContent = '';
  const m = publishResultModel(res);
  const card = document.createElement('div');
  card.className = `diag-card publish-result ${m.completed ? 'ok' : 'warn'}`;
  appendText(card, 'h4', m.completed ? '✓ Yayınlandı' : '⚠ Yayın yarım kaldı (ilk sorunda durdu)');
  m.lines.forEach((l) => appendText(card, 'div', l.text, `layer-line ${l.ok ? '' : 'publish-bad'}`.trim()));
  if (m.completed && view.onSwitchToMerge) {
    const goQueue = document.createElement('button');
    goQueue.type = 'button';
    goQueue.className = 'btn primary sm publish-goto-queue';
    goQueue.textContent = m.queueStarted ? '🚦 Kuyruk Koşusunu İzle →' : '🚦 ② Merge Kuyruğuna Geç →';
    goQueue.addEventListener('click', () => view.onSwitchToMerge());
    card.appendChild(goQueue);
  }
  box.appendChild(card);
  showToast(m.completed ? (m.queueStarted ? '✓ Yayınlandı; kuyruk koşusu başladı' : '✓ Yayınlandı') : 'Yayın yarım kaldı; ayrıntı pencerede', m.completed ? 'ok' : 'warn');
}

export async function loadPublishTab(onApply = null, opts = {}) {
  view.onApply = onApply;
  view.onSwitchToMerge = opts.onSwitchToMerge || null;
  view.running = false;
  view.plan = null;
  view.order = [];
  view.included = new Set();
  renderPublish();
  try {
    const plan = state.offlineMode && window.LocalFallbackEngine?.publishPlan
      ? window.LocalFallbackEngine.publishPlan([])
      : await apiCall('/api/publish/plan', 'POST', { branchIds: [] });
    view.order = (plan.items || []).map((it) => it.branchId);
    view.included = new Set(view.order);
    view.known = new Map((plan.items || []).map((it) => [it.branchId, it]));
    view.plan = plan;
    if (el.queueTabPublishCount) el.queueTabPublishCount.textContent = String(view.order.length);
    renderPublish();
  } catch (err) {
    renderPublish(err?.message === 'offline' ? 'Toplu yayın için çalışan GitArc sunucusu gerekir (çevrimdışı modda kullanılamaz).' : `Plan alınamadı: ${err?.message || err}`);
  }
}

export function openPublishModal(onApply = null, opts = {}) {
  return loadPublishTab(onApply, opts);
}

export function closePublishModal() {
  view.running = false;
}
