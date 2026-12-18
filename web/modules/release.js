// web/modules/release.js - Release Studio modal: Plan → Fingerprint Confirm → Apply (Tag & Release / Release PR / Visual Custom Script)
import { state, el } from './state.js';
import { apiCall } from './api.js';
import { esc, showToast, runWithBtnBusy } from './utils.js';
import { t, getLang } from './i18n.js';
import { buildCIFailurePrompt } from './dock.js';

const view = { version: '', action: '', plan: null, seq: 0, onApply: null };

export function canApplyRelease(plan) {
  return Boolean(plan && plan.ready && plan.fingerprint);
}

export function releaseActionLabel(plan) {
  if (!plan) return t('rel.apply.default');
  if (!plan.ready) return t('rel.apply.blocked');
  if (plan.action === 'release_pr') return `${t('rel.apply.pr')} (${plan.version})`;
  if (plan.action === 'run_script') return `${t('rel.apply.script')} (${plan.version})`;
  return `${t('rel.apply.tag')} (${plan.version})`;
}

export function releaseStatusSummary(plan) {
  if (!plan) return '';
  const isTr = getLang() === 'tr';
  const latest = plan.latestTag || (isTr ? 'henüz tag yok' : 'no tags yet');
  return isTr
    ? `Son tag: ${latest} · HEAD: ${plan.headSha || '—'} (${plan.currentBranch || plan.defaultBranch || 'main'})`
    : `Latest tag: ${latest} · HEAD: ${plan.headSha || '—'} (${plan.currentBranch || plan.defaultBranch || 'main'})`;
}

export function collectScriptParamValues(rootEl, params = []) {
  const out = {};
  if (!rootEl || !Array.isArray(params)) return out;
  params.forEach((p) => {
    const input = rootEl.querySelector(`[data-rel-param="${p.key}"]`);
    if (!input) {
      out[p.key] = p.default || '';
      return;
    }
    out[p.key] = p.type === 'boolean' ? (input.checked ? 'true' : 'false') : String(input.value || '').trim();
  });
  return out;
}

async function planCall(version, action) {
  if (state.offlineMode && window.LocalFallbackEngine?.releasePlan) {
    return window.LocalFallbackEngine.releasePlan(version, action);
  }
  return apiCall('/api/release/plan', 'POST', { version, action });
}

async function saveConfigCall(config) {
  if (state.offlineMode && window.LocalFallbackEngine?.saveReleaseConfig) {
    return window.LocalFallbackEngine.saveReleaseConfig(config);
  }
  return apiCall('/api/release/config', 'POST', { config });
}

async function applyCall(version, action, notes, confirm, params) {
  if (state.offlineMode && window.LocalFallbackEngine?.applyRelease) {
    return window.LocalFallbackEngine.applyRelease(version, action, notes, confirm, params);
  }
  return apiCall('/api/release/apply', 'POST', { version, action, notes, confirm, params });
}

function renderScriptStudio(plan) {
  if (plan.action !== 'run_script') return '';
  const cfg = plan.config || {};
  const discovered = plan.discoveredScripts || [];
  const suggestedScript = cfg.script || discovered.find((s) => /release/i.test(s)) || '';
  const params = cfg.params || [];
  const textParams = params.filter((p) => p.type !== 'boolean');
  const boolParams = params.filter((p) => p.type === 'boolean');
  const scriptOpts = discovered.map((s) => `<option value="${esc(s)}" ${suggestedScript === s ? 'selected' : ''}>${esc(s)}</option>`).join('');

  const textHtml = textParams.length
    ? `<div class="rel-text-params">${textParams.map((p) => `
        <label class="rel-inline-field" title="${esc(p.key)}">
          <span class="rel-field-lbl">${esc(p.label)}</span>
          <input type="text" class="input-control mono sm" data-rel-param="${esc(p.key)}" value="${esc(p.default || '')}">
        </label>`).join('')}</div>`
    : '';

  const boolHtml = boolParams.length
    ? `<div class="rel-bool-strip">${boolParams.map((p) => `
        <label class="rel-param-check" title="${esc(p.key)}">
          <input type="checkbox" data-rel-param="${esc(p.key)}" ${p.default === 'true' ? 'checked' : ''}>
          <span>${esc(p.label)}</span>
        </label>`).join('')}</div>`
    : '';

  const paramsHtml = (textHtml || boolHtml)
    ? `${textHtml}${boolHtml}`
    : `<div class="rel-hint">${esc(t('rel.script.noParams'))}</div>`;

  return `
    <div class="rel-script-studio">
      <div class="rel-script-bar">
        <span class="rel-script-title">${esc(t('rel.script.studioTitle'))}</span>
        ${discovered.length ? `
          <select id="rel-script-select" class="select-control mono sm rel-script-sel" title="${esc(t('rel.script.discovered'))}">
            <option value="">— ${esc(t('rel.script.choose'))} —</option>
            ${scriptOpts}
          </select>` : ''}
        <input type="text" id="rel-script-path" class="input-control mono sm rel-script-inp" value="${esc(suggestedScript)}" placeholder="./scripts/create-release.sh" title="${esc(t('rel.script.pathLabel'))}" autocomplete="off">
        <button type="button" class="btn ghost sm" id="rel-save-cfg-btn">${esc(t('rel.script.saveBtn'))}</button>
      </div>
      ${paramsHtml}
    </div>
  `;
}

