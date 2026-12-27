// web/modules/tour.js - Interactive bilingual (EN/TR) How-To & Spotlight Cockpit Tour
import { el } from './state.js';
import { getLang } from './i18n.js';

const STEPS_EN = [
  {
    targetSelector: '.repo-picker',
    posClass: 'tour-pos-top-left',
    title: '📂 1. Add & Switch Repositories',
    body: `
      <p>Switch instantly between your local Git repos (or simulation demo) from the top picker.</p>
      <div class="tour-flow">
        <span class="tour-pill accent">+ Project</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill">Choose folder</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill ok">Live Cockpit</span>
      </div>
      <p>Each project keeps its own logs, dismissed Radar items, and merge queue state isolated.</p>`,
  },
  {
    targetSelector: null,
    posClass: 'tour-pos-center',
    title: '🚀 2. Reading the Parabolic Canvas',
    body: `
      <p>Your Git lifecycle is drawn across three clear layers:</p>
      <div class="tour-legend-grid">
        <div class="tour-legend-row"><span class="tour-pill sky">Upper · Remote (PR)</span><span>Open GitHub PRs, CI status, and merged green parabolas.</span></div>
        <div class="tour-legend-row"><span class="tour-pill ok">Center · main Spine</span><span>Default branch commits, merge nodes, and main CI health.</span></div>
        <div class="tour-legend-row"><span class="tour-pill purple">Lower · Local</span><span>Unpushed branches, Working Tree, and <strong>⬆ PR #N</strong> fix routes.</span></div>
      </div>`,
  },
  {
    targetSelector: '#btn-new-branch',
    posClass: 'tour-pos-top-right',
    title: '🌿 3. Starting Work: + New Branch vs Working Tree',
    body: `
      <p>Both flows are safe and never drop your uncommitted files:</p>
      <div class="tour-legend-grid">
        <div class="tour-legend-row"><span class="tour-pill ok">+ New Branch</span><span>Best <strong>before</strong> coding — creates a clean branch (Local Only or Push &amp; Open PR).</span></div>
        <div class="tour-legend-row"><span class="tour-pill purple">✏️ Working Tree</span><span>Best if you <strong>already edited files</strong> on <code>main</code> — one click to branch, commit &amp; open PR.</span></div>
      </div>`,
  },
  {
    targetSelector: '#bottom-dock',
    posClass: 'tour-pos-bottom-dock',
    title: '🚨 4. Radar: 1-Click AI CI Fix & Stashes',
    body: `
      <p>The Bottom Dock surfaces failing CI checks, conflicts, action errors, and forgotten stashes:</p>
      <div class="tour-flow">
        <span class="tour-pill danger">CI Failed</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill accent">🤖 Copy AI Prompt</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill sky">⬆ Push (Updates PR)</span>
      </div>
      <p>For forgotten <strong>Stash</strong> entries, click <strong>🔍 View Diff</strong> to inspect before confirming <strong>🗑️ Drop</strong>.</p>`,
  },
  {
    targetSelector: '#canvas-inspector',
    posClass: 'tour-pos-inspector',
    title: '⚡ 5. Zero-Touch Conflict Studio & Inspector',
    body: `
      <p>Click any branch or commit to inspect diffs, switch branches, or launch the <strong>Conflict Studio</strong>:</p>
      <div class="tour-flow">
        <span class="tour-pill warn">Isolated worktree</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill">Per-file strategy</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill ok">go vet &amp; Push</span>
      </div>
      <p>Your active working directory is never modified during conflict detection or resolution.</p>`,
  },
  {
    targetSelector: '#btn-queue',
    posClass: 'tour-pos-top-right',
    title: '🚦 6. Merge Queue & Branch Protection',
    body: `
      <p><strong>🚦 Queue</strong> simulates merging multiple open PRs onto <code>main</code> in order in memory—showing exact cross-PR conflicts before touching anything.</p>
      <p><strong>🛡️ Protection</strong> compares your current GitHub ruleset against Basic / CI / Strict profiles and applies changes only after your confirmation.</p>`,
  },
  {
    targetSelector: '#btn-mcp-connect',
    posClass: 'tour-pos-top-right',
    title: '🔌 7. AI / MCP Bridge & Language Toggle',
    body: `
      <p>Connect Antigravity, Claude Desktop, or Cursor via <strong>🔌 MCP</strong> (28 tools; risky mutations stay locked off by default unless you opt in).</p>
      <p>Use the <strong>EN / TR</strong> button anytime to switch interface language, or reopen this guide from the <strong>?</strong> button.</p>`,
  },
];

