// web/modules/release.js - Release Studio modal: Plan → Fingerprint Confirm → Apply (Tag & Release / Release PR / Visual Custom Script)
import { state, el } from './state.js';
import { apiCall } from './api.js';
import { esc, showToast, runWithBtnBusy, appConfirm } from './utils.js';
import { t, getLang } from './i18n.js';
import { buildCIFailurePrompt } from './dock.js';

const view = {
  version: '', action: '', channel: '', plan: null, seq: 0, onApply: null,
  running: null, progress: null, lastResult: null, watchTimer: null,
  setupPlan: null, setupStack: '', setupStyle: 'tag_workflow', setupOpen: null, setupSeq: 0,
};

export function resetReleaseState() {
  if (view.watchTimer) {
    clearInterval(view.watchTimer);
    view.watchTimer = null;
  }
  view.running = null;
  view.progress = null;
  view.lastResult = null;
  view.plan = null;
  view.setupPlan = null;
  view.setupStack = '';
  view.setupStyle = 'tag_workflow';
  view.setupOpen = null;
  view.setupSeq++;
  view.seq++;
}

/** Saf: proje henüz hiç Release yapılandırması (`.gitarc.json`, release workflow veya betik) taşımıyorsa kurulum sihirbazı açık gelir. */
export function shouldAutoExpandReleaseSetup(setupPlan) {
  return Boolean(setupPlan && !setupPlan.hasConfig && !setupPlan.hasReleaseWorkflow && !setupPlan.hasReleaseScript);
}

/** Saf: kurulum sihirbazı uygulama düğmesinin durumu. */
export function releaseSetupApplyModel(setupPlan) {
  const files = Array.isArray(setupPlan?.files) ? setupPlan.files : [];
  const writableCount = files.filter((f) => f.action === 'create' || f.action === 'update').length;
  const allPresent = Boolean(setupPlan && writableCount === 0 && (setupPlan.blockers || []).length === 0);
  const enabled = Boolean(setupPlan && setupPlan.ready && setupPlan.fingerprint && writableCount > 0);
  return { enabled, writableCount, allPresent };
}

/** Saf: kurulum önizlemesindeki dosya eylem rozeti. */
export function releaseSetupFileBadge(action) {
  if (action === 'create') return { label: t('rel.setup.file.create'), tone: 'ok' };
  if (action === 'update') return { label: t('rel.setup.file.update'), tone: 'warn' };
  return { label: t('rel.setup.file.keep'), tone: '' };
}

export function canApplyRelease(plan) {
  return Boolean(plan && plan.ready && plan.fingerprint);
}

/** Saf: uygula düğmesi etkin mi? Bir release SÜRERKEN (modal kapatılıp açılsa da) düğme kilitlidir: ikinci release başlatılamaz. */
export function releaseApplyEnabled(plan, running) {
  return canApplyRelease(plan) && !running;
}

/** Saf: "Durdur & Sil" yalnızca TASLAK sürümde ya da sürmekte olan bir release'te sunulur; yayınlanmış sürümde asla. */
export function rollbackTarget(rel, running) {
  if (running && running.version) return running.version;
  if (rel && rel.tag && rel.state === 'DRAFT') return rel.tag;
  return '';
}

/** Saf: "Yeniden Kes" yalnızca CI'ı DÜŞMÜŞ TASLAK sürümde sunulur (yayınlanmış ya da süren sürümde asla). */
export function recutTarget(rel, running) {
  if (running && running.version) return '';
  if (rel && rel.tag && rel.state === 'DRAFT' && String(rel.ciState || '').toUpperCase() === 'FAILURE') return rel.tag;
  return '';
}

/** Saf: sürüm etiketinin kanalı. `-beta.2` → soneki "beta" olan kanal; ön-sürüm eki yoksa kararlı kanal; bilinmiyorsa ''. */
export function channelForTag(tag, plan) {
  const channels = Array.isArray(plan?.channels) ? plan.channels : [];
  if (channels.length < 2) return '';
  const m = /^v\d+\.\d+\.\d+-([0-9A-Za-z-]+)(?:\.[0-9A-Za-z-]+)*$/.exec(String(tag || ''));
  if (!m) return plan.stableChannel || '';
  const hit = channels.find((c) => !c.stable && c.suffix === m[1]);
  return hit ? hit.name : '';
}

/** Saf: kesimden önce "hangi commit'ten kesilecek" satırı (kısa SHA + konu; commit zaten etiketliyse onu da söyler). */
export function releaseCutLine(plan) {
  if (!plan) return '';
  const sha = plan.tipSha ? plan.tipSha.slice(0, 7) : (plan.headSha || '');
  if (!sha) return '';
  const subject = plan.tipSubject ? ` · ${plan.tipSubject}` : '';
  const tagged = (plan.tipTags || []).length ? ` (${t('rel.cut.tagged').replace('{tags}', plan.tipTags.join(', '))})` : '';
  return t('rel.cut.line').replace('{sha}', sha).replace('{subject}', `${subject}${tagged}`);
}

