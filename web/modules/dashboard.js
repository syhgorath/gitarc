// web/modules/dashboard.js - Çoklu-Proje Genel Bakış Panosu (Dashboard).
// Parabolik SVG tuvalinden tamamen ayrı bir pencere olarak çalışır:
//   1. Özet metrikler (tüm repolar, açık PR'lar, kuyruklar, dikkat, yerel durum, 7 günlük commit)
//   2. Canlı operasyonlar ve ilgi bekleyenler
//   3. Tüm repoların kart ızgarası (açık/bekleyen/kırık PR'lar + Tuvali Aç / Kuyruk / Tazele)
// Tüm güvenilmeyen metinler yalnızca document.createElement + textContent ile yazılır (strict CSP).
import { state, el } from './state.js';
import { apiCall } from './api.js';
import { showToast, runWithBtnBusy } from './utils.js';

const dashState = {
  data: null,
  filter: 'all', // all | attention | active | prs
  loading: false,
  refreshingAll: false,
  callbacks: { onSwitchRepo: null, onOpenQueue: null, onAddProject: null },
};

const FILTERS = [
  { id: 'all', label: 'Tümü' },
  { id: 'attention', label: 'Dikkat' },
  { id: 'active', label: 'Canlı' },
  { id: 'prs', label: 'Açık PR' },
];

/** Saf: seçili filtreye göre repo kartlarını süzer. */
export function dashboardFilterCards(repos = [], filter = 'all') {
  const list = Array.isArray(repos) ? repos : [];
  switch (filter) {
    case 'attention':
      return list.filter((r) => r.health === 'danger' || r.health === 'warn');
    case 'active':
      return list.filter((r) => Boolean(r.queueRun) || r.health === 'running');
    case 'prs':
      return list.filter((r) => Number(r.openPrCount || 0) > 0);
    default:
      return list;
  }
}

/** Saf: üst özet KPI kartları. */
export function dashboardSummaryCards(summary = {}) {
  const s = summary || {};
  const attn = Number(s.attentionRepos || 0);
  const broken = Number(s.failedCiPrs || 0) + Number(s.conflictingPrs || 0);
  return [
    {
      label: 'Toplam Repo',
      value: String(Number(s.totalRepos || 0)),
      sub: `${Number(s.healthyRepos || 0)} sağlıklı · ${attn} dikkat`,
      tone: attn > 0 ? 'warn' : 'ok',
    },
    {
      label: 'Açık PR',
      value: String(Number(s.totalOpenPrs || 0)),
      sub: `${Number(s.readyPrs || 0)} hazır · ${Number(s.pendingCiPrs || 0)} bekliyor`,
      tone: Number(s.totalOpenPrs || 0) > 0 ? 'accent' : '',
    },
    {
      label: 'Canlı Kuyruk',
      value: String(Number(s.activeQueues || 0)),
      sub: Number(s.activeQueues || 0) > 0 ? 'arka planda çalışıyor' : 'çalışan koşu yok',
      tone: Number(s.activeQueues || 0) > 0 ? 'warn' : '',
    },
    {
      label: 'Kırık / Çakışan',
      value: String(broken),
      sub: `${Number(s.failedCiPrs || 0)} CI kırmızı · ${Number(s.conflictingPrs || 0)} çakışma`,
      tone: broken > 0 ? 'danger' : 'ok',
    },
    {
      label: 'Yerel Çalışma',
      value: String(Number(s.dirtyRepos || 0)),
      sub: `${Number(s.totalDirtyFiles || 0)} kirli dosya · ${Number(s.unpushedRepos || 0)} push bekleyen`,
      tone: Number(s.dirtyRepos || 0) > 0 || Number(s.unpushedRepos || 0) > 0 ? 'warn' : 'ok',
    },
    {
      label: '7 Günlük Aktivite',
      value: String(Number(s.commits7d || 0)),
      sub: `${Number(s.pendingProposals || 0)} bekleyen AI önerisi`,
      tone: '',
    },
  ];
}