const STEPS_TR = [
  {
    targetSelector: '.repo-picker',
    posClass: 'tour-pos-top-left',
    title: '📂 1. Depo Ekle & Proje Değiştir',
    body: `
      <p>Üstteki seçiciden yerel Git depoların (veya simülasyon demosu) arasında anında geçiş yapabilirsin.</p>
      <div class="tour-flow">
        <span class="tour-pill accent">➕ Proje</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill">Klasör seç</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill ok">Canlı Kokpit</span>
      </div>
      <p>Her projenin logları, kapatılan Radar kartları ve kuyruk durumu birbirinden tamamen yalıtılmıştır.</p>`,
  },
  {
    targetSelector: null,
    posClass: 'tour-pos-center',
    title: '🚀 2. Parabolik Ray Tuvalini Okuma',
    body: `
      <p>Git yaşam döngüsü üç net katmanda gösterilir:</p>
      <div class="tour-legend-grid">
        <div class="tour-legend-row"><span class="tour-pill sky">Uzak · Üst Ray (PR)</span><span>Açık GitHub PR'ları, CI durumu ve birleşmiş yeşil paraboller.</span></div>
        <div class="tour-legend-row"><span class="tour-pill ok">Merkez · main Omurgası</span><span>Ana dal commit'leri, merge düğümleri ve main CI sağlığı.</span></div>
        <div class="tour-legend-row"><span class="tour-pill purple">Yerel · Alt Ray</span><span>Pushlanmamış dallar, Çalışma Alanı ve <strong>⬆ PR #N</strong> düzeltme rotaları.</span></div>
      </div>`,
  },
  {
    targetSelector: '#btn-new-branch',
    posClass: 'tour-pos-top-right',
    title: '🌿 3. Yeni İşe Başlama: + Yeni Dal mı, Çalışma Alanı mı?',
    body: `
      <p>İki yol da güvenlidir, kaydedilmemiş dosyalarını asla silmez:</p>
      <div class="tour-legend-grid">
        <div class="tour-legend-row"><span class="tour-pill ok">+ Yeni Dal</span><span>Kod yazmaya <strong>başlamadan önce</strong> temiz dal açmak için (Sadece Yerel veya Push &amp; PR).</span></div>
        <div class="tour-legend-row"><span class="tour-pill purple">✏️ Çalışma Alanı</span><span><code>main</code> üzerinde <strong>zaten dosya değiştirdiysen</strong> tek tıkla dal aç, commit'le ve PR oluştur.</span></div>
      </div>`,
  },
  {
    targetSelector: '#bottom-dock',
    posClass: 'tour-pos-bottom-dock',
    title: '🚨 4. Radar: Tek Tık AI CI Köprüsü & Stash Yönetimi',
    body: `
      <p>Alt çekmece CI hatalarını, çakışmaları, işlem hatalarını ve unutulmuş stash kayıtlarını toplar:</p>
      <div class="tour-flow">
        <span class="tour-pill danger">CI Hatalı</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill accent">🤖 AI İstemi Kopyala</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill sky">⬆ Pushla (PR güncellenir)</span>
      </div>
      <p>Unutulmuş <strong>Stash</strong> kayıtlarını <strong>🔍 İçeriği Gör</strong> ile inceleyip onay vererek <strong>🗑️ Sil</strong>ebilirsin.</p>`,
  },
  {
    targetSelector: '#canvas-inspector',
    posClass: 'tour-pos-inspector',
    title: '⚡ 5. Zero-Touch Çakışma Stüdyosu & Denetçi',
    body: `
      <p>Bir dal veya commit seçtiğinde diff inceleyebilir, dala geçebilir veya <strong>Çakışma Stüdyosu</strong>'nu açabilirsin:</p>
      <div class="tour-flow">
        <span class="tour-pill warn">İzole worktree</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill">Dosya başına strateji</span>
        <span class="tour-arrow">→</span>
        <span class="tour-pill ok">go vet &amp; Push</span>
      </div>
      <p>Çakışma algılama ve çözüm sırasında aktif çalışma dizinine hiç dokunulmaz.</p>`,
  },
  {
    targetSelector: '#btn-queue',
    posClass: 'tour-pos-top-right',
    title: '🚦 6. Merge Kuyruğu & Dal Koruması',
    body: `
      <p><strong>🚦 Kuyruk</strong> seçili PR'ları sırayla <code>main</code>'e birleştirilmiş gibi bellekte simüle eder; dokunmadan önce çakışma sırasını gösterir.</p>
      <p><strong>🛡️ Koruma</strong> mevcut GitHub kurallarını Temel / CI / Sıkı profillerle kıyaslar ve yalnızca senin onayınla uygular.</p>`,
  },
  {
    targetSelector: '#btn-mcp-connect',
    posClass: 'tour-pos-top-right',
    title: '🔌 7. AI / MCP Bağlantısı & Dil Seçimi',
    body: `
      <p><strong>🔌 MCP</strong> ile Antigravity, Claude Desktop veya Cursor'a 28 aracı bağlayabilirsin (riskli yazma araçları varsayılan olarak kapalıdır).</p>
      <p>Üst çubuktan istediğin zaman <strong>EN / TR</strong> dilini veya temayı değiştirebilir, bu rehberi <strong>?</strong> düğmesinden tekrar açabilirsin.</p>`,
  },
];