/** Saf: engelleri gerçek hata, "sürüm az önce kesildi" ve "güncel commit zaten etiketli" bilgisi olarak ayırır. Düğme yine kilitli kalır; yalnızca sunum değişir. */
export function releaseBlockerView(plan) {
  const all = Array.isArray(plan?.blockers) ? plan.blockers : [];
  const notes = plan?.alreadyCut && Array.isArray(plan.cutNotes) ? plan.cutNotes : [];
  let blockers = all.filter((b) => !notes.includes(b));
  let tipTagged = '';
  let tipTaggedCiRunning = false;
  if (!plan?.alreadyCut && plan?.tipAlreadyTagged && plan?.tipTaggedNote && blockers.includes(plan.tipTaggedNote)) {
    tipTagged = plan.tipTaggedNote;
    blockers = blockers.filter((b) => b !== tipTagged);
    if (plan.mainCIState === 'RUNNING') {
      const rest = [];
      for (const b of blockers) {
        if (b.includes('CI testleri hâlâ koşuyor')) {
          tipTaggedCiRunning = true;
        } else {
          rest.push(b);
        }
      }
      blockers = rest;
    }
  }
  return { blockers, notes, tipTagged, tipTaggedCiRunning };
}

export function releaseActionLabel(plan) {
  if (!plan) return t('rel.apply.default');
  const bv = releaseBlockerView(plan);
  if (!plan.ready && plan.alreadyCut && bv.blockers.length === 0) return t('rel.apply.cut');
  if (!plan.ready && bv.tipTagged && bv.blockers.length === 0) return t('rel.apply.waitingCommits');
  if (!plan.ready) return t('rel.apply.blocked');
  if (plan.action === 'release_pr') return `${t('rel.apply.pr')} (${plan.version})`;
  if (plan.action === 'run_script') return `${t('rel.apply.script')} (${plan.version})`;
  return `${t('rel.apply.tag')} (${plan.version})`;
}

/** Saf: kanal seçicinin düğmeleri. İki kanaldan azsa boş (seçici gösterilmez). Kararlı kanal ilk gelir. */
export function channelPickerModel(plan) {
  const channels = Array.isArray(plan?.channels) ? plan.channels : [];
  if (channels.length < 2) return [];
  return channels.map((c) => ({
    name: c.name,
    stable: Boolean(c.stable),
    active: c.name === plan.channel,
    suffix: c.suffix || '',
    tip: c.tip || '',
  }));
}

