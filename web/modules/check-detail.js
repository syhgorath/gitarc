// web/modules/check-detail.js - CI kontrolünün "Detay"ı: GitHub'a gitmeden adımlar ve günlük uygulamanın içinde açılır (SALT OKUNUR).
// Sunucu (internal/gitengine/check_detail.go) `gh run view` ile okur. Adım adları ve günlük satırları güvenilmeyen metindir:
// yalnızca textContent / DOM API ile yazılır.
import { state } from './state.js';
import { apiCall } from './api.js';
import { t } from './i18n.js';

const STEP_ICON = { SUCCESS: '✅', FAILURE: '❌', SKIPPED: '⏭️', CANCELLED: '🚫', IN_PROGRESS: '⏳', QUEUED: '🕓', PENDING: '🕓' };

/** Adımın simgesi (saf): önce sonuç, yoksa durum; bilinmeyen → '•' (başarı varsayılmaz). */
export function stepIcon(step) {
  const c = String(step?.conclusion || '').toUpperCase();
  const s = String(step?.status || '').toUpperCase();
  return STEP_ICON[c] || STEP_ICON[s] || '•';
}

function node(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text != null) n.textContent = text;
  return n;
}

export function renderCheckDetail(panel, d) {
  panel.textContent = '';
  const head = node('div', 'ckd-head');
  head.appendChild(node('strong', '', d.name || ''));
  const st = String(d.conclusion || d.status || '').toUpperCase();
  if (st) head.appendChild(node('span', 'chip sm mono', st));
  if (d.url) {
    const copy = node('button', 'btn ghost sm', t('chk.copyLink'));
    copy.type = 'button';
    copy.addEventListener('click', async () => {
      try { await navigator.clipboard.writeText(d.url); copy.textContent = t('chk.copied'); } catch { copy.textContent = d.url; }
    });
    head.appendChild(copy);
  }
  panel.appendChild(head);
  (d.notes || []).forEach((n) => panel.appendChild(node('div', 'ckd-note', n)));
  if ((d.steps || []).length) {
    const ul = node('ul', 'ckd-steps');
    d.steps.forEach((s) => {
      const li = node('li', 'ckd-step');
      li.appendChild(node('span', 'ckd-icon', stepIcon(s)));
      li.appendChild(node('span', 'ckd-name', s.name || ''));
      ul.appendChild(li);
    });
    panel.appendChild(ul);
  }
  if (d.log) {
    if (d.logTruncated) panel.appendChild(node('div', 'ckd-note', t('chk.truncated')));
    panel.appendChild(node('pre', 'terminal-box ckd-log', d.log));
  }
}

const openCheckUrls = new Set();
const checkDetailCache = new Map(); // url -> { data, error, scrollTop }

function isUnfinishedStatus(d) {
  const st = String(d?.conclusion || d?.status || '').toUpperCase();
  return !st || st === 'IN_PROGRESS' || st === 'QUEUED' || st === 'PENDING';
}

export function isCheckDetailOpen(url) {
  return openCheckUrls.has(url || '');
}

export function resetCheckDetailState() {
  openCheckUrls.clear();
  checkDetailCache.clear();
}

/** Yeniden çizim (innerHTML) öncesinde açık panellerin günlük kaydırma konumunu saklar. */
export function captureCheckDetailScroll(root) {
  if (!root || typeof root.querySelectorAll !== 'function') return;
  root.querySelectorAll('[data-check-url]').forEach((btn) => {
    const url = btn.dataset?.checkUrl || '';
    if (!url || !openCheckUrls.has(url)) return;
    const row = btn.closest('.ci-check-row');
    const panel = row && row.nextElementSibling;
    if (!panel || panel.hidden) return;
    const logEl = panel.querySelector?.('.ckd-log');
    if (logEl && checkDetailCache.has(url)) {
      checkDetailCache.get(url).scrollTop = logEl.scrollTop || 0;
    }
  });
}