export function getTourSteps(lang = getLang()) {
  const list = lang === 'tr' ? STEPS_TR : STEPS_EN;
  const word = lang === 'tr' ? 'Adım' : 'Step';
  return list.map((s, i) => ({
    ...s,
    badge: `${word} ${i + 1} / ${list.length}`,
  }));
}

// Backwards-compatible default export for tests/importers
export const TOUR_STEPS = getTourSteps('en');

let activeTourStep = 0;

export function isTourOpen() {
  return Boolean(el.tourCard && !el.tourCard.hidden);
}

export function renderTourStep(stepIdx) {
  const steps = getTourSteps();
  if (stepIdx < 0 || stepIdx >= steps.length) return;
  activeTourStep = stepIdx;
  const step = steps[stepIdx];
  const isTr = getLang() === 'tr';

  document.querySelectorAll('.tour-highlight').forEach((node) => node.classList.remove('tour-highlight'));

  if (step.targetSelector) {
    const targetEl = document.querySelector(step.targetSelector);
    if (targetEl) targetEl.classList.add('tour-highlight');
  }

  if (el.tourCard) {
    el.tourCard.className = `tour-card ${step.posClass || ''}`;
  }
  if (el.tourStepBadge) el.tourStepBadge.textContent = step.badge;
  if (el.tourStepTitle) el.tourStepTitle.textContent = step.title;
  if (el.tourStepBody) el.tourStepBody.innerHTML = step.body;

  if (el.tourPrevBtn) {
    el.tourPrevBtn.disabled = stepIdx === 0;
    el.tourPrevBtn.textContent = isTr ? '◀ Geri' : '◀ Back';
  }
  if (el.tourNextBtn) {
    const isLast = stepIdx === steps.length - 1;
    el.tourNextBtn.textContent = isLast
      ? (isTr ? 'Tamamla ✓' : 'Done ✓')
      : (isTr ? 'Sonraki ▶' : 'Next ▶');
  }

  if (el.tourDots) {
    el.tourDots.innerHTML = '';
    steps.forEach((s, idx) => {
      const dot = document.createElement('button');
      dot.type = 'button';
      dot.className = `tour-dot ${idx === stepIdx ? 'active' : ''}`;
      dot.title = s.title;
      dot.setAttribute('aria-label', s.title);
      dot.addEventListener('click', () => renderTourStep(idx));
      el.tourDots.appendChild(dot);
    });
  }
}

export function refreshTourLanguage() {
  if (isTourOpen()) renderTourStep(activeTourStep);
}

export function startCockpitTour() {
  if (el.tourBackdrop) el.tourBackdrop.hidden = false;
  if (el.tourCard) el.tourCard.hidden = false;
  renderTourStep(0);
}

export function closeTour() {
  if (el.tourBackdrop) el.tourBackdrop.hidden = true;
  if (el.tourCard) el.tourCard.hidden = true;
  document.querySelectorAll('.tour-highlight').forEach((node) => node.classList.remove('tour-highlight'));
}

export function nextTourStep() {
  const steps = getTourSteps();
  if (activeTourStep < steps.length - 1) {
    renderTourStep(activeTourStep + 1);
  } else {
    closeTour();
  }
}

export function prevTourStep() {
  if (activeTourStep > 0) {
    renderTourStep(activeTourStep - 1);
  }
}