/** Saf: tek bir proje kartının görünüm modeli. */
export function dashboardCardModel(repo = {}) {
  const healthMap = {
    healthy: { badge: '✓ Sağlıklı', tone: 'ok' },
    running: { badge: '⏳ İşleniyor', tone: 'accent' },
    warn: { badge: '⚠ Dikkat', tone: 'warn' },
    danger: { badge: '✗ Kritik', tone: 'danger' },
  };
  const h = healthMap[repo.health] || healthMap.healthy;
  const branchText = `${repo.currentBranch || repo.defaultBranch || 'main'}`;
  const syncParts = [];
  if (Number(repo.ahead || 0) > 0) syncParts.push(`↑${repo.ahead}`);
  if (Number(repo.behind || 0) > 0) syncParts.push(`↓${repo.behind}`);
  if (Number(repo.dirtyCount || 0) > 0) syncParts.push(`${repo.dirtyCount} kirli`);
  if (Number(repo.stashCount || 0) > 0) syncParts.push(`${repo.stashCount} stash`);
  const syncText = syncParts.length > 0 ? syncParts.join(' · ') : 'temiz & senkron';

  const allPRs = Array.isArray(repo.openPrs) ? repo.openPrs : [];
  const prSummary = repo.githubLoaded
    ? (repo.openPrCount > 0
      ? `${repo.openPrCount} açık PR (${repo.readyPrCount || 0} hazır · ${repo.pendingPrCount || 0} bekliyor · ${repo.failedPrCount || 0} kırmızı · ${repo.conflictPrCount || 0} çakışma)`
      : 'Açık PR yok')
    : 'GitHub verisi henüz okunmadı (Tazele ile yükle)';

  return {
    id: repo.id || '',
    name: repo.name || repo.id || '',
    active: Boolean(repo.active),
    healthBadge: h.badge,
    healthTone: h.tone,
    branchText,
    defaultBranch: repo.defaultBranch || 'main',
    syncText,
    commits7d: Number(repo.commits7d || 0),
    localBranchCount: Number(repo.localBranchCount || 0),
    githubLoaded: Boolean(repo.githubLoaded),
    prSummary,
    visiblePRs: allPRs.slice(0, 4),
    extraPRCount: Math.max(0, allPRs.length - 4),
    mainCiState: repo.mainCiState || '',
    mainCiWorkflow: repo.mainCiWorkflow || '',
    protectionState: repo.protectionState || 'unknown',
    latestReleaseTag: repo.latestReleaseTag || '',
    latestReleaseState: repo.latestReleaseState || '',
    queueRun: repo.queueRun || null,
    lastQueueStatus: repo.lastQueueStatus || '',
    pendingProposal: Boolean(repo.pendingProposal),
    error: repo.error || '',
  };
}

/** Saf: canlı operasyon satırının görünüm modeli. */
export function dashboardOperationModel(op = {}) {
  const icons = {
    queue_running: '⏳',
    queue_stopped: '■',
    main_ci_failed: '🚨',
    ci_failed: '✗',
    conflict: '⚡',
    proposal: '🤖',
    dirty: '✎',
  };
  const tones = {
    danger: 'danger',
    warn: 'warn',
    info: 'accent',
  };
  return {
    icon: icons[op.kind] || '•',
    tone: tones[op.severity] || '',
    repoId: op.repoId || '',
    repoName: op.repoName || '',
    title: op.title || '',
    detail: op.detail || '',
    action: op.action || 'open_repo',
    actionLabel: op.action === 'open_queue' ? '🚦 Kuyruğu Aç' : '🌐 Tuvali Aç',
  };
}

function appendText(parent, tag, text, cls) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  n.textContent = text;
  parent.appendChild(n);
  return n;
}

async function fetchOverview() {
  if (state.offlineMode && window.LocalFallbackEngine?.dashboardOverview) {
    return window.LocalFallbackEngine.dashboardOverview();
  }
  return apiCall('/api/dashboard', 'GET');
}