async function loadCheckDetail(btn, panel, url, { force = false } = {}) {
  if (panel.dataset.state === 'loading') return;
  panel.dataset.state = 'loading';
  panel.textContent = t('chk.loading');
  try {
    const d = state.offlineMode && window.LocalFallbackEngine
      ? window.LocalFallbackEngine.checkDetails(url)
      : await apiCall('/api/ci/check', 'POST', { url });
    d.name = d.name || btn.dataset.checkName || '';
    const prevScroll = force ? (checkDetailCache.get(url)?.scrollTop || 0) : 0;
    checkDetailCache.set(url, { data: d, error: '', scrollTop: prevScroll });
    if (!openCheckUrls.has(url)) {
      panel.hidden = true;
      panel.dataset.state = 'done';
      return;
    }
    renderCheckDetail(panel, d);
    const logEl = panel.querySelector?.('.ckd-log');
    if (logEl && prevScroll > 0) logEl.scrollTop = prevScroll;
    panel.dataset.state = 'done';
    panel.hidden = false;
  } catch (e) {
    const msg = (e && e.message) || String(e);
    checkDetailCache.set(url, { data: null, error: msg, scrollTop: 0 });
    panel.textContent = '';
    panel.appendChild(node('div', 'ckd-note ckd-error', msg));
    panel.dataset.state = 'error'; // bir sonraki açışta yeniden denenir
    panel.hidden = !openCheckUrls.has(url);
  }
}

/** "Detay" düğmesi: ilk tıkta yükler ve açar; sonraki tıklarda açıp kapatır. Yükleme sürerken tıklama yok sayılır (çift istek/yarış yok). */
export async function toggleCheckDetail(btn) {
  const row = btn.closest('.ci-check-row');
  const panel = row && row.nextElementSibling;
  if (!panel || !panel.classList.contains('ci-check-detail')) return;
  const url = btn.dataset?.checkUrl || '';
  if (panel.dataset.state === 'loading') return;
  if (!panel.hidden) {
    panel.hidden = true;
    if (url) openCheckUrls.delete(url);
    return;
  }
  if (url) openCheckUrls.add(url);
  panel.hidden = false;
  if (panel.dataset.state === 'done') return;
  const cached = url ? checkDetailCache.get(url) : null;
  if (cached && cached.data) {
    renderCheckDetail(panel, cached.data);
    panel.dataset.state = 'done';
    const logEl = panel.querySelector?.('.ckd-log');
    if (logEl && cached.scrollTop > 0) logEl.scrollTop = cached.scrollTop;
    if (isUnfinishedStatus(cached.data)) {
      await loadCheckDetail(btn, panel, url, { force: true });
    }
    return;
  }
  await loadCheckDetail(btn, panel, url);
}

/** Inspector yeniden çizildikten sonra açık bırakılan Detay panellerini (ve kaydırma konumlarını) geri yükler. */
export function restoreOpenCheckDetails(root) {
  if (!root || typeof root.querySelectorAll !== 'function' || openCheckUrls.size === 0) return;
  root.querySelectorAll('[data-check-url]').forEach((btn) => {
    const url = btn.dataset?.checkUrl || '';
    if (!url || !openCheckUrls.has(url)) return;
    const row = btn.closest('.ci-check-row');
    const panel = row && row.nextElementSibling;
    if (!panel || !panel.classList.contains('ci-check-detail')) return;
    panel.hidden = false;
    const cached = checkDetailCache.get(url);
    if (cached && cached.data) {
      renderCheckDetail(panel, cached.data);
      panel.dataset.state = 'done';
      const logEl = panel.querySelector?.('.ckd-log');
      if (logEl && cached.scrollTop > 0) logEl.scrollTop = cached.scrollTop;
    } else if (cached && cached.error) {
      panel.textContent = '';
      panel.appendChild(node('div', 'ckd-note ckd-error', cached.error));
      panel.dataset.state = 'error';
    } else {
      loadCheckDetail(btn, panel, url);
    }
  });
}