export function releaseStatusSummary(plan) {
  if (!plan) return '';
  const isTr = getLang() === 'tr';
  const latest = plan.latestTag || (isTr ? 'henüz tag yok' : 'no tags yet');
  if (plan.channel) {
    const tip = plan.tipSha ? plan.tipSha.slice(0, 7) : (plan.headSha || '—');
    return isTr
      ? `Son kararlı tag: ${latest} · ${plan.channel} ucu: ${tip}`
      : `Latest stable tag: ${latest} · ${plan.channel} tip: ${tip}`;
  }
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

async function planCall(version, action, channel = '') {
  if (state.offlineMode && window.LocalFallbackEngine?.releasePlan) {
    return window.LocalFallbackEngine.releasePlan(version, action, channel);
  }
  return apiCall('/api/release/plan', 'POST', { version, action, channel });
}

async function saveConfigCall(config) {
  if (state.offlineMode && window.LocalFallbackEngine?.saveReleaseConfig) {
    return window.LocalFallbackEngine.saveReleaseConfig(config);
  }
  return apiCall('/api/release/config', 'POST', { config });
}

async function applyCall(version, action, notes, confirm, params, channel = '') {
  if (state.offlineMode && window.LocalFallbackEngine?.applyRelease) {
    return window.LocalFallbackEngine.applyRelease(version, action, notes, confirm, params, channel);
  }
  return apiCall('/api/release/apply', 'POST', { version, action, notes, confirm, params, channel });
}

async function setupPlanCall(stack, style) {
  if (state.offlineMode && window.LocalFallbackEngine?.releaseSetupPlan) {
    return window.LocalFallbackEngine.releaseSetupPlan(stack, style);
  }
  return apiCall('/api/release/setup/plan', 'POST', { stack, style });
}

async function setupApplyCall(stack, style, confirm) {
  if (state.offlineMode && window.LocalFallbackEngine?.applyReleaseSetup) {
    return window.LocalFallbackEngine.applyReleaseSetup(stack, style, confirm);
  }
  return apiCall('/api/release/setup/apply', 'POST', { stack, style, confirm });
}

function renderReleaseSetupHtml(sp) {
  if (!sp) return '';
  const needsSetup = shouldAutoExpandReleaseSetup(sp);
  const open = view.setupOpen === null ? needsSetup : Boolean(view.setupOpen);
  const model = releaseSetupApplyModel(sp);
  const badgeCls = needsSetup ? 'warn' : 'ok';
  const badgeText = needsSetup ? t('rel.setup.badge.needed') : t('rel.setup.badge.ready');
  const stackOpts = [
    ['go', 'Go'],
    ['node', 'Node.js'],
    ['python', 'Python'],
    ['rust', 'Rust'],
    ['generic', t('rel.setup.stack.generic')],
  ].map(([val, lbl]) => `<option value="${val}" ${sp.stack === val ? 'selected' : ''}>${esc(lbl)}</option>`).join('');
  const styleOpts = [
    ['tag_workflow', t('rel.setup.style.tag')],
    ['custom_script', t('rel.setup.style.script')],
  ].map(([val, lbl]) => `<option value="${val}" ${sp.style === val ? 'selected' : ''}>${esc(lbl)}</option>`).join('');
  const filesHtml = (sp.files || []).map((f) => {
    const b = releaseSetupFileBadge(f.action);
    const preview = f.content
      ? `<details class="rel-setup-file-pre"><summary>${esc(t('rel.setup.preview'))}</summary><pre class="rel-output mono">${esc(f.content)}</pre></details>`
      : '';
    return `<div class="rel-setup-file">
      <div class="rel-setup-file-head">
        <code class="mono">${esc(f.path)}</code>
        <span class="chip ${b.tone} sm">${esc(b.label)}</span>
      </div>
      <div class="rel-setup-file-summary">${esc(f.summary || '')}</div>
      ${preview}
    </div>`;
  }).join('');
  const blockersHtml = (sp.blockers || []).length
    ? `<div class="rel-box danger"><ul>${sp.blockers.map((b) => `<li>${esc(b)}</li>`).join('')}</ul></div>`
    : '';
  const hintHtml = model.allPresent
    ? `<div class="rel-hint">${esc(t('rel.setup.allPresent'))}</div>`
    : '';
  return `
    <details class="rel-setup-details" id="rel-setup-details"${open ? ' open' : ''}>
      <summary class="rel-setup-summary">
        <span class="rel-setup-sum-left">
          <span>${esc(t('rel.setup.title'))}</span>
          <span class="chip ${badgeCls} sm">${esc(badgeText)}</span>
        </span>
        <button type="button" class="btn ghost sm" id="rel-setup-copy-quick">${esc(t('rel.setup.copyQuick'))}</button>
      </summary>
      <div class="rel-setup-body">
        <div class="rel-setup-controls">
          <label class="rel-inline-field">
            <span class="rel-field-lbl">${esc(t('rel.setup.stack'))}</span>
            <select id="rel-setup-stack" class="select-control sm">${stackOpts}</select>
          </label>
          <label class="rel-inline-field">
            <span class="rel-field-lbl">${esc(t('rel.setup.style'))}</span>
            <select id="rel-setup-style" class="select-control sm">${styleOpts}</select>
          </label>
        </div>
        <div class="rel-setup-files">${filesHtml}</div>
        ${blockersHtml}
        ${hintHtml}
        <div class="rel-setup-actions">
          <button type="button" class="btn primary sm" id="rel-setup-apply-btn" ${model.enabled ? '' : 'disabled'}>${esc(t('rel.setup.apply'))}</button>
          <button type="button" class="btn ghost sm" id="rel-setup-copy-prompt-btn">${esc(t('rel.setup.copyPrompt'))}</button>
        </div>
        <details class="rel-setup-prompt-details">
          <summary>${esc(t('rel.setup.promptPreview'))}</summary>
          <pre class="rel-setup-prompt mono">${esc(sp.aiPrompt || '')}</pre>
        </details>
      </div>
    </details>
  `;
}

async function copySetupPrompt(sp) {
  if (!sp || !sp.aiPrompt) return;
  try {
    await navigator.clipboard.writeText(sp.aiPrompt);
    showToast(t('rel.setup.copied'), 'ok');
  } catch {
    showToast(t('rel.setup.copyFail'), 'warn');
  }
}

function wireReleaseSetupEvents(slot) {
  if (!slot) return;
  const det = slot.querySelector('#rel-setup-details');
  det?.addEventListener('toggle', () => {
    view.setupOpen = det.open;
  });
  slot.querySelector('#rel-setup-copy-quick')?.addEventListener('click', (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    copySetupPrompt(view.setupPlan);
  });
  slot.querySelector('#rel-setup-copy-prompt-btn')?.addEventListener('click', () => {
    copySetupPrompt(view.setupPlan);
  });
  slot.querySelector('#rel-setup-stack')?.addEventListener('change', (ev) => {
    view.setupStack = ev.currentTarget.value || '';
    refreshReleaseSetup();
  });
  slot.querySelector('#rel-setup-style')?.addEventListener('change', (ev) => {
    view.setupStyle = ev.currentTarget.value || 'tag_workflow';
    refreshReleaseSetup();
  });
  slot.querySelector('#rel-setup-apply-btn')?.addEventListener('click', async (ev) => {
    const sp = view.setupPlan;
    const model = releaseSetupApplyModel(sp);
    if (!model.enabled) return;
    const toWrite = (sp.files || []).filter((f) => f.action === 'create' || f.action === 'update').map((f) => f.path);
    const ok = await appConfirm(`${t('rel.setup.confirmIntro')}\n\n• ${toWrite.join('\n• ')}`, {
      title: t('rel.setup.confirmTitle'),
      okLabel: t('rel.setup.confirmOk'),
    });
    if (!ok) return;
    const btn = ev.currentTarget;
    await runWithBtnBusy(btn, t('rel.setup.applying'), async () => {
      try {
        const res = await setupApplyCall(sp.stack, sp.style, sp.fingerprint);
        if (res.snapshot && view.onApply) view.onApply(res.snapshot);
        showToast(res.message || '✓ Release setup completed', 'ok');
        if (res.plan) {
          view.plan = res.plan;
          view.action = res.plan.action || view.action;
        }
        view.setupOpen = false;
        await Promise.all([refreshReleasePlan(), refreshReleaseSetup()]);
      } catch (err) {
        showToast(err.message, 'danger');
      }
    });
  });
}

function paintReleaseSetupSlot() {
  const slot = document.getElementById('rel-setup-slot');
  if (!slot) return;
  slot.innerHTML = renderReleaseSetupHtml(view.setupPlan);
  wireReleaseSetupEvents(slot);
}

export async function refreshReleaseSetup() {
  const mySeq = ++view.setupSeq;
  try {
    const sp = await setupPlanCall(view.setupStack, view.setupStyle);
    if (mySeq !== view.setupSeq) return;
    view.setupPlan = sp;
    if (!view.setupStack && sp?.stack) view.setupStack = sp.stack;
    if (sp?.style) view.setupStyle = sp.style;
    paintReleaseSetupSlot();
  } catch {
    // kurulum önerisi ana Release akışını asla engellemez
  }
}

function renderChannelPicker(plan) {
  const items = channelPickerModel(plan);
  if (!items.length) return '';
  const pills = items.map((c) => `
      <button type="button" class="rail-track-pill rel-channel-pill${c.active ? ' active' : ''}" role="tab" aria-selected="${c.active}" data-rel-channel="${esc(c.name)}" title="${esc(c.stable ? t('rel.channel.stableHint') : t('rel.channel.preHint').replace('{suffix}', c.suffix))}">
        ${c.active ? '● ' : ''}${esc(c.name)}<span class="rel-channel-kind">${esc(c.stable ? t('rel.channel.stable') : t('rel.channel.pre'))}</span>
      </button>`).join('');
  return `<div class="rel-channels" role="tablist" aria-label="${esc(t('rel.channel.label'))}"><span class="rel-field-lbl">${esc(t('rel.channel.label'))}</span>${pills}</div>`;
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

/** 4 adımlı canlı sürüm boru hattı modeli (saf, testlenebilir):
 *  1. Release / Changelog PR & Testleri → 2. Ana Dal CI → 3. Tag Actions → 4. Release Yayında/Hazır. */
export function buildReleasePipelineModel(snap) {
  const repo = snap?.repo || {};
  const def = repo.defaultBranch || 'main';
  const branches = snap?.branches || [];
  const rel = repo.latestRelease || null;
  const mainCI = repo.mainCI || null;

  const isRelBranch = (b) => {
    const n = String(b.name || '').toLowerCase();
    return n.startsWith('release/') || n.startsWith('chore/changelog-') || (b.longLived && n !== def.toLowerCase());
  };
  const openRelPR = branches.find((b) => b.state === 'open' && b.pr?.number > 0 && isRelBranch(b));
  const mergedRelPR = !openRelPR
    ? branches.filter((b) => b.state === 'merged' && b.pr?.number > 0 && isRelBranch(b)).sort((a, b) => (b.pr.number || 0) - (a.pr.number || 0))[0]
    : null;

  let step1 = { tone: '', icon: '•', label: '1. Release PR', detail: 'Aktif PR yok' };
  if (openRelPR) {
    const ci = String(openRelPR.pr?.ci?.state || '').toUpperCase();
    if (ci === 'FAILURE') step1 = { tone: 'danger', icon: '❌', label: `1. PR #${openRelPR.pr.number}`, detail: 'Testler başarısız' };
    else if (ci === 'RUNNING') step1 = { tone: 'warn', icon: '⏳', label: `1. PR #${openRelPR.pr.number}`, detail: 'Testler koşuyor' };
    else if (ci === 'SUCCESS') step1 = { tone: 'ok', icon: '✅', label: `1. PR #${openRelPR.pr.number}`, detail: 'Testler yeşil · Birleşmeye hazır' };
    else step1 = { tone: 'warn', icon: '🔀', label: `1. PR #${openRelPR.pr.number}`, detail: 'Açık (CI bilinmiyor)' };
  } else if (mergedRelPR) {
    step1 = { tone: 'ok', icon: '✅', label: `1. PR #${mergedRelPR.pr.number}`, detail: `${def}'e birleşti` };
  }

  const mState = String(mainCI?.state || '').toUpperCase();
  let step2 = { tone: '', icon: '•', label: `2. ${def} CI`, detail: 'Bilinmiyor' };
  if (mState === 'SUCCESS') step2 = { tone: 'ok', icon: '✅', label: `2. ${def} CI`, detail: 'Testler geçti' };
  else if (mState === 'RUNNING') step2 = { tone: 'warn', icon: '⏳', label: `2. ${def} CI`, detail: 'Testler koşuyor' };
  else if (mState === 'FAILURE') step2 = { tone: 'danger', icon: '❌', label: `2. ${def} CI`, detail: 'Başarısız' };

  const rCI = String(rel?.ciState || '').toUpperCase();
  const checkCount = (rel?.checks || []).length;
  let step3 = { tone: '', icon: '•', label: '3. Actions', detail: 'Bekleniyor' };
  if (rCI === 'SUCCESS') step3 = { tone: 'ok', icon: '✅', label: '3. Actions', detail: checkCount > 0 ? `${checkCount} workflow yeşil` : 'Tamamlandı' };
  else if (rCI === 'RUNNING') step3 = { tone: 'warn', icon: '⏳', label: '3. Actions', detail: 'Paketler derleniyor' };
  else if (rCI === 'FAILURE') step3 = { tone: 'danger', icon: '❌', label: '3. Actions', detail: 'Derleme başarısız' };

  const assets = (rel?.assets || []).length;
  const tagLbl = rel?.tag || 'Release';
  let step4 = { tone: '', icon: '•', label: '4. Release', detail: 'Henüz yayın yok' };
  if (rel?.state === 'PUBLISHED') {
    step4 = { tone: 'ok', icon: '🚀', label: `4. ${tagLbl}`, detail: assets > 0 ? `Hazır (${assets} paket)` : 'Yayında & Hazır' };
  } else if (rel?.state === 'DRAFT') {
    step4 = { tone: 'warn', icon: '📝', label: `4. ${tagLbl}`, detail: assets > 0 ? `Taslak (${assets} paket)` : 'Taslak (Draft)' };
  } else if (rel?.tag) {
    step4 = { tone: '', icon: '🏷️', label: `4. ${tagLbl}`, detail: 'Tag oluşturuldu' };
  }

  const visible = Boolean(openRelPR || mergedRelPR || mainCI || rel);
  return { visible, steps: [step1, step2, step3, step4] };
}

export function renderReleasePipelineHtml(snap) {
  const m = buildReleasePipelineModel(snap);
  if (!m.visible) return '';
  return `<div class="rel-pipeline" aria-label="Sürüm boru hattı">${m.steps.map((s) => `
    <div class="rel-pipe-step ${s.tone}">
      <span class="rel-pipe-head">${s.icon} ${esc(s.label)}</span>
      <span class="rel-pipe-sub">${esc(s.detail)}</span>
    </div>`).join('')}</div>`;
}

function renderLatestReleaseBanner(rel) {
  if (!rel || !rel.tag) return '';
  const pipeHtml = renderReleasePipelineHtml(state.snapshot);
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
  const rollbackBtn = rollbackTarget(rel, null)
    ? `<button type="button" class="btn danger sm" id="rel-live-rollback" data-version="${esc(rel.tag)}" title="${esc(t('rel.rollback.tip'))}">🛑 ${esc(t('rel.rollback.btn'))}</button>`
    : '';
  const recutBtn = recutTarget(rel, view.running)
    ? `<button type="button" class="btn warn sm" id="rel-live-recut" data-version="${esc(rel.tag)}" title="${esc(t('rel.recut.tip'))}">♻️ ${esc(t('rel.recut.btn'))}</button>`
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
      ${pipeHtml}
      ${assetsHtml}
      ${(rerunBtn || aiBtn || openBtn || rollbackBtn || recutBtn) ? `<div class="rel-live-actions">${recutBtn}${rerunBtn}${aiBtn}${openBtn}${rollbackBtn}</div>` : ''}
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
  scopeEl.querySelector('#rel-live-rollback')?.addEventListener('click', (ev) => rollbackRelease(ev.currentTarget.dataset.version || '', ev.currentTarget));
  scopeEl.querySelector('#rel-live-recut')?.addEventListener('click', (ev) => recutRelease(ev.currentTarget.dataset.version || '', ev.currentTarget));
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
  const bv = releaseBlockerView(plan);
  const blockersHtml = bv.blockers.length
    ? `<div class="rel-box danger"><strong>${esc(t('rel.blockers'))}</strong><ul>${bv.blockers.map((b) => `<li>${esc(b)}</li>`).join('')}</ul></div>`
    : '';
  const cutDoneHtml = bv.notes.length
    ? `<div class="rel-box info"><strong>${esc(t('rel.cut.done').replace('{v}', plan.version))}</strong><div>${esc(t('rel.cut.done.hint'))}</div></div>`
    : '';
  const tipTagsText = (plan.tipTags || []).join(', ') || plan.latestTag || '';
  const tipTaggedHtml = bv.tipTagged
    ? `<div class="rel-box info"><strong>${esc(t('rel.tipTagged.title').replace('{tags}', tipTagsText))}</strong><div>${esc(t('rel.tipTagged.hint').replace('{v}', plan.version))}</div>${bv.tipTaggedCiRunning ? `<div>${esc(t('rel.tipTagged.ciRunning'))}</div>` : ''}</div>`
    : '';
  const warningsHtml = (plan.warnings || []).length
    ? `<div class="rel-box warn"><strong>${esc(t('rel.warnings'))}</strong><ul>${plan.warnings.map((w) => `<li>${esc(w)}</li>`).join('')}</ul></div>`
    : '';
  const stepsHtml = (plan.steps || []).length
    ? `<div class="rel-box"><strong>${esc(t('rel.steps'))}</strong><ul class="mono">${plan.steps.map((s) => `<li>${esc(s)}</li>`).join('')}</ul></div>`
    : '';

  host.innerHTML = `
    <div id="rel-live-banner-slot">${liveBannerHtml}</div>
    ${renderChannelPicker(plan)}
    <div class="rel-top-strip">
      <div class="rel-ver-group">
        <input type="text" id="rel-version-input" class="input-control mono sm rel-ver-inp" value="${esc(plan.version)}" placeholder="v0.10.1" aria-label="${esc(t('rel.versionLabel'))}" autocomplete="off">
        <div class="rel-bumps">
          <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedPatch)}">Patch ${esc(plan.suggestedPatch)}</button>
          <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedMinor)}">Minor ${esc(plan.suggestedMinor)}</button>
          <button type="button" class="btn ghost sm mono" data-bump="${esc(plan.suggestedMajor)}">Major ${esc(plan.suggestedMajor)}</button>
        </div>
      </div>
      <div class="rel-meta mono">${esc(releaseStatusSummary(plan))}${releaseCutLine(plan) ? `<br>${esc(releaseCutLine(plan))}` : ''}</div>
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
    ${cutDoneHtml}
    ${tipTaggedHtml}
    ${blockersHtml}
    ${warningsHtml}
    <div class="rel-footer-bar">
      <div class="rel-steps-inline mono">${esc((plan.steps || []).join(' · '))}</div>
      <button type="button" class="btn emerald sm" id="rel-apply-btn" ${releaseApplyEnabled(plan, view.running) ? '' : 'disabled'}>${esc(view.running ? t('rel.running') : releaseActionLabel(plan))}</button>
    </div>
    <div id="rel-setup-slot"></div>
    <div id="rel-result" class="rel-result" hidden></div>
  `;

  host.querySelectorAll('button[data-rel-channel]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const next = btn.dataset.relChannel || '';
      if (!next || next === view.channel) return;
      view.channel = next;
      view.version = ''; // kanal değişince sürüm önerisi o kanala göre yeniden hesaplanır
      refreshReleasePlan();
    });
  });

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
  paintReleaseSetupSlot();
  repaintResultBox();
}

