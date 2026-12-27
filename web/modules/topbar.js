// web/modules/topbar.js - Üst çubuk (mod rozeti, depo seçici, temizle/koruma/sürüm düğmeleri) ve sağ üstteki
// "main ↔ origin/main" senkron rozeti. Metin ve durum kararları saf fonksiyonlardadır (Node'da test edilir);
// `renderTopbar` yalnızca bunları DOM'a yazar.
import { state, el } from './state.js';
import { esc } from './utils.js';
import { summarizeSync, protectionView, mainCIView, loadingHintView } from './syncsteps.js';
import { queueBatchSummary, publishCandidatesCount } from './queue.js';
import { t } from './i18n.js';

export function modeLabel(repo, offline) {
  if (offline) return t('mode.offline');
  if (repo.mode === 'none') return t('mode.none');
  return repo.mode === 'live' ? t('mode.live') : t('mode.sim');
}

// Kokpitin kipi: "proje yok" (karşılama paneli) ve "demo" (sahte veri şeridi). Demo yalnızca bilerek istenince
// (`gitarc -repo sim`) ya da sunucusuz açılışta görünür; gerçek bir depoyla karıştırılmasın diye belirgin işaretlenir.
export function modeView(repo, offline = false) {
  const mode = repo?.mode || 'live';
  return {
    noProject: mode === 'none' && !offline,
    demo: mode === 'simulation' || (offline && mode !== 'live'),
  };
}

// Güncelleme durumu satırı (koruma penceresindeki "Sürüm & güncelleme" kartı). `res`: /api/system/update-check yanıtı (yoksa anlık
// görüntüdeki son bilinen değerler). Denetim hiç yapılmadıysa "güncel" DENMEZ: "henüz denetlenmedi".
export function updateStatusText(repo, res = null) {
  const cur = res?.currentVersion || repo?.appVersion || '';
  if (res?.sourceBuild || (!res && repo?.sourceBuild)) return `dev${(res?.buildRev || repo?.buildRev) ? ` · ${res?.buildRev || repo.buildRev}` : ''} · ${t('upd.sourceBuild')}`;
  if (res?.checkError) return `Denetlenemedi (ağ/erişim): ${res.checkError}`;
  const latest = res?.latestVersion || repo?.latestVersion || '';
  const avail = res ? Boolean(res.updateAvailable) : Boolean(repo?.updateAvailable);
  if (avail) return `⬆ v${latest} (current v${cur})`;
  if (latest) return `${t('upd.upToDate')} (v${cur})`;
  return `v${cur} · ${t('upd.notChecked')}`;
}

// "Güncelle" düğmesi ve not: yalnızca sunucu "kurulabilir" (imzalı dosya var, imzacı tanımlı, takım modu değil) derse düğme görünür; aksi halde
// NEDEN yazılır ve kaynaktan güncelleme komutu önerilir. Denetim hatası/güncel durumda ikisi de boş.
export function updateActionModel(res) {
  if (!res || res.checkError) return { showApply: false, label: '', version: '', note: '' };
  // Güncel/eski: düğme yok ama NEDEN söylenir (örn. kararlı kanalın en yenisi, kurulu beta'dan eski; ya da beta bilgisi okunamadı).
  if (!res.updateAvailable) return { showApply: false, label: '', version: '', note: [res.note, res.channelNote].filter(Boolean).join(' · ') };
  if (res.installable) {
    return { showApply: true, label: `⬇️ v${res.latestVersion} sürümüne güncelle`, version: res.latestVersion, note: `İndirilir, imzası doğrulanır, çalışan ikili değiştirilir (eskisi yedeklenir). Sonra GitArc\'ı yeniden başlatın.${res.channelNote ? ` ${res.channelNote}` : ''}` };
  }
  return { showApply: false, label: '', version: '', note: `Otomatik kurulamıyor: ${res.note || 'bu sürüm için imzalı dosya yok'}. Kaynaktan: ${res.updateCommand || 'git pull --ff-only origin main && go build -o gitarc .'}` };
}

