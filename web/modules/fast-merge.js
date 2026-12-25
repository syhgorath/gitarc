// web/modules/fast-merge.js - Hızlı Birleştirme (Fast Merge) sekmesi: yalnız zorunlu kontrolleri yeşil olan PR'ları
// dal güncellemeden ve CI beklemeden sırayla birleştirir. Plan salt okunurdur; uygulama plan parmak iziyle ve açık onayla çalışır.
// Tüm güvenilmeyen metinler yalnızca document.createElement + textContent ile yazılır (strict CSP).
import { state, el } from './state.js';
import { apiCall } from './api.js';
import { showToast, appConfirm, runWithBtnBusy } from './utils.js';

const fmState = {
  plan: null,
  result: null,
  excluded: new Set(),
  deleteBranch: false,
  running: false,
  seq: 0,
  onApply: null,
};

/** Saf: plan üst özet modeli. */
export function fastMergeSummaryModel(plan) {
  return {
    baseBranch: plan?.baseBranch || 'main',
    mergeMethod: plan?.mergeMethod || 'merge',
    requiredChecks: Array.isArray(plan?.requiredChecks) ? plan.requiredChecks : [],
    strictUpToDate: Boolean(plan?.strictUpToDate),
    rulesKnown: Boolean(plan?.rulesKnown),
    blockers: Array.isArray(plan?.blockers) ? plan.blockers : [],
    warnings: Array.isArray(plan?.warnings) ? plan.warnings : [],
    mergeableCount: Number(plan?.mergeableCount || 0),
    skippedCount: Number(plan?.skippedCount || 0),
    runnable: Boolean(plan?.runnable),
  };
}

/** Saf: tek bir PR satırının görünüm modeli. */
export function fastMergeItemModel(item) {
  const isOk = item?.decision === 'mergeable';
  const requiredPills = (item?.requiredChecks || []).map((c) => {
    const ok = c.status === 'SUCCESS';
    return {
      text: `${ok ? '✓' : '✗'} ${c.name}: ${c.status}`,
      cls: ok ? 'ok' : 'bad',
    };
  });
  const infoPills = (item?.infoChecks || []).map((c) => ({
    text: `ℹ ${c.name}: ${c.status}`,
    cls: 'info',
  }));
  return {
    number: Number(item?.number || 0),
    branch: item?.branch || '',
    title: item?.title || '',
    decisionBadge: isOk ? '✓ Birleştirilebilir' : '⊘ Atlanır',
    decisionTone: isOk ? 'ok' : 'warn',
    reason: item?.reason || '',
    requiredPills,
    infoPills,
  };
}

/** Saf: uygulama düğmesi ve onay metni modeli. */
export function fastMergeActionModel(plan, running = false, deleteBranch = false) {
  const blockers = Array.isArray(plan?.blockers) ? plan.blockers : [];
  const count = Number(plan?.mergeableCount || 0);
  const enabled = !running && Boolean(plan?.runnable && plan?.fingerprint && blockers.length === 0 && count > 0);
  const method = plan?.mergeMethod || 'merge';
  const label = running
    ? 'Birleştiriliyor…'
    : `⚡ Hızlı Birleştir (${count} PR)`;
  const delNote = deleteBranch
    ? 'Birleşen PR\'ların yalnız UZAK dalları silinecek (uzun ömürlü dallar ve yerel worktree korunur).'
    : 'Uzak dallar silinmeyecek.';
  const confirmText = `${count} PR dal güncellemeden ve CI beklemeden "${method}" yöntemiyle sırayla birleştirilecek.\n${delNote}\n\nBirleşmiş hâlin testi yapılmadı, main CI'ını izleyin. Devam edilsin mi?`;
  return { enabled, label, confirmText };
}