export async function refreshReleasePlan() {
  const mySeq = ++view.seq;
  try {
    let plan = await planCall(view.version, view.action, view.channel);
    if (mySeq !== view.seq) return;
    // İki ya da daha çok kanal varsa kararlı kanal varsayılan seçilir (bulunulan dal/omurga karıştırılmaz).
    if (!view.channel && Array.isArray(plan.channels) && plan.channels.length > 1 && plan.stableChannel) {
      view.channel = plan.stableChannel;
      view.version = '';
      plan = await planCall('', view.action, view.channel);
      if (mySeq !== view.seq) return;
    }
    view.plan = plan;
    view.version = plan.version;
    view.action = plan.action;
    if (plan.channel) view.channel = plan.channel;
    renderPlan(plan);
  } catch (err) {
    if (mySeq !== view.seq) return;
    const host = el['release-body'];
    if (host) host.innerHTML = `<div class="rel-box danger">${esc(err.message)}</div>`;
  }
}

function renderLiveProgressHtml(prog, fallbackTitle) {
  const steps = prog?.steps || [];
  const logs = prog?.logLines || [];
  const head = prog?.dryRun
    ? `🧪 Dry-Run çalışıyor (${esc(prog?.version || '')})…`
    : `🚀 ${esc(fallbackTitle || 'Release çalışıyor…')}`;
  const listHtml = steps.length
    ? `<ul class="rel-progress-list">${steps.map((s) => {
        const ico = s.state === 'error' ? '❌' : (s.state === 'ok' ? '✓' : '⏳');
        const cls = s.state === 'error' ? 'danger' : (s.state === 'ok' ? 'ok' : 'running');
        return `<li class="rel-progress-item ${cls}"><span class="rel-progress-ico">${ico}</span><span class="rel-progress-time mono">${esc(s.time || '')}</span><span>${esc(s.text || '')}</span></li>`;
      }).join('')}</ul>`
    : `<div class="rel-progress-hint">Adımlar başlatılıyor…</div>`;
  const logHtml = logs.length
    ? `<pre class="rel-output rel-live-log mono">${esc(logs.join('\n'))}</pre>`
    : '';
  return `<div class="rel-progress-head"><strong>${head}</strong></div>${listHtml}${logHtml}`;
}