export function versionView(repo) {
  if (repo.sourceBuild) { // kaynaktan derlenmiş: sürüm numarası gerçeği yansıtmaz → "dev · <sha>", güncelleme önerisi yok
    return { text: `dev${repo.buildRev ? ` · ${repo.buildRev}` : ''}${repo.teamMode ? ' · TEAM' : ''}`, className: 'btn mono ghost' };
  }
  const text = `v${repo.appVersion || '0.10.0'}${repo.teamMode ? ' · TEAM' : ''}${repo.updateAvailable ? ' ⬆ Güncelle' : ''}`;
  return { text, className: `btn mono ${repo.updateAvailable ? 'warn' : 'ghost'}` };
}

// Temizlenebilir (silinmiş/birleşmiş kalıntı) dal sayısı.
/** Saf: üst çubuktaki "Şu an: <dal>" çipi. Dal adı canlı depoda sunucudan (repo.currentBranch), demo/yedek motorda HEAD dalından gelir.
 *  Ana dalda değilsen (ya da kaydedilmemiş dosya varsa) dikkat çeker; dal bilinmiyorsa (detached HEAD / proje yok) çip gizlenir. */
export function headChipModel(repo, branches = []) {
  const name = repo?.currentBranch || (branches || []).find((b) => b.isHead)?.name || '';
  if (!name || repo?.mode === 'none') return { show: false, text: '', title: '', tone: 'neutral' };
  const def = repo?.defaultBranch || 'main';
  const dirty = Number(repo?.dirtyCount) || 0;
  const off = name !== def;
  const text = `🌿 ${name}${dirty > 0 ? ` · ${dirty} ${t('head.uncommitted')}` : ''}`;
  const title = off
    ? `Çalışma klasörü şu an "${name}" dalında (${def} değil)${dirty > 0 ? `; ${dirty} dosya kaydedilmemiş` : ''}.`
    : `Çalışma klasörü ana dalda (${def})${dirty > 0 ? `; ${dirty} dosya kaydedilmemiş` : ''}.`;
  return { show: true, text, title, tone: off ? 'off-default' : 'on-default' };
}

export function cleanableCount(branches) {
  return (branches || []).filter((b) => b.prunable).length;
}

// Senkron rozetinin metni, sağlık durumu ve ipucu (DOM yok).
export function syncBadgeModel(repo) {
  const ahead = repo.ahead || 0;
  const behind = repo.behind || 0;
  const remoteName = repo.remoteName || 'origin';
  const defBranch = repo.defaultBranch || 'main';
  const isSynced = ahead === 0 && behind === 0;
  const text = isSynced
    ? `${defBranch} ↔ ${remoteName}/${defBranch} (Synced)`
    : `${defBranch} ↔ ${remoteName}/${defBranch}  ↑${ahead} · ↓${behind}`;
  // "Synced" yalnızca yerel origin/main referansına bakar; hangi verinin eski veya eksik olduğunu
  // veri toplama adımları (2. satır) gösterir.
  const sync = summarizeSync(repo.syncSteps);
  const healthy = isSynced && (sync.items.length === 0 || sync.allOk);
  const stepsHint = sync.items.length ? `\n\nVeri toplama:\n${sync.title}` : '';
  const title = isSynced
    ? `${defBranch} ile ${remoteName}/${defBranch} eşitlendi · Eşitlemek için tıklayın (git fetch & fast-forward)${stepsHint}`
    : `Fark var (↑${ahead} / ↓${behind}) · Şimdi senkronize etmek için tıklayın!${stepsHint}`;
  return { text, isSynced, healthy, title, steps: sync.items, skewed: isSynced ? !healthy : true };
}

// Proje seçicideki etiket: onay bekleyen öneri kartı olan projenin önünde 📥, arka planda kuyruk koşusu süren projenin önünde ⏳ rozeti.
export function repoOptionLabel(r) {
  // ⏳: bu projede arka planda bir kuyruk koşusu sürüyor (başka projedeyken de görünsün).
  return `${r?.queueRunning ? '⏳ ' : ''}${r?.pendingProposal ? '📥 ' : ''}${r?.name || ''}`;
}