async function refreshRepoCall(repoId) {
  if (state.offlineMode && window.LocalFallbackEngine?.refreshDashboardRepo) {
    return window.LocalFallbackEngine.refreshDashboardRepo(repoId);
  }
  return apiCall('/api/dashboard/refresh', 'POST', { repoId });
}

function renderFilters() {
  const box = el.dashboardFilters;
  if (!box) return;
  box.textContent = '';
  const repos = dashState.data?.repos || [];
  FILTERS.forEach((f) => {
    const count = dashboardFilterCards(repos, f.id).length;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = `btn sm dash-filter-btn${dashState.filter === f.id ? ' primary' : ' ghost'}`;
    btn.textContent = `${f.label} (${count})`;
    btn.setAttribute('aria-pressed', String(dashState.filter === f.id));
    btn.addEventListener('click', () => {
      dashState.filter = f.id;
      renderDashboard();
    });
    box.appendChild(btn);
  });
}

function renderDashboard(errorText = '') {
  renderFilters();
  const box = el.dashboardBody;
  if (!box) return;
  box.textContent = '';

  if (errorText) {
    appendText(box, 'div', `Genel bakış alınamadı: ${errorText}`, 'fast-merge-blockers');
    return;
  }
  if (dashState.loading && !dashState.data) {
    appendText(box, 'div', '⏳ Tüm projeler taranıyor...', 'prot-note');
    return;
  }
  const snap = dashState.data;
  if (!snap || !(snap.repos || []).length) {
    const empty = document.createElement('div');
    empty.className = 'dash-empty';
    appendText(empty, 'div', 'Henüz kayıtlı proje yok. Başlamak için bir yerel Git deposu ekleyin.', 'prot-note');
    box.appendChild(empty);
    return;
  }

  // 1. Özet Metrikler Şeridi
  const kpiGrid = document.createElement('div');
  kpiGrid.className = 'dash-kpi-grid';
  dashboardSummaryCards(snap.summary).forEach((k) => {
    const card = document.createElement('div');
    card.className = `dash-kpi-card${k.tone ? ` tone-${k.tone}` : ''}`;
    appendText(card, 'div', k.label, 'dash-kpi-label');
    appendText(card, 'div', k.value, 'dash-kpi-val mono');
    appendText(card, 'div', k.sub, 'dash-kpi-sub');
    kpiGrid.appendChild(card);
  });
  box.appendChild(kpiGrid);

  // 2. Canlı Operasyonlar & İlgi Bekleyenler
  appendText(box, 'div', `Canlı Operasyonlar & İlgi Bekleyenler (${(snap.operations || []).length})`, 'dash-section-title');
  const opsList = document.createElement('div');
  opsList.className = 'dash-ops-list';
  if (!(snap.operations || []).length) {
    appendText(opsList, 'div', '✓ Tüm projeler sakin; bekleyen çakışma, kırık CI veya duran kuyruk yok.', 'prot-note');
  } else {
    snap.operations.slice(0, 12).forEach((rawOp) => {
      const op = dashboardOperationModel(rawOp);
      const row = document.createElement('div');
      row.className = `dash-op-row${op.tone ? ` tone-${op.tone}` : ''}`;
      const info = document.createElement('div');
      info.className = 'dash-op-info';
      appendText(info, 'span', op.icon, 'dash-op-icon');
      appendText(info, 'span', op.repoName, 'chip mono');
      appendText(info, 'span', op.title, 'dash-op-title');
      if (op.detail) appendText(info, 'span', op.detail, 'dash-op-detail');
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'btn ghost sm';
      btn.textContent = op.actionLabel;
      btn.addEventListener('click', () => {
        closeDashboardModal();
        if (op.action === 'open_queue' && dashState.callbacks.onOpenQueue) {
          dashState.callbacks.onOpenQueue(op.repoId);
        } else if (dashState.callbacks.onSwitchRepo) {
          dashState.callbacks.onSwitchRepo(op.repoId);
        }
      });
      row.append(info, btn);
      opsList.appendChild(row);
    });
  }
  box.appendChild(opsList);

  // 3. Repo Kart Izgarası
  const filtered = dashboardFilterCards(snap.repos, dashState.filter);
  appendText(box, 'div', `Projeler (${filtered.length}/${snap.repos.length})`, 'dash-section-title');
  const grid = document.createElement('div');
  grid.className = 'dash-repo-grid';
  if (!filtered.length) {
    appendText(grid, 'div', 'Bu filtreye uyan proje yok.', 'prot-note');
  } else {
    filtered.forEach((rawRepo) => {
      const m = dashboardCardModel(rawRepo);
      const card = document.createElement('article');
      card.className = `dash-repo-card${m.active ? ' active' : ''}`;

      const head = document.createElement('div');
      head.className = 'dash-repo-head';
      const titleWrap = document.createElement('div');
      titleWrap.className = 'dash-repo-title-wrap';
      appendText(titleWrap, 'div', m.name, 'dash-repo-name');
      appendText(titleWrap, 'div', `${m.branchText} · ${m.syncText}`, 'dash-repo-sub mono');
      const badges = document.createElement('div');
      badges.className = 'dash-repo-badges';
      if (m.active) appendText(badges, 'span', 'Etkin', 'chip accent');
      appendText(badges, 'span', m.healthBadge, `chip ${m.healthTone}`);
      head.append(titleWrap, badges);
      card.appendChild(head);

      if (m.error) {
        appendText(card, 'div', `⛔ ${m.error}`, 'fast-merge-blockers');
      } else {
        const stats = document.createElement('div');
        stats.className = 'dash-repo-stats';
        appendText(stats, 'span', `${m.localBranchCount} yerel dal`, 'chip mono');
        appendText(stats, 'span', `${m.commits7d} commit (7g)`, 'chip mono');
        if (m.mainCiState) {
          const ciTone = m.mainCiState === 'FAILURE' ? 'danger' : (m.mainCiState === 'SUCCESS' ? 'ok' : 'warn');
          appendText(stats, 'span', `${m.defaultBranch} CI: ${m.mainCiState}`, `chip ${ciTone} mono`);
        }
        if (m.latestReleaseTag) {
          appendText(stats, 'span', m.latestReleaseTag, 'chip mono');
        }
        if (m.protectionState === 'active') {
          appendText(stats, 'span', '🛡 Korumalı', 'chip ok');
        }
        if (m.queueRun) {
          appendText(stats, 'span', `⏳ Kuyruk ${m.queueRun.merged}/${m.queueRun.total}`, 'chip warn mono');
        }
        if (m.pendingProposal) {
          appendText(stats, 'span', '🤖 AI Öneri', 'chip warn');
        }
        card.appendChild(stats);

        appendText(card, 'div', m.prSummary, `dash-pr-summary${m.githubLoaded ? '' : ' muted'}`);
        if (m.visiblePRs.length > 0) {
          const prList = document.createElement('div');
          prList.className = 'dash-pr-list';
          m.visiblePRs.forEach((pr) => {
            const pRow = document.createElement('div');
            pRow.className = 'dash-pr-row';
            appendText(pRow, 'span', `#${pr.number}`, 'queue-pr mono');
            appendText(pRow, 'span', pr.title || pr.branch, 'dash-pr-title');
            let pLabel = pr.ciState || '—';
            let pTone = '';
            if (pr.hasConflict) { pLabel = 'ÇAKIŞMA'; pTone = 'danger'; }
            else if (pr.ciState === 'FAILURE' || pr.ciState === 'CANCELLED') { pTone = 'danger'; }
            else if (pr.ciState === 'RUNNING' || pr.ciState === 'PENDING') { pTone = 'warn'; }
            else if (pr.ciState === 'SUCCESS') { pTone = 'ok'; }
            appendText(pRow, 'span', pLabel, `chip ${pTone} mono`.trim());
            prList.appendChild(pRow);
          });
          if (m.extraPRCount > 0) {
            appendText(prList, 'div', `+${m.extraPRCount} açık PR daha`, 'dash-pr-more');
          }
          card.appendChild(prList);
        }
      }

      const actions = document.createElement('div');
      actions.className = 'dash-repo-actions';
      const openBtn = document.createElement('button');
      openBtn.type = 'button';
      openBtn.className = 'btn primary sm';
      openBtn.textContent = m.active ? '🌐 Tuvale Dön' : '🌐 Tuvali Aç';
      openBtn.addEventListener('click', () => {
        closeDashboardModal();
        if (!m.active && dashState.callbacks.onSwitchRepo) dashState.callbacks.onSwitchRepo(m.id);
      });
      const queueBtn = document.createElement('button');
      queueBtn.type = 'button';
      queueBtn.className = 'btn ghost sm';
      queueBtn.textContent = '🚦 Kuyruk';
      queueBtn.addEventListener('click', () => {
        closeDashboardModal();
        if (dashState.callbacks.onOpenQueue) dashState.callbacks.onOpenQueue(m.id);
      });
      const refBtn = document.createElement('button');
      refBtn.type = 'button';
      refBtn.className = 'btn ghost sm';
      refBtn.textContent = '🔄 Tazele';
      refBtn.disabled = dashState.refreshingAll;
      refBtn.addEventListener('click', () => runWithBtnBusy(refBtn, 'Tazeleniyor…', async () => {
        try {
          dashState.data = await refreshRepoCall(m.id);
          renderDashboard();
          showToast(`✓ ${m.name} GitHub verisi güncellendi`, 'ok');
        } catch (err) {
          showToast(`Tazelenemedi: ${err?.message || err}`, 'danger');
        }
      }));
      actions.append(openBtn, queueBtn, refBtn);
      card.appendChild(actions);

      grid.appendChild(card);
    });
  }
  box.appendChild(grid);
}