/** "Durdur & Sil": önce SALT OKUNUR plan (neler durdurulacak/silinecek), onayla uygulanır. Yayınlanmış sürüm asla silinmez (sunucu da reddeder). */
async function rollbackRelease(version, btnEl) {
  if (!version) return;
  if (state.offlineMode) { showToast(t('rel.rollback.offline'), 'warn'); return; }
  await runWithBtnBusy(btnEl, '⏳ ...', async () => {
    try {
      const plan = await apiCall('/api/release/rollback/plan', 'POST', { version });
      if (!plan.ready) {
        showToast(`${t('rel.rollback.blocked')}: ${(plan.blockers || []).join('; ')}`, 'warn');
        paintResult('danger', `<div><strong>${esc(t('rel.rollback.blocked'))}</strong></div><div>${esc((plan.blockers || []).join('; '))}</div>`);
        return;
      }
      const ok = await appConfirm(`${t('rel.rollback.intro').replace('{v}', version)}\n\n• ${(plan.actions || []).join('\n• ')}\n\n${t('rel.rollback.warn')}`, {
        title: t('rel.rollback.title').replace('{v}', version),
        okLabel: `🛑 ${t('rel.rollback.btn')}`,
      });
      if (!ok) return;
      const res = await apiCall('/api/release/rollback', 'POST', { version, confirm: plan.fingerprint });
      if (res.snapshot && view.onApply) view.onApply(res.snapshot);
      showToast(res.message || `✓ ${version}`, 'ok');
      view.lastResult = null;
      await refreshReleasePlan();
      paintResult('ok', `<div><strong>${esc(res.message || '')}</strong></div>`);
    } catch (err) {
      showToast(err.message, 'danger');
      paintResult('danger', esc(err.message));
    }
  });
}

