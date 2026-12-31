// web/modules/activity.js - Canlı sunucu kaynakları, aktif komutlar ve kuyruk aktivite monitörü
//
// Yalnızca alt çekmecedeki "Aktivite" sekmesi AÇIKKEN (ve çekmece daraltılmamışken) 2 saniyede bir
// /api/system/activity yoklar; sekme kapalıyken sıfır ağ ve sıfır CPU yükü oluşturur.
import { state, el } from './state.js';
import { esc, showToast } from './utils.js';
import { apiCall } from './api.js';
import { t } from './i18n.js';

const POLL_INTERVAL_MS = 2000;
const SLOW_MS = 500;

let pollTimer = null;
let currentFilter = 'all';
let lastSnap = null;
let refreshBusy = false;

export function formatDurationMs(ms) {
  const n = Math.max(0, Math.round(Number(ms) || 0));
  if (n < 1000) return `${n}ms`;
  if (n < 60000) return `${(n / 1000).toFixed(1)}s`;
  const m = Math.floor(n / 60000);
  const s = Math.floor((n % 60000) / 1000);
  return `${m}m ${s}s`;
}

export function formatMB(mb) {
  return `${(Number(mb) || 0).toFixed(1)} MB`;
}

export function filterActivityEvents(events, filter = 'all') {
  const list = Array.isArray(events) ? events : [];
  switch (filter) {
    case 'gh':
      return list.filter((e) => e.kind === 'gh');
    case 'git':
      return list.filter((e) => e.kind === 'git');
    case 'slow':
      return list.filter((e) => (Number(e.durationMs) || 0) >= SLOW_MS);
    case 'error':
      return list.filter((e) => (e.exitCode || 0) !== 0 || Boolean(e.error));
    default:
      return list;
  }
}

export function buildActivityViewModel(snap, filter = 'all') {
  const s = snap || {};
  const mem = s.memory || {};
  const cpu = s.cpu || {};
  const sum = s.summary || {};
  const active = Array.isArray(s.active) ? s.active : [];
  const queueRuns = Array.isArray(s.queueRuns) ? s.queueRuns : [];
  const recent = Array.isArray(s.recent) ? s.recent : [];

  const counts = {
    all: recent.length,
    gh: recent.filter((e) => e.kind === 'gh').length,
    git: recent.filter((e) => e.kind === 'git').length,
    slow: recent.filter((e) => (Number(e.durationMs) || 0) >= SLOW_MS).length,
    error: recent.filter((e) => (e.exitCode || 0) !== 0 || Boolean(e.error)).length,
  };

  return {
    isBrowserMode: s.mode === 'browser',
    metrics: {
      allocText: formatMB(mem.allocMb),
      peakText: formatMB(mem.peakAllocMb),
      sysText: formatMB(mem.sysMb),
      numGc: mem.numGc || 0,
      cpuSupported: Boolean(cpu.supported),
      cpuText: cpu.supported ? `${Number(cpu.selfPct || 0).toFixed(1)}% / ${Number(cpu.childrenPct || 0).toFixed(1)}%` : '',
      cpuTotalText: cpu.supported ? `${formatDurationMs(cpu.selfMs)} / ${formatDurationMs(cpu.childrenMs)}` : '',
      goroutines: Number(s.goroutines) || 0,
      activeCount: active.length,
      totalCalls: Number(sum.totalCalls) || 0,
      gitCalls: Number(sum.gitCalls) || 0,
      ghCalls: Number(sum.ghCalls) || 0,
      scriptCalls: Number(sum.scriptCalls) || 0,
      errorCalls: Number(sum.errorCalls) || 0,
      slowCalls: Number(sum.slowCalls) || 0,
      avgMs: Number(sum.avgMs) || 0,
      maxMs: Number(sum.maxMs) || 0,
      evalCacheSize: Number(sum.evalCacheSize) || 0,
      ghCacheRepos: Number(sum.ghCacheRepos) || 0,
    },
    active,
    queueRuns,
    counts,
    events: filterActivityEvents(recent, filter),
  };
}