/** Saf: koşu sonucu rapor modeli. */
export function fastMergeResultModel(res) {
  if (!res) return null;
  const mergedLines = (res.merged || []).map((it) => {
    const del = it.remoteDeleted ? ' · uzak dal silindi' : (it.deleteError ? ` · dal silinemedi: ${it.deleteError}` : '');
    return `✓ #${it.number} ${it.branch}${del}`;
  });
  const skippedLines = (res.skipped || []).map((it) => {
    const icon = it.status === 'failed' ? '✗' : '⊘';
    return `${icon} #${it.number} ${it.branch}: ${it.reason || it.status}`;
  });
  const rem = Array.isArray(res.remaining) ? res.remaining : [];
  const remainingText = rem.length > 0 ? `Dokunulmayan kalan PR'lar: ${rem.map((n) => `#${n}`).join(', ')}` : '';
  return {
    stoppedEarly: Boolean(res.stoppedEarly),
    stopReason: res.stopReason || '',
    mergedLines,
    skippedLines,
    remainingText,
    mainHeadSha: res.mainHeadSha || '',
    mainCiUrl: res.mainCiUrl || '',
    mainCiState: res.mainCiState || '',
    warning: res.warning || "Birleşmiş hâlin testi yapılmadı, main CI'ını izleyin.",
  };
}

function appendText(parent, tag, text, cls) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  n.textContent = text;
  parent.appendChild(n);
  return n;
}

function selectedPRNumbers(plan) {
  const all = (plan?.items || []).map((it) => it.number).filter((n) => n > 0);
  if (fmState.excluded.size === 0) return [];
  return all.filter((n) => !fmState.excluded.has(n));
}

async function fetchPlan(prNumbers = []) {
  const opts = prNumbers.length > 0 ? { prNumbers } : {};
  if (state.offlineMode && window.LocalFallbackEngine?.fastMergePlan) {
    return window.LocalFallbackEngine.fastMergePlan(opts);
  }
  return apiCall('/api/queue/fast-merge/plan', 'POST', opts);
}

async function runFastMerge(opts, confirm) {
  if (state.offlineMode && window.LocalFallbackEngine?.fastMergeRun) {
    return window.LocalFallbackEngine.fastMergeRun(opts, confirm);
  }
  return apiCall('/api/queue/fast-merge/run', 'POST', { ...opts, confirm });
}

function renderResult(box) {
  const m = fastMergeResultModel(fmState.result);
  if (!m) return;
  const card = document.createElement('div');
  card.className = 'fast-merge-result';
  const title = m.stoppedEarly
    ? `⚠ Hızlı birleştirme durdu: ${m.stopReason}`
    : `✓ Hızlı birleştirme tamamlandı (${m.mergedLines.length} birleşti, ${m.skippedLines.length} atlandı)`;
  appendText(card, 'div', title, 'queue-update-title');
  m.mergedLines.forEach((l) => appendText(card, 'div', l, 'queue-detail'));
  m.skippedLines.forEach((l) => appendText(card, 'div', l, 'queue-detail'));
  if (m.remainingText) appendText(card, 'div', m.remainingText, 'queue-detail');
  if (m.mainHeadSha) appendText(card, 'div', `Yeni hedef dal ucu: ${m.mainHeadSha.slice(0, 12)}`, 'queue-detail mono');
  if (m.mainCiUrl) {
    const row = document.createElement('div');
    row.className = 'fast-merge-url-row';
    appendText(row, 'span', `main CI${m.mainCiState ? ` (${m.mainCiState})` : ''}: `, 'queue-detail');
    appendText(row, 'code', m.mainCiUrl, 'fast-merge-check');
    const copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.className = 'btn ghost sm';
    copyBtn.textContent = '📋 Kopyala';
    copyBtn.addEventListener('click', async () => {
      try {
        await navigator.clipboard.writeText(m.mainCiUrl);
        showToast('✓ main CI bağlantısı kopyalandı', 'ok');
      } catch {
        showToast('Pano izni verilemedi', 'warn');
      }
    });
    row.appendChild(copyBtn);
    card.appendChild(row);
  }
  appendText(card, 'div', `⚠ ${m.warning}`, 'fast-merge-warnings');
  box.appendChild(card);
}

