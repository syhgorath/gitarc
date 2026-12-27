// web/modules/prune.js - Prune & Leftover Report modal (shows cleanable, worktree-locked, and protected leftovers)
import { state, el } from './state.js';
import { esc, showToast } from './utils.js';
import { t, getLang } from './i18n.js';

let onPruneCallback = null;

function isLeftoverBranch(b) {
  if (!b || b.longLived || b.id === 'local-wip-working-tree' || b.id === 'local-spine-unpushed' || String(b.id || '').startsWith('local-wip-')) {
    return false;
  }
  const mergedPR = Boolean(b.pr && b.pr.reviewState === 'MERGED' && !(b.remoteAhead > 0));
  return Boolean(b.originGone || b.state === 'gone' || b.state === 'merged' || mergedPR);
}

/** Saf: dalları "temizlenebilir", "başka klasörde (worktree) açık olduğu için kilitli" ve "diğer korunanlar" olarak ayırır. */
export function classifyPruneReport(branches) {
  const en = getLang() === 'en';
  const prunable = [];
  const worktreeLocked = [];
  const otherProtected = [];

  (branches || []).forEach((b) => {
    if (!b || b.longLived || b.id === 'local-wip-working-tree' || b.id === 'local-spine-unpushed' || String(b.id || '').startsWith('local-wip-')) {
      return;
    }
    if (b.prunable) {
      const reasons = [];
      if (b.state === 'merged' || (b.pr && b.pr.reviewState === 'MERGED')) reasons.push(en ? 'merged' : 'birleşmiş');
      else if (b.originGone || b.state === 'gone') reasons.push(en ? 'remote deleted' : 'uzakta silinmiş');
      if (b.hasLocal) reasons.push(en ? 'local' : 'yerel');
      if (b.hasRemote) reasons.push(en ? 'remote' : 'uzak');
      prunable.push({ id: b.id, name: b.name, reason: reasons.join(' · ') });
      return;
    }
    if (!isLeftoverBranch(b)) return;
    if (b.worktreePath) {
      const safePath = String(b.worktreePath).replace(/"/g, '\\"');
      worktreeLocked.push({
        id: b.id,
        name: b.name,
        worktreePath: b.worktreePath,
        removeCmd: `git worktree remove "${safePath}"`,
      });
      return;
    }
    if (b.isHead && (b.uncommittedCount || 0) > 0) {
      otherProtected.push({
        id: b.id,
        name: b.name,
        reason: en
          ? `Active branch has ${b.uncommittedCount} uncommitted file(s)`
          : `Aktif dalda ${b.uncommittedCount} kaydedilmemiş dosya var`,
      });
    }
  });

  return { prunable, worktreeLocked, otherProtected };
}

function renderPruneModal() {
  const host = el['prune-body'];
  if (!host) return;
  const rep = classifyPruneReport(state.snapshot?.branches || []);
  const allEmpty = rep.prunable.length === 0 && rep.worktreeLocked.length === 0 && rep.otherProtected.length === 0;

  if (allEmpty) {
    host.innerHTML = `<div class="prune-empty">${esc(t('prune.empty'))}</div>`;
    return;
  }

  const cleanListHtml = rep.prunable.length
    ? `<div class="prune-list">${rep.prunable.map((item) => `
      <div class="prune-row">
        <code class="mono">${esc(item.name)}</code>
        <span class="chip ok sm">${esc(item.reason || t('prune.cleanable'))}</span>
      </div>`).join('')}</div>`
    : `<div class="rel-hint">${esc(t('prune.noCleanable'))}</div>`;

  const lockedHtml = rep.worktreeLocked.length
    ? `<div class="prune-section warn">
      <div class="prune-sec-head">
        <strong>${esc(t('prune.locked.title').replace('{n}', String(rep.worktreeLocked.length)))}</strong>
      </div>
      <div class="rel-hint">${esc(t('prune.locked.hint'))}</div>
      <div class="prune-list">${rep.worktreeLocked.map((item) => `
        <div class="prune-row locked">
          <div class="prune-row-main">
            <code class="mono">${esc(item.name)}</code>
            <span class="chip warn sm">${esc(t('prune.locked.badge'))}</span>
          </div>
          <div class="prune-row-cmd">
            <code class="mono">${esc(item.removeCmd)}</code>
            <button type="button" class="btn ghost sm" data-prune-copy="${esc(item.removeCmd)}" title="${esc(t('prune.copyCmd'))}">📋</button>
          </div>
        </div>`).join('')}</div>
    </div>`
    : '';

  const protectedHtml = rep.otherProtected.length
    ? `<div class="prune-section">
      <div class="prune-sec-head">
        <strong>${esc(t('prune.protected.title').replace('{n}', String(rep.otherProtected.length)))}</strong>
      </div>
      <div class="prune-list">${rep.otherProtected.map((item) => `
        <div class="prune-row">
          <code class="mono">${esc(item.name)}</code>
          <span class="chip sm">${esc(item.reason)}</span>
        </div>`).join('')}</div>
    </div>`
    : '';

  host.innerHTML = `
    <div class="prune-section">
      <div class="prune-sec-head">
        <strong>${esc(t('prune.cleanable.title').replace('{n}', String(rep.prunable.length)))}</strong>
        <button type="button" class="btn warn sm" id="prune-run-btn" ${rep.prunable.length === 0 ? 'disabled' : ''}>${esc(t('prune.runBtn').replace('{n}', String(rep.prunable.length)))}</button>
      </div>
      ${cleanListHtml}
    </div>
    ${lockedHtml}
    ${protectedHtml}
  `;

  host.querySelectorAll('button[data-prune-copy]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const cmd = btn.dataset.pruneCopy || '';
      try {
        await navigator.clipboard.writeText(cmd);
        showToast(t('prune.copied'), 'ok');
      } catch {
        showToast(t('prune.copyFail'), 'warn');
      }
    });
  });

  const runBtn = host.querySelector('#prune-run-btn');
  runBtn?.addEventListener('click', async () => {
    if (!onPruneCallback || rep.prunable.length === 0) return;
    await onPruneCallback(runBtn);
    renderPruneModal();
  });
}

export function openPruneModal(onPrune) {
  if (!el['prune-modal']) return;
  onPruneCallback = onPrune || null;
  el['prune-modal'].hidden = false;
  renderPruneModal();
}

export function closePruneModal() {
  if (el['prune-modal']) el['prune-modal'].hidden = true;
}
