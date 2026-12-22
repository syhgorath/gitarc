// web/modules/compare.js - Dal/ray karşılaştırma penceresi: "beta'da ne var, main'de ne yok?" (SALT OKUNUR).
// Sunucu (internal/gitengine/branch_compare.go) hesaplar; burada yalnızca gösterilir. Commit başlıkları ve dosya yolları
// güvenilmeyen metindir: yalnızca textContent / DOM API ile yazılır.
import { state } from './state.js';
import { apiCall } from './api.js';
import { t } from './i18n.js';

const view = { seq: 0 };

/** Seçilebilecek dal/ray adları: ana dal, çoklu ortam rayları, sonra açık dallar (yinelenmeden, sentetik kartlar hariç). */
export function compareBranchNames(snap) {
  const names = [];
  const add = (n) => { if (n && typeof n === 'string' && !names.includes(n)) names.push(n); };
  add(snap?.repo?.defaultBranch);
  (snap?.repo?.tracks || []).forEach((tr) => add(tr?.name));
  (snap?.branches || []).forEach((b) => {
    if (b.state !== 'open' || b.historyOnly) return;
    if (String(b.id || '').startsWith('local-')) return;
    add(b.parentBranch || b.name);
  });
  return names;
}

/** Açılışta varsayılan çift: [ana dal, ilk diğer ray/dal]. */
export function defaultComparePair(snap) {
  const names = compareBranchNames(snap);
  const base = snap?.repo?.defaultBranch || names[0] || '';
  const head = names.find((n) => n !== base) || '';
  return [base, head];
}

/** Tek satırlık sonuç başlığı (saf). */
export function compareHeadline(c) {
  if (!c) return '';
  if (c.identical && !c.ahead && !c.behind) return t('cmp.same');
  if (c.identical) return t('cmp.sameContent');
  const files = (c.files || []).length;
  return t('cmp.headline')
    .replaceAll('{head}', c.head).replaceAll('{ahead}', String(c.ahead || 0))
    .replaceAll('{base}', c.base).replaceAll('{behind}', String(c.behind || 0))
    .replaceAll('{files}', String(files)).replaceAll('{adds}', String(c.additions || 0)).replaceAll('{dels}', String(c.deletions || 0));
}

/** Saf: iki "yalnızca şurada" sütunu, seçicilerle AYNI sırada: sol = base (soldaki seçici), sağ = head (sağdaki seçici). */
export function compareColumns(c) {
  return [
    { branch: c.base, commits: c.behindCommits || [], total: c.behind || 0 },
    { branch: c.head, commits: c.aheadCommits || [], total: c.ahead || 0 },
  ];
}

function node(tag, cls, text) {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text != null) n.textContent = text;
  return n;
}

function commitList(title, commits, total) {
  const box = node('div', 'cmp-col');
  box.appendChild(node('h4', 'cmp-col-title', `${title} (${total})`));
  if (!commits.length) {
    box.appendChild(node('div', 'cmp-empty', t('cmp.none')));
    return box;
  }
  const ul = node('ul', 'cmp-commits');
  commits.forEach((c) => {
    const li = node('li', 'cmp-commit');
    li.appendChild(node('code', 'cmp-sha', c.shortSha || ''));
    li.appendChild(node('span', 'cmp-subject', c.subject || ''));
    if (c.when) li.appendChild(node('span', 'cmp-when', c.when));
    ul.appendChild(li);
  });
  box.appendChild(ul);
  if (total > commits.length) box.appendChild(node('div', 'cmp-empty', t('cmp.more').replace('{n}', String(total - commits.length))));
  return box;
}

export function renderCompare(c) {
  const out = document.getElementById('compare-result');
  if (!out) return;
  out.textContent = '';
  out.appendChild(node('div', 'cmp-headline' + (c.identical ? ' cmp-same' : ''), compareHeadline(c)));
  (c.notes || []).forEach((n) => out.appendChild(node('div', 'cmp-note', n)));
  const cols = node('div', 'cmp-cols');
  compareColumns(c).forEach((col) => cols.appendChild(commitList(t('cmp.onlyIn').replace('{b}', col.branch), col.commits, col.total)));
  out.appendChild(cols);
  const files = c.files || [];
  const fbox = node('div', 'cmp-files');
  fbox.appendChild(node('h4', 'cmp-col-title', t('cmp.files').replace('{n}', String(files.length)).replace('{adds}', String(c.additions || 0)).replace('{dels}', String(c.deletions || 0))));
  if (!files.length) fbox.appendChild(node('div', 'cmp-empty', t('cmp.noFiles')));
  files.forEach((f) => {
    const row = node('div', 'cmp-file');
    row.appendChild(node('span', 'cmp-status cmp-st-' + (f.status || 'M'), f.status || 'M'));
    row.appendChild(node('span', 'cmp-path', f.path));
    if (f.additions || f.deletions) {
      row.appendChild(node('span', 'cmp-add', '+' + (f.additions || 0)));
      row.appendChild(node('span', 'cmp-del', '−' + (f.deletions || 0)));
    }
    fbox.appendChild(row);
  });
  if (c.truncated) fbox.appendChild(node('div', 'cmp-empty', t('cmp.truncated')));
  out.appendChild(fbox);
}

function fillSelect(sel, names, value) {
  sel.textContent = '';
  names.forEach((n) => { const o = document.createElement('option'); o.value = n; o.textContent = n; sel.appendChild(o); });
  if (value && names.includes(value)) sel.value = value;
}

export async function runCompare() {
  const baseSel = document.getElementById('compare-base');
  const headSel = document.getElementById('compare-head');
  const out = document.getElementById('compare-result');
  if (!baseSel || !headSel || !out) return;
  const base = baseSel.value;
  const head = headSel.value;
  if (!base || !head) { out.textContent = t('cmp.pick'); return; }
  const seq = ++view.seq;
  out.textContent = t('cmp.loading');
  try {
    const res = state.offlineMode && window.LocalFallbackEngine
      ? window.LocalFallbackEngine.compareBranches(base, head)
      : await apiCall('/api/branch/compare', 'POST', { base, head });
    if (seq !== view.seq) return;
    renderCompare(res);
  } catch (e) {
    if (seq !== view.seq) return;
    out.textContent = '';
    out.appendChild(node('div', 'cmp-note cmp-error', (e && e.message) || String(e)));
  }
}

export function openCompareModal(pair) {
  const modal = document.getElementById('compare-modal');
  const baseSel = document.getElementById('compare-base');
  const headSel = document.getElementById('compare-head');
  if (!modal || !baseSel || !headSel) return;
  const names = compareBranchNames(state.snapshot);
  const [b, h] = pair && pair[0] ? pair : defaultComparePair(state.snapshot);
  fillSelect(baseSel, names, b);
  fillSelect(headSel, names, h);
  modal.hidden = false;
  runCompare();
}

export function closeCompareModal() {
  const modal = document.getElementById('compare-modal');
  if (modal) modal.hidden = true;
}

export function swapCompare() {
  const baseSel = document.getElementById('compare-base');
  const headSel = document.getElementById('compare-head');
  if (!baseSel || !headSel) return;
  const tmp = baseSel.value;
  baseSel.value = headSel.value;
  headSel.value = tmp;
  runCompare();
}