export function formatActivityCopyText(snap, filter = 'all') {
  const vm = buildActivityViewModel(snap, filter);
  const m = vm.metrics;
  const lines = [
    `GitArc Activity · RAM ${m.allocText} (peak ${m.peakText}) · Goroutines ${m.goroutines} · Calls ${m.totalCalls} (git ${m.gitCalls} / gh ${m.ghCalls})`,
  ];
  if (m.cpuSupported) lines.push(`CPU: ${m.cpuText} (total ${m.cpuTotalText})`);
  vm.active.forEach((a) => lines.push(`[ACTIVE ${formatDurationMs(a.elapsedMs)}] [${a.kind}] ${a.repo ? a.repo + ' · ' : ''}${a.command}`));
  vm.events.forEach((e) => lines.push(`[${e.timestamp || ''}] [${e.kind}] ${formatDurationMs(e.durationMs)} exit=${e.exitCode || 0} ${e.repo ? e.repo + ' · ' : ''}${e.command}${e.error ? ` — ${e.error}` : ''}`));
  return lines.join('\n');
}

export function isActivityTabActive() {
  return Boolean(el.dockTabActivity?.classList.contains('active'));
}

export function getLastActivityCopyText() {
  if (!lastSnap) return '';
  return formatActivityCopyText(lastSnap, currentFilter);
}

function updateBadge(snap) {
  if (!el.dockActivityCount || !snap) return;
  const activeCount = Array.isArray(snap.active) ? snap.active.length : 0;
  const recentCount = Array.isArray(snap.recent) ? snap.recent.length : 0;
  const errors = Number(snap.summary?.errorCalls) || 0;
  el.dockActivityCount.textContent = String(activeCount > 0 ? activeCount : recentCount);
  el.dockActivityCount.classList.toggle('danger', errors > 0);
}