function renderLatestReleaseBanner(rel) {
  if (!rel || !rel.tag) return '';
  const tone = rel.ciState === 'FAILURE' ? 'danger' : (rel.ciState === 'RUNNING' || rel.state === 'DRAFT' ? 'warn' : 'ok');
  const stateLabel = rel.state === 'DRAFT' ? '📝 Taslak (Draft)' : (rel.state === 'PUBLISHED' ? '✅ Yayında' : '🏷️ Tag');
  const checksHtml = (rel.checks || []).map((c) => {
    const st = (c.status || '').toUpperCase();
    const conc = (c.conclusion || '').toUpperCase();
    const ico = st !== 'COMPLETED' ? '⏳' : (conc === 'SUCCESS' ? '✅' : (conc === 'FAILURE' || conc === 'CANCELLED' ? '❌' : '•'));
    const cls = st !== 'COMPLETED' ? 'warn' : (conc === 'SUCCESS' ? 'ok' : (conc === 'FAILURE' || conc === 'CANCELLED' ? 'danger' : ''));
    return `<span class="chip ${cls} sm">${ico} ${esc(c.name || c.workflow || 'CI')}</span>`;
  }).join('');
  const rerunBtn = (rel.ciState === 'FAILURE' && rel.failedRun)
    ? `<button type="button" class="btn warn sm" id="rel-live-rerun" data-url="${esc(rel.failedRun)}">↻ Başarısızları Yeniden Çalıştır</button>`
    : '';
  const aiBtn = rel.ciState === 'FAILURE'
    ? `<button type="button" class="btn primary sm" id="rel-live-ai">🤖 AI İstemi Kopyala</button>`
    : '';
  const openBtn = (rel.failedRun || rel.url)
    ? `<button type="button" class="btn ghost sm" id="rel-live-open" data-url="${esc(rel.failedRun || rel.url)}">↗ GitHub</button>`
    : '';
  const assets = rel.assets || [];
  const assetsHtml = assets.length > 0
    ? `<details class="rel-assets-details"><summary>📦 Yüklenen paketler (${assets.length})</summary><div class="rel-assets-list">${assets.map((a) => `<code class="rel-asset-chip">${esc(a)}</code>`).join('')}</div></details>`
    : '';
  return `
    <div class="rel-box rel-live-banner ${tone}">
      <div class="rel-live-head">
        <strong>Son Release: <code>${esc(rel.tag)}</code></strong>
        <span class="chip ${tone} sm">${stateLabel}</span>
        ${checksHtml}
      </div>
      ${assetsHtml}
      ${(rerunBtn || aiBtn || openBtn) ? `<div class="rel-live-actions">${rerunBtn}${aiBtn}${openBtn}</div>` : ''}
    </div>
  `;
}

function wireLiveBannerEvents(scopeEl) {
  if (!scopeEl) return;
  scopeEl.querySelector('#rel-live-open')?.addEventListener('click', (ev) => {
    const url = ev.currentTarget.dataset.url || '';
    if (url.startsWith('https://')) window.open(url, '_blank', 'noopener');
  });
  scopeEl.querySelector('#rel-live-ai')?.addEventListener('click', async () => {
    const rel = state.snapshot?.repo?.latestRelease;
    if (!rel) return;
    const prompt = buildCIFailurePrompt({
      kind: 'release_ci_failure',
      branchName: rel.tag,
      url: rel.failedRun || rel.url || '',
      detail: `${rel.tag} (${rel.state || ''}) · ${rel.workflow || 'Release CI'}`,
    }, null, state.snapshot?.repo);
    try {
      await navigator.clipboard.writeText(prompt);
      showToast(t('radar.toast.aiPromptCopied'), 'ok');
    } catch {
      showToast('Pano izni verilemedi', 'warn');
    }
  });
  scopeEl.querySelector('#rel-live-rerun')?.addEventListener('click', async (ev) => {
    const btn = ev.currentTarget;
    const url = btn.dataset.url || '';
    await runWithBtnBusy(btn, '⏳ Tetikleniyor...', async () => {
      try {
        const nextSnap = state.offlineMode && window.LocalFallbackEngine
          ? window.LocalFallbackEngine.rerunFailedCI('')
          : await apiCall('/api/ci/rerun', 'POST', { url });
        if (nextSnap && view.onApply) view.onApply(nextSnap);
        showToast(t('radar.toast.ciRerunning'), 'ok');
        refreshReleaseLiveBanner();
      } catch (err) {
        showToast(`CI yeniden tetiklenemedi: ${err.message}`, 'danger');
      }
    });
  });
}

