// web/modules/local-test.js - Local Test Studio modal: Preset → Target → Plan → Run/Stop with Setup Wizard & AI Prompt
import { state, el } from './state.js';
import { apiCall } from './api.js';
import { esc, showToast, runWithBtnBusy, appConfirm } from './utils.js';
import { t } from './i18n.js';

const view = {
  stack: '', preset: '', branch: '', plan: null, progress: null,
  setupOpen: null, seq: 0, pollTimer: null, onApply: null,
};

function stopPolling() {
  if (view.pollTimer) {
    clearInterval(view.pollTimer);
    view.pollTimer = null;
  }
}

export function resetLocalTestState() {
  stopPolling();
  view.stack = '';
  view.preset = '';
  view.branch = '';
  view.plan = null;
  view.progress = null;
  view.setupOpen = null;
  view.seq++;
}

/** Saf: proje henüz hiç localTest yapılandırması veya betiği taşımıyorsa kurulum bölümü açık gelir. */
export function shouldAutoExpandLocalTestSetup(plan) {
  return Boolean(plan && !plan.hasConfig && !plan.hasScript);
}

/** Saf: çalıştır düğmesi etkin mi? */
export function localTestRunEnabled(plan, progress) {
  return Boolean(plan && plan.canRun && plan.fingerprint && !(progress && progress.running));
}

/** Saf: ilerleme kutusunun renk tonu. */
export function localTestStatusTone(progress) {
  if (!progress) return '';
  if (progress.running) return 'running';
  if (progress.stopped) return 'warn';
  if (progress.done && (progress.error || progress.exitCode)) return 'danger';
  if (progress.done) return 'ok';
  return '';
}

function collectParamValues(rootEl, params = []) {
  const out = {};
  if (!rootEl || !Array.isArray(params)) return out;
  params.forEach((p) => {
    const input = rootEl.querySelector(`[data-lt-param="${p.key}"]`);
    if (!input) {
      out[p.key] = p.default || '';
      return;
    }
    out[p.key] = p.type === 'boolean' ? (input.checked ? 'true' : 'false') : String(input.value || '').trim();
  });
  return out;
}

async function planCall(stack, preset, branch) {
  if (state.offlineMode && window.LocalFallbackEngine?.localTestPlan) {
    return window.LocalFallbackEngine.localTestPlan(stack, preset, branch);
  }
  return apiCall('/api/local-test/plan', 'POST', { stack, preset, branch });
}

async function saveConfigCall(config) {
  if (state.offlineMode && window.LocalFallbackEngine?.saveLocalTestConfig) {
    return window.LocalFallbackEngine.saveLocalTestConfig(config);
  }
  return apiCall('/api/local-test/config', 'POST', { config });
}

async function setupApplyCall(stack, confirm) {
  if (state.offlineMode && window.LocalFallbackEngine?.applyLocalTestSetup) {
    return window.LocalFallbackEngine.applyLocalTestSetup(stack, confirm);
  }
  return apiCall('/api/local-test/setup/apply', 'POST', { stack, confirm });
}

async function startCall(preset, branch, confirm, params) {
  if (state.offlineMode && window.LocalFallbackEngine?.startLocalTest) {
    return window.LocalFallbackEngine.startLocalTest(preset, branch, confirm, params);
  }
  return apiCall('/api/local-test/start', 'POST', { preset, branch, confirm, params });
}

async function stopCall() {
  if (state.offlineMode && window.LocalFallbackEngine?.stopLocalTest) {
    return window.LocalFallbackEngine.stopLocalTest();
  }
  return apiCall('/api/local-test/stop', 'POST', {});
}

async function progressCall() {
  if (state.offlineMode && window.LocalFallbackEngine?.localTestProgress) {
    return window.LocalFallbackEngine.localTestProgress();
  }
  return apiCall('/api/local-test/progress', 'GET');
}