/** Dashboard penceresini açar ve tüm projelerin hızlı yerel + önbellekli GitHub özetini yükler. */
export async function openDashboardModal(callbacks = {}) {
  dashState.callbacks = { ...dashState.callbacks, ...callbacks };
  if (el.dashboardModal) el.dashboardModal.hidden = false;
  if (el.dashboardBody) el.dashboardBody.scrollTop = 0;
  dashState.loading = true;
  renderDashboard();
  try {
    dashState.data = await fetchOverview();
    dashState.loading = false;
    renderDashboard();
  } catch (err) {
    dashState.loading = false;
    renderDashboard(err?.message || String(err));
  }
}

export function closeDashboardModal() {
  if (el.dashboardModal) el.dashboardModal.hidden = true;
}

/** Tüm canlı repoları sırayla (rate-limit dostu, tek tek) yeniler. */
export async function refreshDashboardAll() {
  const repos = dashState.data?.repos || [];
  if (!repos.length || dashState.refreshingAll) return;
  const btn = el.dashboardRefreshAll;
  const run = async () => {
    dashState.refreshingAll = true;
    renderDashboard();
    let okCount = 0;
    let errCount = 0;
    for (const r of repos) {
      if (r.error) continue;
      try {
        dashState.data = await refreshRepoCall(r.id);
        okCount += 1;
        renderDashboard();
      } catch {
        errCount += 1;
      }
    }
    dashState.refreshingAll = false;
    renderDashboard();
    showToast(
      errCount > 0
        ? `⚠ ${okCount} repo tazelendi, ${errCount} repo hata verdi`
        : `✓ ${okCount} repo GitHub verisi güncellendi`,
      errCount > 0 ? 'warn' : 'ok',
    );
  };
  if (btn) await runWithBtnBusy(btn, 'Tazeleniyor…', run);
  else await run();
}