/** Modal açıkken arka plan polling'iyle üstteki Son Release durum şeridini (CI + yüklenen paketler) canlı tazeler. */
export function refreshReleaseLiveBanner() {
  const slot = document.getElementById('rel-live-banner-slot');
  if (!slot) return;
  const wasOpen = Boolean(slot.querySelector('.rel-assets-details')?.open);
  slot.innerHTML = renderLatestReleaseBanner(state.snapshot?.repo?.latestRelease);
  if (wasOpen) {
    const det = slot.querySelector('.rel-assets-details');
    if (det) det.open = true;
  }
  wireLiveBannerEvents(slot);
}

function renderPlan(plan) {
  const host = el['release-body'];
  if (!host) return;
  if (!plan) {
    host.innerHTML = `<div class="empty-detail">${esc(t('rel.loading'))}</div>`;
    return;
  }

  const liveBannerHtml = renderLatestReleaseBanner(state.snapshot?.repo?.latestRelease);
  const hasScript = Boolean(plan.config?.script);
  const blockersHtml = (plan.blockers || []).length
    ? `<div class="rel-box danger"><strong>${esc(t('rel.blockers'))}</strong><ul>${plan.blockers.map((b) => `<li>${esc(b)}</li>`).join('')}</ul></div>`
    : '';
  const warningsHtml = (plan.warnings || []).length
    ? `<div class="rel-box warn"><strong>${esc(t('rel.warnings'))}</strong><ul>${plan.warnings.map((w) => `<li>${esc(w)}</li>`).join('')}</ul></div>`
    : '';
  const stepsHtml = (plan.steps || []).length
    ? `<div class="rel-box"><strong>${esc(t('rel.steps'))}</strong><ul class="mono">${plan.steps.map((s) => `<li>${esc(s)}</li>`).join('')}</ul></div>`
    : '';

  host.innerHTML = `
    <div id="rel-live-banner-slot">${liveBannerHtml}</div>
    <div class="rel-top-strip">
      <div class="rel-ver-group">
        <input type="text" id="rel-version-input" class="input-control mono sm rel-ver-inp" value="${esc(plan.version)}" placeholder="v0.10.1" aria-label="${esc(t('rel.versionLabel'))}" autocomplete="off">
        <div class="rel-bumps">
          <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedPatch)}">Patch ${esc(plan.suggestedPatch)}</button>
          <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedMinor)}">Minor ${esc(plan.suggestedMinor)}</button>
          <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedMajor)}">Major ${esc(plan.suggestedMajor)}</button>
        </div>
      </div>
      <div class="rel-meta mono">${esc(releaseStatusSummary(plan))}</div>
    </div>
    <div class="rel-modes">
      <label class="rel-mode-choice ${plan.action === 'tag_release' ? 'active' : ''}">
        <input type="radio" name="rel-action" value="tag_release" ${plan.action === 'tag_release' ? 'checked' : ''}>
        <div>
          <div class="rel-mode-title">${esc(t('rel.mode.tag.title'))}</div>
          <div class="rel-mode-desc">${esc(t('rel.mode.tag.desc'))}</div>
        </div>
      </label>
      <label class="rel-mode-choice ${plan.action === 'release_pr' ? 'active' : ''}">
        <input type="radio" name="rel-action" value="release_pr" ${plan.action === 'release_pr' ? 'checked' : ''}>
        <div>
          <div class="rel-mode-title">${esc(t('rel.mode.pr.title'))}</div>
          <div class="rel-mode-desc">${esc(t('rel.mode.pr.desc'))}</div>
        </div>
      </label>
      <label class="rel-mode-choice ${plan.action === 'run_script' ? 'active' : ''}">
        <input type="radio" name="rel-action" value="run_script" ${plan.action === 'run_script' ? 'checked' : ''}>
        <div>
          <div class="rel-mode-title">${esc(t('rel.mode.script.title'))}</div>
          <div class="rel-mode-desc mono">${esc(hasScript ? plan.config.script : t('rel.mode.script.configure'))}</div>
        </div>
      </label>
    </div>
    ${renderScriptStudio(plan)}
    <details class="rel-notes-details">
      <summary class="rel-notes-summary">${esc(t('rel.notesLabel'))}</summary>
      <textarea id="rel-notes-input" class="input-control mono rel-notes" rows="4">${esc(plan.notes || '')}</textarea>
    </details>
    ${blockersHtml}
    ${warningsHtml}
    <div class="rel-footer-bar">
      <div class="rel-steps-inline mono">${esc((plan.steps || []).join(' · '))}</div>
      <button type="button" class="btn emerald sm" id="rel-apply-btn" ${canApplyRelease(plan) ? '' : 'disabled'}>${esc(releaseActionLabel(plan))}</button>
    </div>
    <div id="rel-result" class="rel-result" hidden></div>
  `;

  host.querySelectorAll('button[data-bump]').forEach((btn) => {
    btn.addEventListener('click', () => {
      view.version = btn.dataset.bump || '';
      refreshReleasePlan();
    });
  });

  const verInput = host.querySelector('#rel-version-input');
  verInput?.addEventListener('change', () => {
    view.version = verInput.value.trim();
    refreshReleasePlan();
  });

  host.querySelectorAll('input[name="rel-action"]').forEach((r) => {
    r.addEventListener('change', () => {
      view.action = r.value;
      refreshReleasePlan();
    });
  });

  const sel = host.querySelector('#rel-script-select');
  const pathInput = host.querySelector('#rel-script-path');
  sel?.addEventListener('change', () => {
    if (sel.value && pathInput) pathInput.value = sel.value;
  });

  const saveCfgBtn = host.querySelector('#rel-save-cfg-btn');
  saveCfgBtn?.addEventListener('click', async () => {
    const scriptPath = (pathInput?.value || '').trim();
    const nextCfg = { ...(plan.config || {}), mode: 'run_script', script: scriptPath };
    await runWithBtnBusy(saveCfgBtn, '💾 ...', async () => {
      try {
        const nextPlan = await saveConfigCall(nextCfg);
        view.plan = nextPlan;
        view.action = 'run_script';
        renderPlan(nextPlan);
        showToast(t('rel.script.saved'), 'ok');
      } catch (err) {
        showToast(err.message, 'danger');
      }
    });
  });

  const applyBtn = host.querySelector('#rel-apply-btn');
  applyBtn?.addEventListener('click', () => applyShownRelease(applyBtn));
  wireLiveBannerEvents(host.querySelector('#rel-live-banner-slot'));
}

