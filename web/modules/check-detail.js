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

/** "Detay" düğmesi: ilk tıkta yükler ve açar; sonraki tıklarda açıp kapatır. Yükleme sürerken tıklama yok sayılır (çift istek/yarış yok). */
export async function toggleCheckDetail(btn) {
  const row = btn.closest('.ci-check-row');
  const panel = row && row.nextElementSibling;
  if (!panel || !panel.classList.contains('ci-check-detail')) return;
  if (panel.dataset.state === 'loading') return;
  if (!panel.hidden) { panel.hidden = true; return; }
  panel.hidden = false;
  if (panel.dataset.state === 'done') return;
  panel.dataset.state = 'loading';
  panel.textContent = t('chk.loading');
  try {
    const url = btn.dataset.checkUrl || '';
    const d = state.offlineMode && window.LocalFallbackEngine
      ? window.LocalFallbackEngine.checkDetails(url)
      : await apiCall('/api/ci/check', 'POST', { url });
    d.name = d.name || btn.dataset.checkName || '';
    renderCheckDetail(panel, d);
    panel.dataset.state = 'done';
  } catch (e) {
    panel.textContent = '';
    panel.appendChild(node('div', 'ckd-note ckd-error', (e && e.message) || String(e)));
    panel.dataset.state = 'error'; // bir sonraki açışta yeniden denenir
  }
}