function renderRepoSelect(snap) {
  if (!el.repoSelect) return;
  const currentVal = snap.repo.id;
  // Değer VE etiket karşılaştırılır: yalnızca rozet değişince de seçici yeniden çizilir.
  const existingOptions = Array.from(el.repoSelect.options).map((o) => `${o.value}|${o.textContent}`);
  const newOptions = (snap.repos || []).map((r) => `${r.id}|${repoOptionLabel(r)}`);
  const needsRebuild = existingOptions.join(',') !== newOptions.join(',');

  if (needsRebuild || el.repoSelect.options.length === 0) {
    el.repoSelect.innerHTML = '';
    (snap.repos || []).forEach((r) => {
      const opt = document.createElement('option');
      opt.value = r.id;
      opt.textContent = repoOptionLabel(r);
      if (r.pendingProposal) opt.title = 'Bu projede onay bekleyen bir öneri kartı var';
      if (r.id === snap.repo.id) opt.selected = true;
      el.repoSelect.appendChild(opt);
    });
    if ((snap.repos || []).length === 0) {
      const opt = document.createElement('option');
      opt.value = '';
      opt.textContent = 'Proje yok — Proje Ekle ile başlayın';
      opt.selected = true;
      el.repoSelect.appendChild(opt);
    }
  } else {
    el.repoSelect.value = currentVal;
  }
}

function renderSyncBadge(snap) {
  if (!el.spineSyncBadge) return;
  const m = syncBadgeModel(snap.repo);
  if (el.canvasSyncText) {
    el.canvasSyncText.textContent = m.text;
  } else {
    el.spineSyncBadge.textContent = m.text;
  }
  const stepsEl = document.getElementById('canvas-sync-steps');
  if (stepsEl) {
    // Tüm adımlar temiz ve dal senkronken tek satır sakin hap göster; çalışan/hatalı adım varsa 2. satırı aç
    stepsEl.hidden = m.steps.length === 0 || m.healthy;
    stepsEl.innerHTML = m.steps
      .map((i) => `<span class="sync-step ${i.tone}" title="${esc(i.title)}">${esc(i.text)}</span>`)
      .join('');
  }
  if (el.canvasSyncDot) {
    el.canvasSyncDot.className = `sync-dot ${m.healthy ? 'synced' : 'pending'}`;
  }
  if (m.isSynced) {
    el.spineSyncBadge.classList.toggle('skewed', m.skewed);
  } else {
    el.spineSyncBadge.classList.add('skewed');
  }
  el.spineSyncBadge.title = m.title;

  const pushBtn = document.getElementById('btn-canvas-push-spine');
  if (pushBtn) {
    const r = snap.repo || {};
    const ahead = r.ahead || 0;
    const def = r.defaultBranch || 'main';
    const show = ahead > 0 && r.mode !== 'none';
    pushBtn.hidden = !show;
    if (show) {
      const blocked = Boolean(r.branchProtected || r.teamMode || (r.behind || 0) > 0);
      pushBtn.disabled = blocked;
      if (r.branchProtected) {
        pushBtn.className = 'btn ghost sm canvas-push-spine-btn';
        pushBtn.textContent = `🔒 ${def} ↑${ahead}`;
        pushBtn.title = `${def} koruma altında: doğrudan push edilemez. '+ New Branch' ile dal açıp PR gönderin.`;
      } else if ((r.behind || 0) > 0) {
        pushBtn.className = 'btn ghost sm canvas-push-spine-btn';
        pushBtn.textContent = `⬆ Push ${def} (↑${ahead})`;
        pushBtn.title = `Uzak ${def} ileride (↓${r.behind}); önce sağdaki sync rozetiyle eşitleyin.`;
      } else {
        pushBtn.className = 'btn primary sm canvas-push-spine-btn';
        pushBtn.textContent = `⬆ Push ${def} (↑${ahead})`;
        pushBtn.title = `${def} üzerindeki ${ahead} yerel commit'i uzağa pushla (git push ${r.remoteName || 'origin'} ${def})`;
      }
    }
  }
}

