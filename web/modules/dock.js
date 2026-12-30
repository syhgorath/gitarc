// web/modules/dock.js - Bottom Dock, Hata Radarı and live logging panel
import { state, el } from './state.js';
import { esc, truncate, showToast, appConfirm } from './utils.js';
import { apiCall } from './api.js';
import { t, getLang, localizeServerText } from './i18n.js';
import {
  startActivityPolling, stopActivityPolling, isActivityTabActive,
  getLastActivityCopyText, clearActivity,
} from './activity.js';

const RE_FAIL_SNIPPET = /(?:---\s+FAIL:|^\s*FAIL\b|\bFAILED\b|AssertionError|Traceback|##\[error\]|\bError:|not ok\s+\d+|başarısız:\s*[1-9])/i;

// Radar kartındaki CI özeti: önce ayıklanan GERÇEK hata (test adı + dosya:satır + mesaj), yoksa ham logdaki gerçek hata satırları.
export function ciSnippetOf(ci) {
  if (!ci) return '';
  if (ci.failureSummary) return ci.failureSummary;
  const ex = (ci.extracts || [])[0];
  if (ex) return [ex.symbol, ex.fileLine, ex.message].filter(Boolean).join(' · ');
  if (ci.rawLog && (ci.state === 'FAILURE' || ci.status === 'failure')) {
    const lines = ci.rawLog.split('\n').filter((l) => l && !l.startsWith('… ('));
    const failLines = lines.filter((l) => RE_FAIL_SNIPPET.test(l));
    if (failLines.length) return failLines.slice(0, 4).join('\n');
    return lines.slice(0, 3).join('\n');
  }
  return '';
}

export function getMergedLogs() {
  const serverLogs = state.snapshot?.logs || [];
  const seenMsgs = new Set(serverLogs.map((l) => `${l.level}:${l.message}`));
  const extra = state.clientLogs.filter((l) => !seenMsgs.has(`${l.level}:${l.message}`));
  return [...extra, ...serverLogs].slice(0, 60);
}

export function renderLogBadge(onRenderModal = null) {
  const logs = getMergedLogs();
  if (el.logsModal && !el.logsModal.hidden && onRenderModal) {
    onRenderModal();
  }
}

export function recordClientLog(level, action, message, detail = '', onRenderModal = null) {
  const now = new Date();
  const ts = now.toTimeString().slice(0, 8);
  state.clientLogs.unshift({
    id: `cli-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
    timestamp: ts,
    level,
    action,
    message: String(message || ''),
    detail: String(detail || ''),
  });
  if (state.clientLogs.length > 40) {
    state.clientLogs.length = 40;
  }
  renderLogBadge(onRenderModal);
}

// "Sistem Logları" sekmesindeki sayı: toplam günlük sayısı; en az bir hata varsa kırmızı ve ipucunda hata sayısı.
export function logBadgeModel(logs) {
  const list = logs || [];
  const errors = list.filter((l) => l.level === 'error').length;
  return {
    count: list.length,
    errors,
    tone: errors > 0 ? 'danger' : '',
    title: errors > 0 ? (getLang() === 'en' ? `${errors} error(s)` : `${errors} hata içeriyor`) : t('dock.noErrors'),
  };
}

// "Son İşlemler": günlüğün BAŞARILI (level "ok") satırları, yani kullanıcının/ajanın yaptığı ve tamamlanan işlemler
// ("PR #16 birleştirildi", "dal güncellendi", "koşu bitti"). Hata satırları Hata Radarı'nda/Sistem Loglarında kalır, bilgi
// satırları yalnızca Sistem Loglarında; sürüm kontrolü gibi kendiliğinden yapılan işlemler "işlem" sayılmaz. Veri tek yerde
// (snapshot.logs); ayrı bir depolama yok.
export const AUTOMATIC_ACTIONS = new Set(['Sürüm Kontrolü']);

export function recentActionsModel(logs, limit = 30) {
  return (logs || [])
    .filter((l) => l && l.level === 'ok' && !AUTOMATIC_ACTIONS.has(l.action))
    .slice(0, limit);
}

export function renderDockStreams() {
  const logs = getMergedLogs();
  const actionLogs = recentActionsModel(logs);

  if (el.dockLogCount) {
    const badge = logBadgeModel(logs);
    el.dockLogCount.textContent = String(badge.count);
    el.dockLogCount.classList.toggle('danger', badge.errors > 0);
    el.dockLogCount.setAttribute('title', badge.title);
  }
  if (el.dockActionCount) el.dockActionCount.textContent = actionLogs.length;

  if (el.dockLogsStream) {
    el.dockLogsStream.innerHTML = '';
    if (logs.length === 0) {
      el.dockLogsStream.innerHTML = `<div class="empty-detail">${esc(t('dock.emptyLogs'))}</div>`;
    } else {
      logs.slice(0, 50).forEach((l) => {
        const item = document.createElement('div');
        item.className = `dock-log-item ${l.level || 'info'}`;
        item.innerHTML = `
          <span class="dock-log-time">${esc(l.timestamp || '')}</span>
          <span class="dock-log-act">${esc(localizeServerText(l.action || ''))}</span>
          <span class="dock-log-msg">${esc(localizeServerText(l.message || ''))}</span>
          ${l.detail ? `<span class="dock-log-detail">${esc(truncate(localizeServerText(l.detail), 60))}</span>` : ''}
        `;
        el.dockLogsStream.appendChild(item);
      });
    }
  }

  if (el.dockActionsStream) {
    el.dockActionsStream.innerHTML = '';
    if (actionLogs.length === 0) {
      el.dockActionsStream.innerHTML = `<div class="empty-detail">${esc(t('dock.emptyActions'))}</div>`;
    } else {
      actionLogs.forEach((a) => {
        const item = document.createElement('div');
        item.className = 'dock-log-item ok';
        item.innerHTML = `
          <span class="dock-log-time">${esc(a.timestamp || '')}</span>
          <span class="dock-log-act">${esc(localizeServerText(a.action || ''))}</span>
          <span class="dock-log-msg">${esc(a.branch ? a.branch + ' · ' : '')}${esc(localizeServerText(a.message || ''))}</span>
          ${a.detail ? `<span class="dock-log-detail">${esc(truncate(localizeServerText(a.detail), 60))}</span>` : ''}
        `;
        el.dockActionsStream.appendChild(item);
      });
    }
  }
}

// Hata Radarı: İŞLEM HATALARI. Günlükteki hata (`level: error`) satırları, kullanıcının bir şey yapması gereken işlemlerin
// (merge, push, dal güncelleme, kuyruk adımı/koşusu, koruma, onay akışı…) başarısızlığıdır; günlükte kaybolmasın, radara
// kart olarak düşsün. Kendiliğinden yapılan ağ okumaları (anlık görüntü fetch'i, sürüm kontrolü) "işlem hatası" değildir:
// onlar zaten "Synced" rozetinde/SyncSteps'te görünür.
export const NON_ACTION_ERRORS = new Set(['Snapshot', 'Sürüm Kontrolü']);

// Bir hata ÇÖZÜLMÜŞSE (sonradan aynı PR/dal için başarılı bir işlem olduysa) kart çıkmaz: günlük kalıcıdır, kart ise "şu an yapılacak bir
// şey" olmalı. Eskiden çözülmüş eski hatalar (ör. önce reddedilen sonra birleşen PR) sayfa her açıldığında geri geliyordu.
// Günlük EN YENİ ÖNCE sıralıdır: indeksi küçük olan kayıt daha yenidir.
const prNumbersOf = (text) => [...String(text || '').matchAll(/#(\d+)\b/g)].map((m) => m[1]);
export function isResolvedError(logs, idx) {
  const e = logs[idx];
  const prs = new Set(prNumbersOf(e.message));
  for (let j = 0; j < idx; j += 1) {
    const l = logs[j];
    if (!l || l.level !== 'ok') continue;
    if (e.branch && l.branch && l.branch === e.branch) return true;
    if (prNumbersOf(l.message).some((n) => prs.has(n))) return true;
  }
  return false;
}

// Kapatılan kartlar proje başına tarayıcıda kalıcıdır: sayfa yenilenince/uygulama yeniden açılınca kapatılmış hata geri gelmesin.
export const radarDismissedKey = (repoId) => `gitarc.radarDismissed.${repoId || 'none'}`;
export function loadRadarDismissed(storage, repoId) {
  try {
    const v = JSON.parse(storage?.getItem(radarDismissedKey(repoId)) || '{}');
    return v && typeof v === 'object' && !Array.isArray(v) ? v : {};
  } catch { return {}; }
}
export function saveRadarDismissed(storage, repoId, map) {
  try {
    const entries = Object.entries(map || {}).slice(-100); // sınırsız büyümesin
    storage?.setItem(radarDismissedKey(repoId), JSON.stringify(Object.fromEntries(entries)));
  } catch { /* depolama kapalı: yalnızca bu oturumda kapalı kalır */ }
}

/** Aynı (eylem, dal, mesaj) hatası tekrar ederse TEK kart + sayaç. dismissed[anahtar] === son günlük kimliği ise kapatılmıştır;
 *  hata YENİDEN olursa (yeni günlük kimliği) kart yeniden çıkar. Günlük en yeni önce gelir. */
export function actionFailureCards(logs, dismissed = {}, limit = 8) {
  const groups = new Map();
  const all = logs || [];
  all.forEach((l, idx) => {
    if (!l || l.level !== 'error' || NON_ACTION_ERRORS.has(l.action)) return;
    if (isResolvedError(all, idx)) return;
    const key = [l.action || '', l.branch || '', l.message || ''].join('\u0001');
    const g = groups.get(key);
    if (g) { g.count += 1; return; }
    const isQueue = /^Kuyruk/.test(l.action || '');
    groups.set(key, {
      key, count: 1, latestId: l.id, time: l.timestamp || '', action: l.action || 'İşlem', branch: l.branch || '',
      message: l.message || '', detail: l.detail || '', isQueue,
      severity: isQueue ? 'critical' : 'warning',
      title: isQueue && /Koşu/.test(l.action || '') ? 'Kuyruk koşusu durdu' : `${l.action || 'İşlem'} başarısız`,
    });
  });
  return [...groups.values()].filter((g) => { const d = dismissed[g.key]; return d === undefined || d !== g.latestId; }).slice(0, limit);
}

function buildFailureCard(c, callbacks) {
  const { onSelectBranch, onOpenQueue } = callbacks;
  const card = document.createElement('div');
  card.className = `radar-card ${c.severity} action-failure`;
  const badgeClass = c.severity === 'critical' ? 'danger' : 'warn';
  const badgeLabel = c.severity === 'critical' ? t('radar.critical') : t('radar.warn');
  card.innerHTML = `
      <div class="rc-header">
        <div class="rc-title-group">
          <span class="rc-badge ${badgeClass}">${badgeLabel} · ${esc(t('radar.actionError'))}</span>
          ${c.branch ? `<span class="rc-branch-badge">${esc(c.branch)}</span>` : ''}
          <strong class="rc-title">${esc(localizeServerText(c.title))}</strong>
          ${c.count > 1 ? `<span class="rc-count" title="Aynı hata ${c.count} kez oldu">×${c.count}</span>` : ''}
        </div>
        <div class="rc-actions">
          ${c.isQueue && onOpenQueue ? `<button type="button" class="rc-action-btn" data-act="open-queue">${esc(t('radar.openQueue'))}</button>` : ''}
          <button type="button" class="rc-action-btn rc-dismiss" data-act="dismiss" aria-label="Dismiss" title="Dismiss">✕</button>
        </div>
      </div>
      <div class="rc-body">
        <div class="rc-detail-text">${esc(localizeServerText(c.message))}</div>
        ${c.detail ? `<div class="rc-ci-snippet">${esc(truncate(localizeServerText(c.detail), 240))}</div>` : ''}
        <div class="rc-detail-text rc-time">${esc(c.time)} · ${esc(localizeServerText(c.action))}</div>
      </div>`;
  card.querySelector('[data-act="open-queue"]')?.addEventListener('click', (ev) => { ev.stopPropagation(); onOpenQueue(); });
  card.querySelector('[data-act="dismiss"]')?.addEventListener('click', (ev) => {
    ev.stopPropagation();
    state.radarDismissed[c.key] = c.latestId;
    saveRadarDismissed(globalThis.localStorage, state.snapshot?.repo?.id, state.radarDismissed);
    renderRadar(callbacks);
  });
  card.addEventListener('click', () => {
    const b = (state.snapshot?.branches || []).find((x) => x.name === c.branch);
    if (b && onSelectBranch) onSelectBranch(b.id);
  });
  return card;
}

export function buildCIFailurePrompt(diag, branch, repo) {
  const lines = [];
  const repoName = repo?.name || '';
  const branchName = branch?.name || diag?.branchName || repo?.defaultBranch || 'main';
  const prNum = branch?.pr?.number;
  const prTitle = branch?.pr?.title || '';
  const isMain = diag?.kind === 'main_ci_failure';
  const isRel = diag?.kind === 'release_ci_failure';
  const ci = isMain ? (repo?.mainCI || null) : (isRel ? (repo?.latestRelease || null) : (branch?.pr?.ci || null));

  lines.push(isRel
    ? `Fix the failing Release workflow on tag \`${diag?.branchName || ci?.tag || ''}\`${repoName ? ` in ${repoName}` : ''}.`
    : (isMain
      ? `Fix the failing CI check on the default branch \`${branchName}\`${repoName ? ` in ${repoName}` : ''}.`
      : `Fix the failing CI check on branch \`${branchName}\`${prNum ? ` (PR #${prNum}${prTitle ? `: ${prTitle}` : ''})` : ''}${repoName ? ` in ${repoName}` : ''}.`));
  lines.push('');
  const wf = ci?.workflow || ci?.workflowName || '';
  if (wf || ci?.failedStep) {
    lines.push(`- Workflow / Step: ${[wf, ci?.failedStep].filter(Boolean).join(' › ')}`);
  }
  const runUrl = diag?.url || ci?.url || '';
  if (runUrl) lines.push(`- CI Run URL: ${runUrl}`);
  const snippet = ciSnippetOf(ci);
  if (snippet) {
    lines.push('');
    lines.push('### Failure Summary');
    lines.push('```');
    lines.push(snippet);
    lines.push('```');
  }
  const rawLog = (ci?.rawLog || ci?.failedLog || '').trim();
  if (rawLog) {
    const trimmed = rawLog.length > 3500 ? `${rawLog.slice(0, 2200)}\n…\n${rawLog.slice(-1200)}` : rawLog;
    lines.push('');
    lines.push('### CI Log Excerpt');
    lines.push('```');
    lines.push(trimmed);
    lines.push('```');
  } else if (!snippet && diag?.detail) {
    lines.push('');
    lines.push('### Details');
    lines.push(diag.detail.trim());
  }
  lines.push('');
  lines.push(isMain
    ? 'Please identify the root cause, fix the failing test/check, verify locally, and prepare a fix.'
    : 'Please identify the root cause on this branch, fix the failing test/check, verify locally, and update this existing PR branch (do not open a separate PR).');
  return lines.join('\n');
}

export function renderRadar(callbacks = {}) {
  const { onSelectBranch, onOpenConflictStudio, onPruneGone, onOpenDiff, onDropStash } = callbacks;
  const diags = state.snapshot?.diagnostics || [];
  const repoId = state.snapshot?.repo?.id;
  if (repoId && state.radarDismissedFor !== repoId) { // proje değişti/ilk çizim: bu projenin kalıcı kapatmalarını yükle
    state.radarDismissed = loadRadarDismissed(globalThis.localStorage, repoId);
    state.radarDismissedFor = repoId;
  }
  const failures = actionFailureCards(state.snapshot?.logs, state.radarDismissed);
  if (el.dockRadarCount) el.dockRadarCount.textContent = diags.length + failures.length;
  if (!el.radarList) return;
  el.radarList.innerHTML = '';
  failures.forEach((c) => el.radarList.appendChild(buildFailureCard(c, callbacks)));

  if (diags.length === 0 && failures.length === 0) {
    const clean = document.createElement('div');
    clean.className = 'empty-detail';
    clean.textContent = t('dock.radarClean');
    el.radarList.appendChild(clean);
    renderDockStreams();
    return;
  }
  if (diags.length === 0) { renderDockStreams(); return; }

  const branches = state.snapshot?.branches || [];

  diags.forEach((d) => {
    const b = branches.find((x) => x.id === d.branchId || x.name === d.branchName);
    const card = document.createElement('div');
    const sev = d.severity || 'warning';
    card.className = `radar-card ${sev}`;

    let badgeClass = 'warn';
    let badgeLabel = t('radar.warn');
    if (sev === 'critical') {
      badgeClass = 'danger';
      badgeLabel = t('radar.critical');
    } else if (sev === 'info') {
      badgeClass = 'sky';
      badgeLabel = t('radar.info');
    }

    const kindMap = {
      ci_failure: 'radar.kind.ci_failure',
      conflict: 'radar.kind.conflict',
      cross_pr: 'radar.kind.cross_pr',
      prune_candidate: 'radar.kind.prune_candidate',
      main_ci_failure: 'radar.kind.main_ci_failure',
      stale_branch: 'radar.kind.stale_branch',
      stash: 'radar.kind.stash',
      prereq: 'radar.kind.prereq',
    };
    const kindLabel = kindMap[d.kind] ? t(kindMap[d.kind]) : '';

    const files = d.files || b?.conflict?.files || [];
    let filesHtml = '';
    if (files.length > 0) {
      filesHtml = files.map((f) => `<span class="rc-file-tag">${esc(f)}</span>`).join('');
    }

    const ciSnippet = ciSnippetOf(b?.pr?.ci);

    let actBtnText = t('radar.act.inspect');
    let actAction = 'select';
    if (d.kind === 'conflict') {
      actBtnText = t('radar.act.studio');
      actAction = 'studio';
    } else if (d.kind === 'ci_failure') {
      actBtnText = t('radar.act.ci');
      actAction = 'select';
    } else if (d.kind === 'prune_candidate' && b?.worktreePath) {
      actBtnText = t('radar.act.branch'); // başka klasörde açık: git silmeyi reddeder, temizle düğmesi hata verirdi
      actAction = 'select';
    } else if (d.kind === 'prune_candidate') {
      actBtnText = t('radar.act.prune');
      actAction = 'prune';
    } else if (d.kind === 'stash' || d.kind === 'prereq') {
      actBtnText = '';
      actAction = '';
    } else if (d.kind === 'main_ci_failure' || d.kind === 'release_ci_failure') {
      actBtnText = t('radar.act.openRun');
      actAction = 'open-url';
    } else if (d.kind === 'release_running' || d.kind === 'release_draft') {
      actBtnText = '🏷️ Release Stüdyosu';
      actAction = 'open-release';
    }

    const suggestedCmd = b?.suggestedCmd || d.actionHint || '';
    const isCI = d.kind === 'ci_failure' || d.kind === 'main_ci_failure' || d.kind === 'release_ci_failure';
    const stashes = d.kind === 'stash' ? (state.snapshot?.repo?.stashes || []) : [];
    const teamMode = Boolean(state.snapshot?.repo?.teamMode);

    let stashRowsHtml = '';
    if (d.kind === 'stash' && stashes.length > 0) {
      stashRowsHtml = `
        <div class="rc-stash-list">
          ${stashes.map((s) => `
            <div class="rc-stash-row">
              <code class="rc-stash-ref">${esc(s.ref)}</code>
              <span class="rc-stash-msg" title="${esc(s.message)}">${esc(s.message)}</span>
              <div class="rc-stash-btns">
                ${onOpenDiff ? `<button type="button" class="rc-action-btn" data-stash-diff="${esc(s.ref)}">${esc(t('radar.act.stashDiff'))}</button>` : ''}
                ${onDropStash && !teamMode ? `<button type="button" class="rc-action-btn rc-danger-btn" data-stash-drop="${esc(s.ref)}">${esc(t('radar.act.stashDrop'))}</button>` : ''}
              </div>
            </div>
          `).join('')}
        </div>
        <div class="rc-detail-text">${esc(t('radar.stashNote'))}</div>`;
    }

    card.innerHTML = `
      <div class="rc-header">
        <div class="rc-title-group">
          <span class="rc-badge ${badgeClass}">${badgeLabel}${kindLabel ? ' · ' + kindLabel : ''}</span>
          <span class="rc-branch-badge">${esc(d.branchName || t('radar.general'))}</span>
          <strong class="rc-title">${esc(localizeServerText(d.title))}</strong>
        </div>
        <div class="rc-actions">
          ${isCI && (d.url || b?.pr?.ci?.url) ? `<button type="button" class="rc-action-btn" data-act="rerun-ci" data-branch="${esc(d.branchId || '')}" data-url="${esc(d.url || b?.pr?.ci?.url || '')}">${esc(t('radar.act.rerunCI'))}</button>` : ''}
          ${isCI ? `<button type="button" class="rc-action-btn rc-ai-btn" data-act="copy-ai-prompt">${esc(t('radar.act.copyAiPrompt'))}</button>` : ''}
          ${actAction ? `<button type="button" class="rc-action-btn" data-act="${actAction}" data-branch="${esc(d.branchId || '')}" data-url="${esc(d.url || '')}">${actBtnText}</button>` : ''}
        </div>
      </div>
      <div class="rc-body">
        ${stashRowsHtml || `<div class="rc-detail-text">${esc(localizeServerText(d.detail))}</div>`}
        ${filesHtml ? `<div class="rc-files-row"><span class="rc-files-label">${esc(t('radar.affectedFiles'))}</span> ${filesHtml}</div>` : ''}
        ${ciSnippet ? `<div class="rc-ci-snippet">${esc(ciSnippet)}</div>` : ''}
        ${suggestedCmd ? `
          <div class="rc-cmd-row">
            <code class="rc-cmd-code">${esc(suggestedCmd)}</code>
            <button type="button" class="rc-action-btn copy-cmd-btn" data-cmd="${esc(suggestedCmd)}" title="Komutu panoya kopyala">📋</button>
          </div>
        ` : ''}
      </div>
    `;

    card.querySelectorAll('button[data-act]').forEach((btn) => {
      btn.addEventListener('click', async (ev) => {
        ev.stopPropagation();
        const act = ev.currentTarget.dataset.act;
        const brId = ev.currentTarget.dataset.branch;
        if (act === 'rerun-ci') {
          const runUrl = ev.currentTarget.dataset.url || '';
          const btnEl = ev.currentTarget;
          btnEl.disabled = true;
          try {
            const nextSnap = state.offlineMode && window.LocalFallbackEngine
              ? window.LocalFallbackEngine.rerunFailedCI(brId)
              : await apiCall('/api/ci/rerun', 'POST', { url: runUrl, branchId: brId });
            if (nextSnap && callbacks.onApplySnapshot) callbacks.onApplySnapshot(nextSnap);
            showToast(t('radar.toast.ciRerunning'), 'ok');
          } catch (err) {
            showToast(`CI yeniden tetiklenemedi: ${err.message}`, 'danger');
            btnEl.disabled = false;
          }
          return;
        }
        if (act === 'copy-ai-prompt') {
          const prompt = buildCIFailurePrompt(d, b, state.snapshot?.repo);
          try {
            await navigator.clipboard.writeText(prompt);
            showToast(t('radar.toast.aiPromptCopied'), 'ok');
          } catch {
            showToast('Pano izni verilemedi', 'warn');
          }
          return;
        }
        if (act === 'open-release') {
          document.getElementById('btn-release')?.click();
          return;
        }
        if (act === 'open-url') {
          const url = ev.currentTarget.dataset.url || '';
          if (url.startsWith('https://')) window.open(url, '_blank', 'noopener');
          else showToast('Çalıştırma bağlantısı bulunamadı', 'warn');
        } else if (act === 'studio' && brId && onOpenConflictStudio) {
          onOpenConflictStudio(brId);
        } else if (act === 'prune' && onPruneGone) {
          onPruneGone();
        } else if (brId && onSelectBranch) {
          onSelectBranch(brId);
        }
      });
    });

    card.querySelectorAll('button[data-stash-diff]').forEach((btn) => {
      btn.addEventListener('click', (ev) => {
        ev.stopPropagation();
        const ref = ev.currentTarget.dataset.stashDiff;
        if (ref && onOpenDiff) onOpenDiff(ref, 'stash');
      });
    });

    card.querySelectorAll('button[data-stash-drop]').forEach((btn) => {
      btn.addEventListener('click', async (ev) => {
        ev.stopPropagation();
        const targetBtn = ev.currentTarget;
        const ref = targetBtn.dataset.stashDrop;
        if (!ref || !onDropStash) return;
        if (!(await appConfirm(`${ref}\n\n${t('radar.confirm.stashDrop')}`, { danger: true }))) return;
        onDropStash(ref, targetBtn);
      });
    });

    card.querySelector('.copy-cmd-btn')?.addEventListener('click', async (ev) => {
      ev.stopPropagation();
      const cmd = ev.currentTarget.dataset.cmd;
      if (!cmd) return;
      try {
        await navigator.clipboard.writeText(cmd);
        showToast('Komut panoya kopyalandı', 'ok');
      } catch {
        showToast('Pano izni verilemedi', 'warn');
      }
    });

    card.addEventListener('click', () => {
      if (d.branchId && onSelectBranch) onSelectBranch(d.branchId);
    });

    el.radarList.appendChild(card);
  });

  renderDockStreams();
}

export function setupBottomDock(onApplySnapshot = null) {
  const tabs = [
    { tab: el.dockTabRadar, pane: el.dockPaneRadar, id: 'radar' },
    { tab: el.dockTabLogs, pane: el.dockPaneLogs, id: 'logs' },
    { tab: el.dockTabActions, pane: el.dockPaneActions, id: 'actions' },
    { tab: el.dockTabActivity, pane: el.dockPaneActivity, id: 'activity' },
  ];

  tabs.forEach(({ tab, pane, id }) => {
    tab?.addEventListener('click', () => {
      tabs.forEach((t) => {
        t.tab?.classList.remove('active');
        t.tab?.setAttribute('aria-selected', 'false');
        t.pane?.classList.add('hidden');
        t.pane?.classList.remove('active');
      });
      tab.classList.add('active');
      tab.setAttribute('aria-selected', 'true');
      pane?.classList.remove('hidden');
      pane?.classList.add('active');
      if (id === 'activity' && !el.dock?.classList.contains('dock-collapsed')) {
        startActivityPolling();
      } else {
        stopActivityPolling();
      }
    });
  });

  el.dockToggleBtn?.addEventListener('click', () => {
    const isCollapsed = el.dock?.classList.toggle('dock-collapsed');
    if (el.dockToggleBtn) {
      el.dockToggleBtn.textContent = isCollapsed ? '▲' : '▼';
    }
    if (isCollapsed) {
      stopActivityPolling();
    } else if (isActivityTabActive()) {
      startActivityPolling();
    }
  });

  el.dockCopyBtn?.addEventListener('click', async () => {
    if (isActivityTabActive()) {
      const actText = getLastActivityCopyText();
      if (!actText) {
        showToast('Kopyalanacak log kaydı bulunmuyor', 'info');
        return;
      }
      try {
        await navigator.clipboard.writeText(actText);
        showToast('✓ Aktivite özeti panoya kopyalandı', 'ok');
      } catch {
        showToast('Pano izni verilemedi', 'warn');
      }
      return;
    }
    const logs = state.snapshot?.logs || [];
    const client = state.clientLogs || [];
    const all = [...logs, ...client];
    if (all.length === 0) {
      showToast('Kopyalanacak log kaydı bulunmuyor', 'info');
      return;
    }
    const text = all.map((l) => `[${l.timestamp || ''}] [${(l.level || 'info').toUpperCase()}] ${l.action || ''}: ${l.message || ''}${l.detail ? ` (${l.detail})` : ''}`).join('\n');
    try {
      await navigator.clipboard.writeText(text);
      showToast(`✓ ${all.length} adet log panoya kopyalandı`, 'ok');
    } catch {
      showToast('Pano izni verilemedi', 'warn');
    }
  });

  el.dockClearBtn?.addEventListener('click', async () => {
    if (isActivityTabActive()) {
      await clearActivity();
      return;
    }
    state.clientLogs = [];
    if (!state.offlineMode) {
      try {
        const snap = await apiCall('/api/logs/clear', 'POST', {});
        if (onApplySnapshot) onApplySnapshot(snap);
      } catch (err) {
        showToast(err.message, 'danger');
      }
    }
    renderLogBadge();
    renderDockStreams();
    showToast('Loglar temizlendi', 'info');
  });
}