function renderProgressHtml(prog) {
  if (!prog || (!prog.running && !prog.done)) return '';
  const tone = localTestStatusTone(prog);
  const title = prog.running
    ? `⏳ ${esc(t('lt.status.running').replace('{p}', prog.preset || 'test'))}`
    : (prog.stopped
      ? `■ ${esc(t('lt.status.stopped').replace('{p}', prog.preset || 'test'))}`
      : (prog.error || prog.exitCode
        ? `❌ ${esc(t('lt.status.failed').replace('{p}', prog.preset || 'test').replace('{code}', String(prog.exitCode || 1)))}`
        : `✓ ${esc(t('lt.status.passed').replace('{p}', prog.preset || 'test'))}`));
  const stepsHtml = (prog.steps || []).length
    ? `<ul class="rel-progress-list">${prog.steps.map((s) => {
      const ico = s.state === 'error' ? '❌' : (s.state === 'ok' ? '✓' : '⏳');
      const cls = s.state === 'error' ? 'danger' : (s.state === 'ok' ? 'ok' : 'running');
      return `<li class="rel-progress-item ${cls}"><span class="rel-progress-ico">${ico}</span><span class="rel-progress-time mono">${esc(s.time || '')}</span><span>${esc(s.text || '')}</span></li>`;
    }).join('')}</ul>`
    : '';
  const errHtml = (!prog.stopped && prog.error) ? `<div class="lt-err-line mono">${esc(prog.error)}</div>` : '';
  const logHtml = (prog.logLines || []).length
    ? `<pre class="rel-output rel-live-log mono">${esc(prog.logLines.join('\n'))}</pre>`
    : '';
  return `<div class="rel-result ${tone}"><div class="rel-progress-head"><strong>${title}</strong></div>${stepsHtml}${errHtml}${logHtml}</div>`;
}

function repaintProgress() {
  const box = document.getElementById('lt-output');
  if (!box) return;
  const html = renderProgressHtml(view.progress);
  box.hidden = !html;
  box.innerHTML = html;
  const pre = box.querySelector('.rel-live-log');
  if (pre) pre.scrollTop = pre.scrollHeight;

  const runBtn = document.getElementById('lt-run-btn');
  const stopBtn = document.getElementById('lt-stop-btn');
  const running = Boolean(view.progress && view.progress.running);
  if (runBtn) runBtn.disabled = !localTestRunEnabled(view.plan, view.progress);
  if (stopBtn) stopBtn.disabled = !running;
}

function startPolling() {
  if (state.offlineMode || view.pollTimer) return;
  view.pollTimer = setInterval(async () => {
    try {
      const prog = await progressCall();
      view.progress = prog;
      repaintProgress();
      if (!prog || !prog.running) stopPolling();
    } catch {
      // transient polling error ignored
    }
  }, 400);
}

async function copyAIPrompt(plan) {
  if (!plan || !plan.aiPrompt) return;
  try {
    await navigator.clipboard.writeText(plan.aiPrompt);
    showToast(t('lt.setup.copied'), 'ok');
  } catch {
    showToast(t('lt.setup.copyFail'), 'warn');
  }
}

