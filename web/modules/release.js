// web/modules/release.js - Release Studio modal: Plan → Fingerprint Confirm → Apply (Tag & Release / Release PR / Visual Custom Script)
import { state, el } from './state.js';
import { apiCall } from './api.js';
import { esc, showToast, runWithBtnBusy } from './utils.js';
import { t, getLang } from './i18n.js';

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
  const params = cfg.params || [];
  const scriptOpts = discovered.map((s) => `<option value="${esc(s)}" ${cfg.script === s ? 'selected' : ''}>${esc(s)}</option>`).join('');
  const paramsHtml = params.length
    ? `<div class="rel-params-grid">${params.map((p) => (p.type === 'boolean'
      ? `<label class="rel-param-check"><input type="checkbox" data-rel-param="${esc(p.key)}" ${p.default === 'true' ? 'checked' : ''}><span>${esc(p.label)} <code class="mono">${esc(p.key)}</code></span></label>`
      : `<label class="field-label"><span>${esc(p.label)} <code class="mono">${esc(p.key)}</code></span><input type="text" class="input-control mono" data-rel-param="${esc(p.key)}" value="${esc(p.default || '')}"></label>`
    )).join('')}</div>`
    : `<div class="rel-hint">${esc(t('rel.script.noParams'))}</div>`;

  return `
    <div class="rel-script-studio">
      <div class="rel-script-head">
        <strong>${esc(t('rel.script.studioTitle'))}</strong>
        <span class="chip accent sm mono">.gitarc.json</span>
      </div>
      <div class="rel-row">
        ${discovered.length ? `
          <label class="field-label rel-grow">
            <span>${esc(t('rel.script.discovered'))}</span>
            <select id="rel-script-select" class="select-control mono">
              <option value="">— ${esc(t('rel.script.choose'))} —</option>
              ${scriptOpts}
            </select>
          </label>
        ` : ''}
        <label class="field-label rel-grow">
          <span>${esc(t('rel.script.pathLabel'))}</span>
          <input type="text" id="rel-script-path" class="input-control mono" value="${esc(cfg.script || '')}" placeholder="./scripts/create-release.sh" autocomplete="off">
        </label>
        <button type="button" class="btn ghost sm" id="rel-save-cfg-btn">${esc(t('rel.script.saveBtn'))}</button>
      </div>
      ${paramsHtml}
    </div>
  `;
}

function renderPlan(plan) {
  const host = el['release-body'];
  if (!host) return;
  if (!plan) {
    host.innerHTML = `<div class="empty-detail">${esc(t('rel.loading'))}</div>`;
    return;
  }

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
    <div class="rel-meta mono">${esc(releaseStatusSummary(plan))}</div>
    <div class="rel-row">
      <label class="field-label rel-grow">
        <span>${esc(t('rel.versionLabel'))}</span>
        <input type="text" id="rel-version-input" class="input-control mono" value="${esc(plan.version)}" placeholder="v0.10.1" autocomplete="off">
      </label>
      <div class="rel-bumps">
        <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedPatch)}">Patch ${esc(plan.suggestedPatch)}</button>
        <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedMinor)}">Minor ${esc(plan.suggestedMinor)}</button>
        <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedMajor)}">Major ${esc(plan.suggestedMajor)}</button>
      </div>
    </div>
    <div class="rel-modes">
      <label class="rel-mode-choice">
        <input type="radio" name="rel-action" value="tag_release" ${plan.action === 'tag_release' ? 'checked' : ''}>
        <div>
          <div class="rel-mode-title">${esc(t('rel.mode.tag.title'))}</div>
          <div class="rel-mode-desc">${esc(t('rel.mode.tag.desc'))}</div>
        </div>
      </label>
      <label class="rel-mode-choice">
        <input type="radio" name="rel-action" value="release_pr" ${plan.action === 'release_pr' ? 'checked' : ''}>
        <div>
          <div class="rel-mode-title">${esc(t('rel.mode.pr.title'))}</div>
          <div class="rel-mode-desc">${esc(t('rel.mode.pr.desc'))}</div>
        </div>
      </label>
      <label class="rel-mode-choice">
        <input type="radio" name="rel-action" value="run_script" ${plan.action === 'run_script' ? 'checked' : ''}>
        <div>
          <div class="rel-mode-title">${esc(t('rel.mode.script.title'))}</div>
          <div class="rel-mode-desc mono">${esc(hasScript ? plan.config.script : t('rel.mode.script.configure'))}</div>
        </div>
      </label>
    </div>
    ${renderScriptStudio(plan)}
    <label class="field-label">
      <span>${esc(t('rel.notesLabel'))}</span>
      <textarea id="rel-notes-input" class="input-control mono rel-notes" rows="4">${esc(plan.notes || '')}</textarea>
    </label>
    ${blockersHtml}
    ${warningsHtml}
    ${stepsHtml}
    <div class="rel-actions">
      <button type="button" class="btn emerald" id="rel-apply-btn" ${canApplyRelease(plan) ? '' : 'disabled'}>${esc(releaseActionLabel(plan))}</button>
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
        box.innerHTML = `<div><strong>${esc(res.message)}</strong></div>${stepsHtml}${res.url ? `<div class="mono">${esc(res.url)}</div>` : ''}${res.output ? `<pre class="rel-output mono">${esc(res.output)}</pre>` : ''}`;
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