export function renderTopbar(callbacks = {}) {
  const snap = state.snapshot;
  if (!snap) return;

  const hint = loadingHintView(snap.repo);
  if (el.loadingHint) {
    el.loadingHint.hidden = !hint;
    if (hint) {
      el.loadingHint.textContent = hint.text;
      el.loadingHint.setAttribute('title', hint.title);
    }
  }

  const view = modeView(snap.repo, state.offlineMode);
  document.body.classList.toggle('no-project', view.noProject);
  document.body.classList.toggle('demo-mode', view.demo);

  if (el.modeBadge) el.modeBadge.textContent = modeLabel(snap.repo, state.offlineMode);
  if (el.engineStatus) el.engineStatus.textContent = snap.repo.mode === 'live' ? t('status.liveConnected') : (snap.repo.mode === 'none' ? t('status.noProject') : t('status.simReady'));

  renderRepoSelect(snap);
  const head = headChipModel(snap.repo, snap.branches);
  if (el.headChip) {
    el.headChip.hidden = !head.show;
    el.headChip.textContent = head.text;
    el.headChip.title = head.title;
    el.headChip.className = `head-chip ${head.tone}`;
  }

  if (el.btnRemoveProject) el.btnRemoveProject.hidden = snap.repo.mode !== 'live';
  const cleanable = cleanableCount(snap.branches);
  if (el.pruneCount) el.pruneCount.textContent = String(cleanable);

  if (el.queueTotalCount) {
    const pubN = publishCandidatesCount(snap);
    const prN = queueBatchSummary(snap).total;
    const total = pubN + prN;
    el.queueTotalCount.hidden = total === 0;
    el.queueTotalCount.textContent = String(total);
  }
  if (el.btnQueue) {
    const running = snap.repo?.queueRun?.status === 'running';
    el.btnQueue.className = running ? 'btn warn' : 'btn ghost';
  }

  const btnRel = document.getElementById('btn-release');
  if (btnRel) {
    const rel = snap.repo?.latestRelease;
    if (rel && rel.ciState === 'FAILURE') {
      btnRel.className = 'btn danger';
      btnRel.title = `Release ${rel.tag} (${rel.state || 'Tag'}): ${rel.workflow || 'CI'} başarısız/iptal — tıklayıp yeniden çalıştırın`;
    } else if (rel && (rel.ciState === 'RUNNING' || rel.state === 'DRAFT')) {
      btnRel.className = 'btn warn';
      btnRel.title = `Release ${rel.tag}: ${rel.ciState === 'RUNNING' ? 'paket iş akışları koşuyor' : 'Taslak (Draft) durumunda'}`;
    } else {
      btnRel.className = 'btn ghost';
      btnRel.title = 'Release Stüdyosu: SemVer tag, Release PR veya .gitarc.json özel release scripti';
    }
  }

  const btnPrune = document.getElementById('btn-prune-gone');
  if (btnPrune) {
    const locked = (snap.branches || []).filter((b) => !b.prunable && !b.longLived && b.worktreePath && (b.state === 'merged' || b.state === 'gone' || b.originGone || (b.pr && b.pr.reviewState === 'MERGED'))).length;
    btnPrune.disabled = cleanable === 0 && locked === 0 && snap.repo.mode !== 'live';
    btnPrune.className = cleanable > 0 ? 'btn warn' : 'btn ghost';
    btnPrune.title = locked > 0
      ? `Uzakta silinmiş veya birleşmiş dalları incele ve temizle (${locked} dal başka klasörde açık olduğu için kilitli)`
      : 'Uzakta silinmiş veya birleşmiş dalları incele ve temizle';
  }

  const mainCI = mainCIView(snap.repo);
  if (el.btnMainCI) {
    el.btnMainCI.hidden = !mainCI;
    if (mainCI) {
      el.btnMainCI.textContent = mainCI.text;
      el.btnMainCI.className = `btn ${mainCI.btnClass}`;
      el.btnMainCI.title = mainCI.title;
      el.btnMainCI.dataset.url = mainCI.url;
    }
  }

  const prot = protectionView(snap.repo);
  if (el.btnProtectBranch) {
    el.btnProtectBranch.textContent = prot.button;
    el.btnProtectBranch.className = `btn ${prot.btnClass}`;
    el.btnProtectBranch.title = snap.repo.protectionSummary || 'GitHub main dal koruma ve güvenlik durumu';
  }

  const ver = versionView(snap.repo);
  if (el.btnUpdateCheck) {
    el.btnUpdateCheck.textContent = ver.text;
    el.btnUpdateCheck.className = ver.className;
  }

  renderSyncBadge(snap);
}