function renderSetupSection(plan) {
  const needsSetup = shouldAutoExpandLocalTestSetup(plan);
  const open = view.setupOpen === null ? needsSetup : Boolean(view.setupOpen);
  const badgeCls = needsSetup ? 'warn' : 'ok';
  const badgeText = needsSetup ? t('lt.setup.needed') : t('lt.setup.ready');
  const stackOpts = [
    ['go', 'Go'],
    ['node', 'Node.js'],
    ['python', 'Python'],
    ['rust', 'Rust'],
    ['generic', t('rel.setup.stack.generic')],
  ].map(([val, lbl]) => `<option value="${val}" ${plan.stack === val ? 'selected' : ''}>${esc(lbl)}</option>`).join('');
  const filesHtml = (plan.setupFiles || []).map((f) => {
    const lbl = f.action === 'create' ? t('rel.setup.file.create') : (f.action === 'update' ? t('rel.setup.file.update') : t('rel.setup.file.keep'));
    const tone = f.action === 'create' ? 'ok' : (f.action === 'update' ? 'warn' : '');
    const preview = f.content
      ? `<details class="rel-setup-file-pre"><summary>${esc(t('rel.setup.preview'))}</summary><pre class="rel-output mono">${esc(f.content)}</pre></details>`
      : '';
    return `<div class="rel-setup-file">
      <div class="rel-setup-file-head">
        <code class="mono">${esc(f.path)}</code>
        <span class="chip ${tone} sm">${esc(lbl)}</span>
      </div>
      <div class="rel-setup-file-summary">${esc(f.summary || '')}</div>
      ${preview}
    </div>`;
  }).join('');
  const writable = (plan.setupFiles || []).filter((f) => f.action === 'create' || f.action === 'update').length;
  const allPresent = writable === 0;
  return `
    <details class="rel-setup-details" id="lt-setup-details"${open ? ' open' : ''}>
      <summary class="rel-setup-summary">
        <span class="rel-setup-sum-left">
          <span>${esc(t('lt.setup.title'))}</span>
          <span class="chip ${badgeCls} sm">${esc(badgeText)}</span>
        </span>
        <button type="button" class="btn ghost sm" id="lt-setup-copy-quick">${esc(t('rel.setup.copyQuick'))}</button>
      </summary>
      <div class="rel-setup-body">
        <div class="rel-setup-controls">
          <label class="rel-inline-field">
            <span class="rel-field-lbl">${esc(t('rel.setup.stack'))}</span>
            <select id="lt-setup-stack" class="select-control sm">${stackOpts}</select>
          </label>
        </div>
        <div class="rel-setup-files">${filesHtml}</div>
        ${allPresent ? `<div class="rel-hint">${esc(t('lt.setup.allPresent'))}</div>` : ''}
        <div class="rel-setup-actions">
          <button type="button" class="btn primary sm" id="lt-setup-apply-btn" ${plan.setupReady && plan.setupFingerprint ? '' : 'disabled'}>${esc(t('rel.setup.apply'))}</button>
          <button type="button" class="btn ghost sm" id="lt-setup-copy-prompt-btn">${esc(t('rel.setup.copyPrompt'))}</button>
        </div>
        <details class="rel-setup-prompt-details">
          <summary>${esc(t('rel.setup.promptPreview'))}</summary>
          <pre class="rel-setup-prompt mono">${esc(plan.aiPrompt || '')}</pre>
        </details>
      </div>
    </details>
  `;
}