/** "Yeniden Kes": başarısız TASLAĞI geri alır (Durdur & Sil ile aynı plan/parmak izi), sonra AYNI sürümü kanalın güncel ucundan keser.
 *  Tek onay: neyin silineceği ve nereden yeniden kesileceği birlikte gösterilir. Geri alma yarıda kalırsa kesim BAŞLAMAZ. */
async function recutRelease(version, btnEl) {
  if (!version) return;
  if (state.offlineMode) { showToast(t('rel.rollback.offline'), 'warn'); return; }
  await runWithBtnBusy(btnEl, '⏳ ...', async () => {
    try {
      const channel = channelForTag(version, view.plan);
      if ((view.plan?.channels || []).length > 1 && !channel) {
        showToast(t('rel.recut.noChannel'), 'warn');
        paintResult('danger', esc(t('rel.recut.noChannel')));
        return;
      }
      const rb = await apiCall('/api/release/rollback/plan', 'POST', { version });
      if (!rb.ready) {
        const why = (rb.blockers || []).join('; ');
        showToast(`${t('rel.recut.blocked')}: ${why}`, 'warn');
        paintResult('danger', `<div><strong>${esc(t('rel.recut.blocked'))}</strong></div><div>${esc(why)}</div>`);
        return;
      }
      let tip = '';
      try {
        const pv = await planCall('', view.action, channel);
        tip = `${(pv.tipSha || pv.headSha || '').slice(0, 7)}${pv.tipSubject ? ` · ${pv.tipSubject}` : ''}`.trim();
      } catch { /* uç bilgisi yalnızca bilgi içindir */ }
      const then = t('rel.recut.then').replace('{v}', version).replace('{ch}', channel || (view.plan?.channel || '')).replace('{tip}', tip || '—');
      const ok = await appConfirm(`${t('rel.recut.intro').replace('{v}', version)}\n\n• ${(rb.actions || []).join('\n• ')}\n\n${then}\n\n${t('rel.rollback.warn')}`, {
        title: t('rel.recut.title').replace('{v}', version),
        okLabel: `♻️ ${t('rel.recut.btn')}`,
      });
      if (!ok) return;
      const res = await apiCall('/api/release/rollback', 'POST', { version, confirm: rb.fingerprint });
      if (res.snapshot && view.onApply) view.onApply(res.snapshot);
      view.channel = channel || view.channel;
      view.version = version;
      view.lastResult = null;
      await refreshReleasePlan();
      const plan = view.plan;
      if (!plan || plan.version !== version || !canApplyRelease(plan)) {
        const why = (plan?.blockers || []).join('; ') || res.message || '';
        paintResult('danger', `<div><strong>${esc(t('rel.recut.stopped'))}</strong></div><div>${esc(why)}</div>`);
        return;
      }
      await applyShownRelease(document.getElementById('rel-apply-btn'));
    } catch (err) {
      showToast(err.message, 'danger');
      paintResult('danger', esc(err.message));
    }
  });
}