function renderFastMerge(errorText = '') {
  const box = el.fastMergeBody;
  if (!box) return;
  box.textContent = '';

  const toolbar = document.createElement('div');
  toolbar.className = 'fast-merge-toolbar';
  const meta = document.createElement('div');
  meta.className = 'fast-merge-meta';
  const refreshBtn = document.createElement('button');
  refreshBtn.type = 'button';
  refreshBtn.className = 'btn ghost sm';
  refreshBtn.textContent = '🔄 Planı Yenile';
  refreshBtn.disabled = fmState.running;
  refreshBtn.addEventListener('click', () => loadFastMergeTab(fmState.onApply, []));
  toolbar.append(meta, refreshBtn);
  box.appendChild(toolbar);

  if (errorText) {
    appendText(box, 'div', errorText, 'fast-merge-blockers');
    renderResult(box);
    return;
  }
  if (!fmState.plan) {
    appendText(box, 'div', '⏳ Hızlı birleştirme planı hesaplanıyor...', 'prot-note');
    renderResult(box);
    return;
  }

  const s = fastMergeSummaryModel(fmState.plan);
  appendText(meta, 'span', `Hedef: ${s.baseBranch}`, 'chip mono');
  appendText(meta, 'span', `Yöntem: ${s.mergeMethod}`, 'chip mono');
  if (s.requiredChecks.length > 0) {
    appendText(meta, 'span', `Zorunlu: ${s.requiredChecks.join(', ')}`, 'chip ok mono');
  } else {
    appendText(meta, 'span', s.rulesKnown ? 'Zorunlu kontrol: 0' : 'Zorunlu kontrol: okunamadı', 'chip warn');
  }

  if (s.blockers.length > 0) {
    const bBox = document.createElement('div');
    bBox.className = 'fast-merge-blockers';
    s.blockers.forEach((b) => appendText(bBox, 'div', `⛔ ${b}`));
    box.appendChild(bBox);
  }
  if (s.warnings.length > 0) {
    const wBox = document.createElement('div');
    wBox.className = 'fast-merge-warnings';
    s.warnings.forEach((w) => appendText(wBox, 'div', `⚠ ${w}`));
    box.appendChild(wBox);
  }

  const items = fmState.plan.items || [];
  if (items.length === 0) {
    appendText(box, 'div', 'Hedef dalda açık PR yok.', 'prot-note');
  } else {
    const list = document.createElement('div');
    list.className = 'fast-merge-list';
    items.forEach((raw) => {
      const m = fastMergeItemModel(raw);
      const row = document.createElement('div');
      row.className = 'fast-merge-row';
      const head = document.createElement('div');
      head.className = 'fast-merge-row-head';
      const cb = document.createElement('input');
      cb.type = 'checkbox';
      cb.checked = !fmState.excluded.has(m.number);
      cb.disabled = fmState.running;
      cb.setAttribute('aria-label', `#${m.number} ${m.branch} hızlı birleştirmede`);
      cb.addEventListener('change', () => {
        if (cb.checked) fmState.excluded.delete(m.number);
        else fmState.excluded.add(m.number);
        const keep = selectedPRNumbers(fmState.plan);
        if (keep.length === 0 && fmState.excluded.size >= items.length) {
          renderFastMerge();
          return;
        }
        loadFastMergeTab(fmState.onApply, keep, { preserveAll: true });
      });
      head.appendChild(cb);
      appendText(head, 'span', `#${m.number}`, 'queue-pr');
      appendText(head, 'span', m.branch, 'queue-branch mono');
      appendText(head, 'span', m.decisionBadge, `chip ${m.decisionTone}`);
      row.appendChild(head);
      if (m.title) appendText(row, 'div', m.title, 'queue-title');
      if (m.reason) appendText(row, 'div', m.reason, 'queue-detail');
      if (m.requiredPills.length > 0 || m.infoPills.length > 0) {
        const checks = document.createElement('div');
        checks.className = 'fast-merge-checks';
        m.requiredPills.forEach((p) => appendText(checks, 'span', p.text, `fast-merge-check ${p.cls}`));
        m.infoPills.forEach((p) => appendText(checks, 'span', p.text, `fast-merge-check ${p.cls}`));
        row.appendChild(checks);
      }
      list.appendChild(row);
    });
    box.appendChild(list);
  }

  const actions = document.createElement('div');
  actions.className = 'fast-merge-actions';
  const delLabel = document.createElement('label');
  delLabel.className = 'fast-merge-del-opt';
  const delCb = document.createElement('input');
  delCb.type = 'checkbox';
  delCb.checked = fmState.deleteBranch;
  delCb.disabled = fmState.running;
  delCb.addEventListener('change', () => { fmState.deleteBranch = delCb.checked; });
  delLabel.append(delCb, document.createTextNode('🗑️ Birleşen uzak dalları sil (yalnız uzak, yerel worktree\'ye dokunmaz)'));
  actions.appendChild(delLabel);

  const act = fastMergeActionModel(fmState.plan, fmState.running, fmState.deleteBranch);
  const runBtn = document.createElement('button');
  runBtn.type = 'button';
  runBtn.className = 'btn warn fast-merge-run-btn';
  runBtn.textContent = act.label;
  runBtn.disabled = !act.enabled || fmState.excluded.size >= items.length && items.length > 0;
  runBtn.addEventListener('click', async () => {
    const freshAct = fastMergeActionModel(fmState.plan, fmState.running, fmState.deleteBranch);
    if (!freshAct.enabled) return;
    const ok = await appConfirm(freshAct.confirmText);
    if (!ok) return;
    await runWithBtnBusy(runBtn, 'Birleştiriliyor…', async () => {
      fmState.running = true;
      try {
        const prNumbers = (fmState.plan.items || []).map((it) => it.number).filter((n) => !fmState.excluded.has(n));
        const opts = {
          baseBranch: fmState.plan.baseBranch,
          deleteBranch: fmState.deleteBranch,
        };
        if (fmState.excluded.size > 0) opts.prNumbers = prNumbers;
        const res = await runFastMerge(opts, fmState.plan.fingerprint);
        fmState.result = res;
        if (res.stoppedEarly) showToast(`⚠ Hızlı birleştirme durdu: ${res.stopReason}`, 'warn');
        else showToast(`✓ ${(res.merged || []).length} PR hızlı birleştirildi`, 'ok');
        try {
          const snap = state.offlineMode && window.LocalFallbackEngine
            ? window.LocalFallbackEngine.snapshot()
            : await apiCall('/api/snapshot');
          if (fmState.onApply && snap) fmState.onApply(snap);
        } catch { /* çevrimdışı */ }
        fmState.running = false;
        fmState.excluded.clear();
        await loadFastMergeTab(fmState.onApply, [], { keepResult: true });
      } catch (err) {
        fmState.running = false;
        showToast(err?.message || String(err), 'danger');
        renderFastMerge();
      }
    });
  });
  actions.appendChild(runBtn);
  box.appendChild(actions);

  renderResult(box);
}

/** Hızlı Birleştir sekmesi açıldığında veya yenilendiğinde planı sunucudan (veya yedek motordan) alır. */
export async function loadFastMergeTab(onApplySnapshot = null, prNumbers = [], opts = {}) {
  fmState.onApply = onApplySnapshot;
  if (!opts.keepResult && !opts.preserveAll) fmState.result = null;
  if (!opts.preserveAll) {
    fmState.excluded.clear();
    fmState.plan = null;
    renderFastMerge();
  }
  const my = ++fmState.seq;
  try {
    const plan = await fetchPlan(prNumbers);
    if (my !== fmState.seq) return;
    fmState.plan = plan;
    renderFastMerge();
  } catch (err) {
    if (my !== fmState.seq) return;
    fmState.plan = null;
    renderFastMerge(err?.message || String(err));
  }
}

export function resetFastMergeState() {
  fmState.plan = null;
  fmState.result = null;
  fmState.excluded.clear();
  fmState.deleteBranch = false;
  fmState.running = false;
  fmState.seq += 1;
}