function renderActivity(snap) {
  const host = el.dockActivityStream;
  if (!host) return;
  updateBadge(snap);
  const vm = buildActivityViewModel(snap, currentFilter);
  const m = vm.metrics;

  const filterDefs = [
    ['all', t('act.filter.all')],
    ['gh', t('act.filter.gh')],
    ['git', t('act.filter.git')],
    ['slow', t('act.filter.slow')],
    ['error', t('act.filter.error')],
  ];

  const activeHtml = vm.active.length > 0
    ? `<div class="act-section"><div class="act-section-title">${esc(t('act.runningNow'))} (${vm.active.length})</div><div class="act-active-list">${vm.active.map((a) => `
      <div class="act-active-pill">
        <span class="act-pulse-dot" aria-hidden="true"></span>
        <span class="act-kind act-kind-${esc(a.kind)}">${esc(a.kind)}</span>
        <span class="act-cmd mono">${esc(a.command)}</span>
        ${a.repo ? `<span class="act-repo">${esc(a.repo)}</span>` : ''}
        <span class="act-dur mono">${esc(formatDurationMs(a.elapsedMs))}</span>
      </div>`).join('')}</div></div>`
    : '';

  const queueHtml = vm.queueRuns.length > 0
    ? `<div class="act-section"><div class="act-section-title">${esc(t('act.activeQueues'))} (${vm.queueRuns.length})</div><div class="act-queue-list">${vm.queueRuns.map((q) => `
      <span class="act-queue-pill act-q-${esc(q.status)}">${esc(q.repo)} · ${esc(q.status)} · ${q.merged}/${q.total}${q.current ? ` · ${esc(q.current)}` : ''}</span>`).join('')}</div></div>`
    : '';

  const eventsHtml = vm.events.length === 0
    ? `<div class="empty-detail">${esc(t('act.empty'))}</div>`
    : `<div class="act-log-list">${vm.events.map((e) => {
      const isErr = (e.exitCode || 0) !== 0 || Boolean(e.error);
      const isSlow = (Number(e.durationMs) || 0) >= SLOW_MS;
      return `
        <div class="act-log-row${isErr ? ' act-err' : ''}${isSlow ? ' act-slow' : ''}">
          <span class="act-time mono">${esc(e.timestamp || '')}</span>
          <span class="act-kind act-kind-${esc(e.kind)}">${esc(e.kind)}</span>
          <span class="act-dur mono">${esc(formatDurationMs(e.durationMs))}</span>
          <span class="act-code mono">${e.exitCode || 0}</span>
          ${e.repo ? `<span class="act-repo">${esc(e.repo)}</span>` : ''}
          <span class="act-cmd mono" title="${esc(e.command || '')}">${esc(e.command || '')}${e.error ? ` — ${esc(e.error)}` : ''}</span>
        </div>`;
    }).join('')}</div>`;

  host.innerHTML = `
    ${vm.isBrowserMode ? `<div class="act-note">${esc(t('act.browserNote'))}</div>` : ''}
    <div class="act-metrics-grid">
      <div class="act-metric">
        <span class="act-metric-label">${esc(t('act.ram'))}</span>
        <span class="act-metric-val mono">${esc(m.allocText)}</span>
        <span class="act-metric-sub">${esc(t('act.peak'))}: ${esc(m.peakText)} · Sys ${esc(m.sysText)}</span>
      </div>
      <div class="act-metric">
        <span class="act-metric-label">${esc(t('act.cpu'))}</span>
        <span class="act-metric-val mono">${esc(m.cpuSupported ? m.cpuText : '—')}</span>
        <span class="act-metric-sub">${esc(m.cpuSupported ? m.cpuTotalText : t('act.cpuUnsupported'))}</span>
      </div>
      <div class="act-metric">
        <span class="act-metric-label">${esc(t('act.goroutines'))} · ${esc(t('act.active'))}</span>
        <span class="act-metric-val mono">${m.goroutines} · ${m.activeCount}</span>
        <span class="act-metric-sub">GC: ${m.numGc}</span>
      </div>
      <div class="act-metric">
        <span class="act-metric-label">${esc(t('act.calls'))}</span>
        <span class="act-metric-val mono">${m.gitCalls} / ${m.ghCalls}</span>
        <span class="act-metric-sub">Avg ${esc(formatDurationMs(m.avgMs))} · Max ${esc(formatDurationMs(m.maxMs))}</span>
      </div>
      <div class="act-metric">
        <span class="act-metric-label">${esc(t('act.cache'))}</span>
        <span class="act-metric-val mono">${m.evalCacheSize} / ${m.ghCacheRepos}</span>
        <span class="act-metric-sub">eval / gh repos</span>
      </div>
    </div>
    ${activeHtml}
    ${queueHtml}
    <div class="act-toolbar">
      <div class="act-filters" role="group" aria-label="Activity filters">
        ${filterDefs.map(([key, label]) => `<button type="button" class="act-filter-btn${currentFilter === key ? ' active' : ''}" data-act-filter="${key}">${esc(label)} <span class="act-filter-n">${vm.counts[key]}</span></button>`).join('')}
      </div>
      <div class="act-actions">
        <button type="button" class="dock-tool-btn" id="act-refresh-btn" title="${esc(t('act.refresh'))}">${esc(t('act.refresh'))}</button>
        <button type="button" class="dock-tool-btn" id="act-clear-btn" title="${esc(t('act.clear'))}">${esc(t('act.clear'))}</button>
      </div>
    </div>
    ${eventsHtml}
  `;

  host.querySelectorAll('button[data-act-filter]').forEach((btn) => {
    btn.addEventListener('click', () => {
      currentFilter = btn.dataset.actFilter || 'all';
      if (lastSnap) renderActivity(lastSnap);
    });
  });
  host.querySelector('#act-refresh-btn')?.addEventListener('click', () => refreshActivity());
  host.querySelector('#act-clear-btn')?.addEventListener('click', () => clearActivity());
}

export async function refreshActivity() {
  if (refreshBusy) return;
  refreshBusy = true;
  try {
    let snap;
    if (state.offlineMode && window.LocalFallbackEngine?.getActivity) {
      snap = window.LocalFallbackEngine.getActivity();
    } else {
      snap = await apiCall('/api/system/activity', 'GET');
    }
    lastSnap = snap;
    renderActivity(snap);
  } catch {
    // sessiz: yoklama geçici ağ hatasında kullanıcıyı toast ile boğmasın
  } finally {
    refreshBusy = false;
  }
}

export async function clearActivity() {
  try {
    let snap;
    if (state.offlineMode && window.LocalFallbackEngine?.clearActivity) {
      snap = window.LocalFallbackEngine.clearActivity();
    } else {
      snap = await apiCall('/api/system/activity/clear', 'POST', {});
    }
    lastSnap = snap;
    renderActivity(snap);
    showToast(t('act.clear'), 'info');
  } catch (err) {
    showToast(err.message, 'danger');
  }
}

export function startActivityPolling() {
  stopActivityPolling();
  refreshActivity();
  pollTimer = setInterval(() => {
    if (!isActivityTabActive() || el.dock?.classList.contains('dock-collapsed')) {
      stopActivityPolling();
      return;
    }
    refreshActivity();
  }, POLL_INTERVAL_MS);
}

export function stopActivityPolling() {
  if (pollTimer) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
}