/** Sonuç kutusunu yazar ve bir sonraki yeniden çizimde (plan tazelenince) geri gelsin diye saklar. */
function paintResult(cls, html) {
  view.lastResult = { cls, html };
  const box = document.getElementById('rel-result');
  if (!box) return;
  box.hidden = false;
  box.className = `rel-result ${cls}`;
  box.innerHTML = html;
}

/** Yeniden çizimden sonra: sürüyorsa canlı ilerleme, bittiyse son sonuç yeniden gösterilir. */
function repaintResultBox() {
  const box = document.getElementById('rel-result');
  if (!box) return;
  if (view.running) {
    box.hidden = false;
    box.className = 'rel-result running';
    box.innerHTML = renderLiveProgressHtml(view.progress || { running: true, version: view.running.version, steps: [] }, `${view.running.version} ${t('rel.running.short')}`)
      + `<div class="rel-live-actions"><button type="button" class="btn danger sm" id="rel-progress-rollback" data-version="${esc(view.running.version)}">🛑 ${esc(t('rel.rollback.btn'))}</button></div>`;
    box.querySelector('#rel-progress-rollback')?.addEventListener('click', (ev) => rollbackRelease(ev.currentTarget.dataset.version || '', ev.currentTarget));
    const pre = box.querySelector('.rel-live-log');
    if (pre) pre.scrollTop = pre.scrollHeight;
    return;
  }
  if (view.lastResult) {
    box.hidden = false;
    box.className = `rel-result ${view.lastResult.cls}`;
    box.innerHTML = view.lastResult.html;
  }
}

/** Sunucuda süren bir release varsa (modal kapatılıp yeniden açıldıysa) kaldığı yerden gösterir; bitince planı tazeler. */
async function resumeRunningRelease() {
  if (state.offlineMode || view.watchTimer) return;
  let prog;
  try { prog = await apiCall('/api/release/progress', 'GET'); } catch { return; }
  if (!prog || !prog.running) return;
  view.running = { version: prog.version || '' };
  view.progress = prog;
  startProgressWatch();
  renderPlan(view.plan);
}

function startProgressWatch() {
  if (view.watchTimer) return;
  view.watchTimer = setInterval(async () => {
    let prog;
    try { prog = await apiCall('/api/release/progress', 'GET'); } catch { return; }
    if (prog && prog.running) {
      view.progress = prog;
      repaintResultBox();
      return;
    }
    clearInterval(view.watchTimer);
    view.watchTimer = null;
    const finished = view.running;
    view.running = null;
    view.progress = null;
    const err = prog && prog.error;
    view.lastResult = err
      ? { cls: 'danger', html: `<div><strong>${esc(finished?.version || '')}</strong></div><div>${esc(err)}</div>` }
      : { cls: 'ok', html: `<div><strong>✓ ${esc(finished?.version || '')} ${esc(t('rel.done.short'))}</strong></div>` };
    try {
      const snap = await apiCall('/api/snapshot');
      if (snap && view.onApply) view.onApply(snap);
    } catch { /* anlık görüntü sonra gelir */ }
    await refreshReleasePlan();
  }, 700);
}