function renderPlan(plan) {
  const host = el['local-test-body'];
  if (!host) return;
  if (!plan) {
    host.innerHTML = `<div class="empty-detail">${esc(t('lt.loading'))}</div>`;
    return;
  }
  const cfg = plan.config || {};
  const presets = cfg.presets || [];
  const discovered = plan.discoveredScripts || [];
  const scriptVal = cfg.script || discovered.find((s) => /local-test|dene/i.test(s)) || '';
  const running = Boolean(view.progress && view.progress.running);

  const presetsHtml = presets.map((p) => {
    const active = p.id === plan.selectedPreset;
    return `<button type="button" class="rail-track-pill lt-preset-pill${active ? ' active' : ''}" role="tab" aria-selected="${active}" data-lt-preset="${esc(p.id)}">${esc(p.label || p.id)}</button>`;
  }).join('');

  const branchOpts = [`<option value="" ${!plan.selectedBranch ? 'selected' : ''}>${esc(t('lt.target.workingTree'))}</option>`]
    .concat((plan.availableBranches || []).map((b) => `<option value="${esc(b)}" ${plan.selectedBranch === b ? 'selected' : ''}>${esc(b)}</option>`))
    .join('');

  const scriptOpts = discovered.map((s) => `<option value="${esc(s)}" ${scriptVal === s ? 'selected' : ''}>${esc(s)}</option>`).join('');

  const params = cfg.params || [];
  const textParams = params.filter((p) => p.type !== 'boolean');
  const boolParams = params.filter((p) => p.type === 'boolean');
  const textHtml = textParams.length
    ? `<div class="rel-text-params">${textParams.map((p) => `<label class="rel-inline-field" title="${esc(p.key)}"><span class="rel-field-lbl">${esc(p.label)}</span><input type="text" class="input-control mono sm" data-lt-param="${esc(p.key)}" value="${esc(p.default || '')}"></label>`).join('')}</div>`
    : '';
  const boolHtml = boolParams.length
    ? `<div class="rel-bool-strip">${boolParams.map((p) => `<label class="rel-param-check" title="${esc(p.key)}"><input type="checkbox" data-lt-param="${esc(p.key)}" ${p.default === 'true' ? 'checked' : ''}><span>${esc(p.label)}</span></label>`).join('')}</div>`
    : '';

  const blockersHtml = (plan.blockers || []).length
    ? `<div class="rel-box warn"><ul>${plan.blockers.map((b) => `<li>${esc(b)}</li>`).join('')}</ul></div>`
    : '';

  host.innerHTML = `
    <div class="lt-top-row">
      <div class="lt-presets" role="tablist" aria-label="${esc(t('lt.preset.label'))}">${presetsHtml}</div>
      <label class="rel-inline-field lt-target-field">
        <span class="rel-field-lbl">${esc(t('lt.target.label'))}</span>
        <select id="lt-branch-select" class="select-control mono sm">${branchOpts}</select>
      </label>
    </div>
    <div class="rel-script-studio">
      <div class="rel-script-bar">
        <span class="rel-script-title">${esc(t('lt.script.title'))}</span>
        ${discovered.length ? `<select id="lt-script-select" class="select-control mono sm rel-script-sel"><option value="">— ${esc(t('rel.script.choose'))} —</option>${scriptOpts}</select>` : ''}
        <input type="text" id="lt-script-path" class="input-control mono sm rel-script-inp" value="${esc(scriptVal)}" placeholder="./scripts/local-test.sh" autocomplete="off">
        <button type="button" class="btn ghost sm" id="lt-save-cfg-btn">${esc(t('rel.script.saveBtn'))}</button>
      </div>
      ${textHtml}${boolHtml}
    </div>
    ${blockersHtml}
    <div class="rel-footer-bar">
      <div class="rel-steps-inline mono">${esc(plan.commandPreview || t('lt.noCommand'))}</div>
      <div class="lt-run-actions">
        <button type="button" class="btn emerald sm" id="lt-run-btn" ${localTestRunEnabled(plan, view.progress) ? '' : 'disabled'}>${esc(t('lt.run.btn'))}</button>
        <button type="button" class="btn danger sm" id="lt-stop-btn" ${running ? '' : 'disabled'}>${esc(t('lt.stop.btn'))}</button>
      </div>
    </div>
    <div id="lt-output" hidden></div>
    ${renderSetupSection(plan)}
  `;

  host.querySelectorAll('button[data-lt-preset]').forEach((btn) => {
    btn.addEventListener('click', () => {
      view.preset = btn.dataset.ltPreset || '';
      refreshLocalTestPlan();
    });
  });

  host.querySelector('#lt-branch-select')?.addEventListener('change', (ev) => {
    view.branch = ev.currentTarget.value || '';
    refreshLocalTestPlan();
  });

  const sel = host.querySelector('#lt-script-select');
  const pathInput = host.querySelector('#lt-script-path');
  sel?.addEventListener('change', () => {
    if (sel.value && pathInput) pathInput.value = sel.value;
  });

  const saveBtn = host.querySelector('#lt-save-cfg-btn');
  saveBtn?.addEventListener('click', async () => {
    const nextCfg = { ...(plan.config || {}), script: (pathInput?.value || '').trim() };
    await runWithBtnBusy(saveBtn, '💾 ...', async () => {
      try {
        const nextPlan = await saveConfigCall(nextCfg);
        view.plan = nextPlan;
        renderPlan(nextPlan);
        showToast(t('lt.script.saved'), 'ok');
      } catch (err) {
        showToast(err.message, 'danger');
      }
    });
  });

  const runBtn = host.querySelector('#lt-run-btn');
  runBtn?.addEventListener('click', async () => {
    if (!localTestRunEnabled(view.plan, view.progress)) return;
    const params = collectParamValues(host, view.plan.config?.params);
    try {
      const prog = await startCall(view.plan.selectedPreset, view.plan.selectedBranch, view.plan.fingerprint, params);
      view.progress = prog;
      repaintProgress();
      if (prog && prog.running) startPolling();
    } catch (err) {
      showToast(err.message, 'danger');
    }
  });

  const stopBtn = host.querySelector('#lt-stop-btn');
  stopBtn?.addEventListener('click', async () => {
    try {
      const prog = await stopCall();
      view.progress = prog;
      repaintProgress();
    } catch (err) {
      showToast(err.message, 'warn');
    }
  });

  const det = host.querySelector('#lt-setup-details');
  det?.addEventListener('toggle', () => { view.setupOpen = det.open; });
  host.querySelector('#lt-setup-copy-quick')?.addEventListener('click', (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    copyAIPrompt(view.plan);
  });
  host.querySelector('#lt-setup-copy-prompt-btn')?.addEventListener('click', () => copyAIPrompt(view.plan));
  host.querySelector('#lt-setup-stack')?.addEventListener('change', (ev) => {
    view.stack = ev.currentTarget.value || '';
    refreshLocalTestPlan();
  });

  const applySetupBtn = host.querySelector('#lt-setup-apply-btn');
  applySetupBtn?.addEventListener('click', async () => {
    const p = view.plan;
    if (!p || !p.setupReady || !p.setupFingerprint) return;
    const toWrite = (p.setupFiles || []).filter((f) => f.action === 'create' || f.action === 'update').map((f) => f.path);
    const ok = await appConfirm(`${t('rel.setup.confirmIntro')}\n\n• ${toWrite.join('\n• ')}`, {
      title: t('lt.setup.confirmTitle'),
      okLabel: t('rel.setup.confirmOk'),
    });
    if (!ok) return;
    await runWithBtnBusy(applySetupBtn, t('rel.setup.applying'), async () => {
      try {
        const res = await setupApplyCall(p.stack, p.setupFingerprint);
        if (res.snapshot && view.onApply) view.onApply(res.snapshot);
        showToast(res.message || '✓ Local test setup completed', 'ok');
        view.setupOpen = false;
        await refreshLocalTestPlan();
      } catch (err) {
        showToast(err.message, 'danger');
      }
    });
  });

  repaintProgress();
}

export async function refreshLocalTestPlan() {
  const mySeq = ++view.seq;
  try {
    const plan = await planCall(view.stack, view.preset, view.branch);
    if (mySeq !== view.seq) return;
    view.plan = plan;
    if (!view.stack && plan?.stack) view.stack = plan.stack;
    if (!view.preset && plan?.selectedPreset) view.preset = plan.selectedPreset;
    renderPlan(plan);
  } catch (err) {
    if (mySeq !== view.seq) return;
    const host = el['local-test-body'];
    if (host) host.innerHTML = `<div class="rel-box danger">${esc(err.message)}</div>`;
  }
}

async function resumeProgress() {
  try {
    const prog = await progressCall();
    if (prog && (prog.running || prog.done)) {
      view.progress = prog;
      repaintProgress();
      if (prog.running) startPolling();
    }
  } catch {
    // ignore
  }
}

export function openLocalTestModal(onApply) {
  if (!el['local-test-modal']) return;
  view.onApply = onApply;
  view.plan = null;
  el['local-test-modal'].hidden = false;
  renderPlan(null);
  refreshLocalTestPlan();
  resumeProgress();
}

export function closeLocalTestModal() {
  stopPolling();
  if (el['local-test-modal']) el['local-test-modal'].hidden = true;
}