export async function refreshReleasePlan() {
  const mySeq = ++view.seq;
  try {
    const plan = await planCall(view.version, view.action);
    if (mySeq !== view.seq) return;
    view.plan = plan;
    view.version = plan.version;
    view.action = plan.action;
    renderPlan(plan);
  } catch (err) {
    if (mySeq !== view.seq) return;
    const host = el['release-body'];
    if (host) host.innerHTML = `<div class="rel-box danger">${esc(err.message)}</div>`;
  }
}

async function applyShownRelease(btnEl) {
  const plan = view.plan;
  if (!canApplyRelease(plan)) return;
  const host = el['release-body'];
  const notes = document.getElementById('rel-notes-input')?.value ?? plan.notes ?? '';
  const params = plan.action === 'run_script' ? collectScriptParamValues(host, plan.config?.params) : {};
  await runWithBtnBusy(btnEl, t('rel.applying'), async () => {
    try {
      const res = await applyCall(plan.version, plan.action, notes, plan.fingerprint, params);
      if (res.snapshot && view.onApply) view.onApply(res.snapshot);
      showToast(res.message || `✓ ${plan.version}`, 'ok');
      const box = document.getElementById('rel-result');
      if (box) {
        box.hidden = false;
        box.className = 'rel-result ok';
        const stepsHtml = (res.parsedSteps || []).length
          ? `<div class="rel-step-chips">${res.parsedSteps.map((s) => `<span class="rel-step-chip">✓ ${esc(s)}</span>`).join('')}</div>`
          : '';
        const rawOutHtml = res.output
          ? `<details class="rel-raw-details"><summary>Log</summary><pre class="rel-output mono">${esc(res.output)}</pre></details>`
          : '';
        box.innerHTML = `<div><strong>${esc(res.message)}</strong></div>${stepsHtml}${res.url ? `<div class="mono">${esc(res.url)}</div>` : ''}${rawOutHtml}`;
      }
    } catch (err) {
      showToast(err.message, 'danger');
      const box = document.getElementById('rel-result');
      if (box) {
        box.hidden = false;
        box.className = 'rel-result danger';
        box.textContent = err.message;
      }
    }
  });
}

export function openReleaseModal(onApply) {
  if (!el['release-modal']) return;
  view.onApply = onApply;
  view.version = '';
  view.action = '';
  view.plan = null;
  el['release-modal'].hidden = false;
  renderPlan(null);
  refreshReleasePlan();
}

export function closeReleaseModal() {
  if (el['release-modal']) el['release-modal'].hidden = true;
}