async function applyShownRelease(btnEl, overrideParams = null) {
  const plan = view.plan;
  if (!canApplyRelease(plan)) return;
  const host = el['release-body'];
  const notes = document.getElementById('rel-notes-input')?.value ?? plan.notes ?? '';
  const params = overrideParams
    ? { ...overrideParams }
    : (plan.action === 'run_script' ? collectScriptParamValues(host, plan.config?.params) : {});
  const isDryRun = plan.action === 'run_script' && String(params.DRY_RUN || '').toLowerCase() === 'true';
  let dryRunSucceeded = false;

  view.lastResult = null;
  view.running = { version: plan.version };
  view.progress = { running: true, version: plan.version, dryRun: isDryRun, steps: [] };
  let applyFinished = false;
  await runWithBtnBusy(btnEl, isDryRun ? '🧪 Dry-Run...' : t('rel.applying'), async () => {
    let pollTimer = null;
    repaintResultBox();
    if (!state.offlineMode) {
      // Modal kapatılıp açılsa da sürer: yoklama kendi kutusuna değil, o an ekrandaki kutuya (repaintResultBox) yazar.
      pollTimer = setInterval(async () => {
        try {
          const prog = await apiCall('/api/release/progress', 'GET');
          if (prog && (prog.running || (prog.steps && prog.steps.length) || (prog.logLines && prog.logLines.length))) {
            view.progress = prog;
            repaintResultBox();
          }
        } catch {
          // yoklama hatası sessizce geçilir
        }
      }, 400);
    }
    try {
      const res = await applyCall(plan.version, plan.action, notes, plan.fingerprint, params, plan.channel || '');
      if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
      view.running = null; view.progress = null; applyFinished = true;
      if (res.snapshot && view.onApply) view.onApply(res.snapshot);
      showToast(res.message || `✓ ${plan.version}`, 'ok');
      {
        const stepsHtml = (res.parsedSteps || []).length
          ? `<div class="rel-step-chips">${res.parsedSteps.map((s) => `<span class="rel-step-chip">✓ ${esc(s)}</span>`).join('')}</div>`
          : '';
        const rawOutHtml = res.output
          ? `<details class="rel-raw-details" open><summary>Log</summary><pre class="rel-output mono">${esc(res.output)}</pre></details>`
          : '';
        paintResult('ok', `<div><strong>${esc(res.message)}</strong></div>${stepsHtml}${res.url ? `<div class="mono">${esc(res.url)}</div>` : ''}${rawOutHtml}`);
      }
      if (isDryRun || res.dryRun) {
        dryRunSucceeded = true;
      }
    } catch (err) {
      if (pollTimer) { clearInterval(pollTimer); pollTimer = null; }
      view.running = null; view.progress = null; applyFinished = true;
      showToast(err.message, 'danger');
      paintResult('danger', esc(err.message));
    }
  });
  // Bitti: düğme kilidi kalksın ve plan tazelensin (etiket artık var → "zaten mevcut" engeli görünür; aynı sürüme yeniden basılamaz).
  if (applyFinished) {
    try { await refreshReleasePlan(); } catch { /* plan sonra tazelenir */ }
  }

  if (dryRunSucceeded) {
    const isTr = getLang() === 'tr';
    const msg = isTr
      ? `✓ Dry-run (test koşusu) hatasız tamamlandı!\n\nŞimdi ${plan.version} için GERÇEK release yapmak ister misiniz? (DRY_RUN kapatılacak)`
      : `✓ Dry-run completed with zero errors!\n\nWould you like to run the REAL release for ${plan.version} now? (DRY_RUN will be turned off)`;
    const ok = await appConfirm(msg, {
      title: isTr ? 'Gerçek Release Başlatılsın mı?' : 'Proceed to Real Release?',
      okLabel: isTr ? `🚀 ${plan.version} Yayınla` : `🚀 Release ${plan.version}`,
    });
    if (ok) {
      const dryInput = host?.querySelector('[data-rel-param="DRY_RUN"]');
      if (dryInput && dryInput.type === 'checkbox') dryInput.checked = false;
      const realParams = { ...params, DRY_RUN: 'false' };
      try {
        const freshPlan = await planCall(plan.version, plan.action, plan.channel || '');
        view.plan = freshPlan;
      } catch {
        // mevcut plan parmak iziyle devam et
      }
      await applyShownRelease(btnEl, realParams);
    }
  }
}

export function openReleaseModal(onApply) {
  if (!el['release-modal']) return;
  view.onApply = onApply;
  view.version = '';
  view.action = '';
  view.channel = '';
  view.plan = null;
  view.setupPlan = null;
  view.setupStack = '';
  view.setupStyle = 'tag_workflow';
  view.setupOpen = null;
  el['release-modal'].hidden = false;
  renderPlan(null);
  refreshReleasePlan();
  refreshReleaseSetup();
  resumeRunningRelease(); // modal kapatılıp açıldıysa süren release kaldığı yerden görünür, düğme kilitli kalır
}

export function closeReleaseModal() {
  if (el['release-modal']) el['release-modal'].hidden = true;
}
