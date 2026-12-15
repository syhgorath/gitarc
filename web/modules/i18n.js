// web/modules/i18n.js - Zero-dependency EN / TR interface language switcher.
// Preference is stored in localStorage ('gitarc_lang') and <html lang="en|tr"> (default: 'en').
// Static DOM elements (data-i18n / data-i18n-placeholder / data-i18n-title) update immediately;
// dynamic components read translated strings via t(key).

export const LANG_STORAGE_KEY = 'gitarc_lang';
export const SUPPORTED_LANGS = ['en', 'tr'];

const DICT = {
  en: {
    'topbar.addProject': '➕ Project',
    'topbar.merged': 'Merged',
    'topbar.protection': '🛡️ Protection',
    'topbar.publish': '🚀 Publish',
    'topbar.queue': '🚦 Queue',
    'topbar.prune': '🧹 Prune',
    'topbar.newBranch': '+ New Branch',
    'topbar.mcp': '🔌 MCP',
    'topbar.langTitle': 'Switch interface language (English / Türkçe)',
    'kpi.all': 'All',
    'kpi.mine': '👤 My Branches (@me)',
    'kpi.lower': 'Local',
    'kpi.dirty': 'Dirty',
    'kpi.issues': 'Conflicts / Cross-PR',
    'kpi.ciFail': 'CI Failed',
    'kpi.gone': 'Merged / Gone',
    'kpi.upper': 'Remote (PR)',
    'kpi.lensPlaceholder': '📂 Folder/file lens (e.g. internal/mcp)',
    'canvas.upperRay': '☁ Remote (PR)',
    'canvas.lowerRay': '▫ Local',
    'canvas.history': '🗂 History',
    'canvas.longLived': '⏳ Long-Lived',
    'canvas.pendingProposal': '🤖 Pending Proposal',
    'dock.radar': '🚨 Error Radar',
    'dock.logs': '📜 System Logs',
    'dock.actions': '⚡ Recent Actions',
    'dock.branchCol': '🎯 Branch & CI/CD',
    'dock.radarCol': '🚨 Radar & Logs',
    'dock.diffCol': '📄 Diff',
    'dock.liveTerminal': 'Live Terminal',
    'dock.expandDiff': '↗ Expand',
    'dock.noSelection': 'No Selection',
    'dock.pickPlaceholder': 'Select a branch or commit from the canvas',
    'dock.emptyLogs': 'No system or Git logs yet.',
    'dock.emptyActions': 'No completed actions yet. Successful actions (merge, update, queue run…) appear here; errors appear in Error Radar and System Logs.',
    'dock.radarClean': 'Radar is clean — no conflicts, Cross-PR collisions, CI failures, or action errors.',
    'dock.noErrors': 'No errors',
    'radar.warn': '⚠️ WARNING',
    'radar.critical': '🚨 CRITICAL',
    'radar.info': 'ℹ️ INFO',
    'radar.kind.ci_failure': 'CI Test Failure',
    'radar.kind.conflict': 'Merge Conflict',
    'radar.kind.cross_pr': 'Cross-PR Collision',
    'radar.kind.prune_candidate': 'Merged / Remnant Branch',
    'radar.kind.main_ci_failure': 'Main Branch CI Failing',
    'radar.kind.stale_branch': 'Stale Branch',
    'radar.kind.stash': 'Stash',
    'radar.act.inspect': '🎯 Focus & Inspect',
    'radar.act.studio': '⚡ Conflict Studio',
    'radar.act.ci': '🔍 View CI Failure',
    'radar.act.branch': '🎯 Inspect Branch',
    'radar.act.prune': '🧹 Prune Branch',
    'radar.act.openRun': '🔗 Open Run',
    'radar.act.copyAiPrompt': '🤖 Copy AI Prompt',
    'radar.act.stashDiff': '🔍 View Diff',
    'radar.act.stashDrop': '🗑️ Drop',
    'radar.toast.aiPromptCopied': '🤖 AI CI fix prompt copied to clipboard',
    'radar.toast.stashDropped': '🗑️ Stash entry dropped',
    'radar.confirm.stashDrop': 'Drop this stash entry permanently? This cannot be undone.',
    'radar.stashNote': 'GitArc never auto-applies or drops stashes. Inspect the diff first before dropping.',
    'radar.affectedFiles': 'Affected Files:',
    'radar.general': 'General',
    'radar.actionError': 'Action Error',
    'radar.openQueue': '🚦 Open Queue Modal',
    'studio.branchCommit': '🚀 Branch & Commit',
    'studio.diff': '🔍 Changes',
    'studio.remotePr': '☁️ Remote · PR',
    'studio.localWip': '✏️ Local · Working Tree',
    'studio.local': '💻 Local',
    'studio.filesWord': 'files',
    'head.uncommitted': 'uncommitted',
    'prot.protected': 'Protected',
    'prot.activeBadge': '🛡️ Active Protection',
    'prot.unknownBtn': '❔ Protection ?',
    'prot.unknownBadge': '❔ Unknown',
    'prot.noneBtn': '🔓 Unprotected',
    'status.liveConnected': '● Live Repo Connected',
    'status.noProject': '● No Project',
    'status.simReady': '● Simulation Ready',
    'mode.live': 'Live Git · Active',
    'mode.sim': 'Simulation · Interactive',
    'mode.offline': 'Offline Simulation',
    'mode.none': 'No project',
    'common.cancel': 'Cancel',
    'common.close': 'Close',
    'modal.newBranch.title': 'Create Parabolic Branch (from main)',
    'modal.newBranch.name': 'Branch Name',
    'modal.newBranch.namePh': 'e.g. feat/zero-copy',
    'modal.newBranch.mode': 'Start Mode (Which Rail?)',
    'modal.newBranch.localTitle': 'Local Only',
    'modal.newBranch.localDesc': 'Starts as a dashed purple half-parabola locally',
    'modal.newBranch.remoteTitle': 'Push & Open PR',
    'modal.newBranch.remoteDesc': 'Opens remotely with GitHub PR & CI active',
    'modal.newBranch.base': 'Source main Commit Node',
    'modal.newBranch.submit': 'Create Branch & Draw Arc',
    'modal.queue.title': '🚦 Merge Queue',
    'modal.queue.badge': 'read-only plan',
    'modal.queue.desc': 'Simulates merging the selected PRs onto main in order in memory (each PR is tested on top of earlier ones). The plan never merges, updates, or pushes anything. Steps only apply after your explicit confirmation.',
    'modal.queue.empty': 'No open PRs available for the queue.',
    'modal.queue.calculating': '⏳ Calculating plan...',
    'modal.queue.runBtn': '▶ Run queue (stops on first issue)',
    'modal.queue.stepBtn': '▶ Plan next step',
    'modal.publish.title': '🚀 Bulk Publish',
    'modal.publish.desc': 'Publishes local branches with unpushed commits in one confirmation: pushes each branch, opens a PR if missing, and optionally starts the merge queue. Never force-pushes; stops on the first issue.',
    'modal.publish.empty': 'No publishable local branches found (no open branches with unpushed commits).',
    'modal.publish.calculating': 'Calculating plan…',
    'modal.publish.queueOpt': ' Also start merge queue after PRs open (waits for CI, merges in order, stops on first issue)',
    'modal.publish.go': '🚀 Publish',
    'modal.publish.running': 'Publishing…',
    'modal.sec.title': '🛡️ Branch Protection & Version',
    'modal.sec.heading': 'Default branch protection (GitHub)',
    'modal.sec.intro': 'Protection prevents unreviewed pushes to the default branch. GitArc only strengthens rules and never relaxes existing ones. Preview the plan first, then confirm.',
    'modal.sec.step1': '1 · Current',
    'modal.sec.step2': '2 · Choose target profile',
    'modal.sec.step3': '3 · Planned changes',
    'modal.sec.verHeading': 'Version & update',
    'modal.sec.checkBtn': '🔄 Check for updates',
    'modal.sec.copyCmd': '📋 Copy update command',
    'modal.mcp.title': '🔌 MCP & AI Connection',
    'modal.mcp.intro': 'MCP lets your AI tool (Claude Code, Cursor, Windsurf…) inspect GitArc and build plans directly. Hard-to-reverse remote writes are disabled by default.',
    'modal.mcp.step1': '1 · Add this config to your AI tool (updates automatically as you toggle tools below)',
    'modal.mcp.step2': '2 · Tools (22)',
    'modal.mcp.step3': '3 · Skills (Claude Code)',
    'modal.mcp.copyBtn': '📋 Copy configuration',
    'modal.addProj.title': '➕ Add Local Git Repository',
    'modal.addProj.pathLabel': 'Local Repository Path (folder containing .git)',
    'modal.addProj.browse': '📂 Browse...',
    'modal.addProj.nameLabel': 'Display Name (Optional)',
    'modal.addProj.namePh': 'e.g. Customer Portal (default: folder name)',
    'modal.addProj.submit': '💾 Add & Open Repository',
    'modal.logs.title': '📜 System & Error Logs',
    'modal.logs.copyAll': '📋 Copy All Logs',
    'modal.logs.clear': '🧹 Clear Logs',
    'modal.diff.title': '🔍 Code Changes (Diff)',
    'modal.diff.copy': '📋 Copy Diff',
    'modal.studio.title': '⚡ Conflict Resolution Studio',
    'modal.studio.apply': '✅ Apply Resolution & Push',
    'queue.summaryEmpty': 'No open PRs/branches to queue.',
    'queue.clean': '✓ Clean',
    'queue.conflict': '⚠ Conflicts',
    'queue.unknown': '? Unknown',
    'prot.profile.temel.title': 'Basic',
    'prot.profile.temel.desc': 'No direct pushes, PR required; force-push and branch deletion blocked.',
    'prot.profile.ci.title': 'CI Required (recommended)',
    'prot.profile.ci.desc': 'Basic + require green CI checks and branch up to date with main. Ideal for AI/team PR queues.',
    'prot.profile.siki.title': 'Strict',
    'prot.profile.siki.desc': 'CI Required + 1 approval + enforce for admins. Prevents merging your own PR in solo repos.',
    'prot.row.requirePR': 'No push without PR',
    'prot.row.checks': 'Require passing CI checks',
    'prot.row.strict': 'Branch must be up to date with main',
    'prot.row.approvals': 'Required approvals',
    'prot.row.forcePush': 'Block force-push',
    'prot.row.deletion': 'Block branch deletion',
    'prot.row.admins': 'Enforce for admins',
    'prot.val.on': 'on',
    'prot.val.off': 'off',
    'prot.val.noChecks': 'no required checks',
    'prot.apply.default': '🛡️ Apply Plan',
    'prot.apply.none': '🛡️ Nothing to Change',
    'cap.workingTree': '✏️ Working Tree',
    'cap.noRemote': '☁ No remote',
    'cap.filesWord': 'files',
    'cap.badge.wip': '📍 on main · Uncommitted',
    'cap.badge.local': 'Committed · No PR',
    'cap.badge.synced': '✓ Synced with main',
    'cap.badge.fresh': '🌱 Fresh Local Branch',
    'cap.btn.merge': '⚡ Merge',
    'cap.btn.updateMerge': '↻ Update & Merge',
    'cap.btn.waitCI': '⏳ Merge when CI passes',
    'cap.btn.cancelCI': '⏳ Waiting CI (Cancel)',
    'upd.notChecked': 'Not checked yet — click "Check for updates"',
    'upd.upToDate': '✓ Up to date',
  },
  tr: {
    'topbar.addProject': '➕ Proje',
    'topbar.merged': 'Birleşmiş',
    'topbar.protection': '🛡️ Koruma',
    'topbar.publish': '🚀 Yayınla',
    'topbar.queue': '🚦 Kuyruk',
    'topbar.prune': '🧹 Temizle',
    'topbar.newBranch': '+ Yeni Dal',
    'topbar.mcp': '🔌 MCP',
    'topbar.langTitle': 'Arayüz dilini değiştir (English / Türkçe)',
    'kpi.all': 'Tümü',
    'kpi.mine': '👤 Benim Dallarım (@me)',
    'kpi.lower': 'Yerel (Local)',
    'kpi.dirty': 'Değişiklik (Dirty)',
    'kpi.issues': 'Çakışma / Cross-PR',
    'kpi.ciFail': 'CI Hatası',
    'kpi.gone': 'Birleşmiş / Gone',
    'kpi.upper': 'Uzak (PR)',
    'kpi.lensPlaceholder': '📂 Klasör/dosya merceği (örn: internal/mcp)',
    'canvas.upperRay': '☁ Uzak (PR)',
    'canvas.lowerRay': '▫ Yerel (Local)',
    'canvas.history': '🗂 Geçmiş',
    'canvas.longLived': '⏳ Uzun Ömürlü',
    'canvas.pendingProposal': '🤖 Bekleyen Öneri',
    'dock.radar': '🚨 Hata Radarı',
    'dock.logs': '📜 Sistem Logları',
    'dock.actions': '⚡ Son İşlemler',
    'dock.branchCol': '🎯 Dal & CI/CD',
    'dock.radarCol': '🚨 Radar & Log',
    'dock.diffCol': '📄 Diff',
    'dock.liveTerminal': 'Canlı Terminal',
    'dock.expandDiff': '↗ Büyüt',
    'dock.noSelection': 'Seçim Yok',
    'dock.pickPlaceholder': 'Tuvalden bir dal veya commit seçin',
    'dock.emptyLogs': 'Henüz sistem veya Git logu yok.',
    'dock.emptyActions': 'Henüz tamamlanmış bir işlem yok. Başarılı işlemler (birleştirme, dal güncelleme, kuyruk koşusu…) burada görünür; hatalar Hata Radarı ve Sistem Loglarındadır.',
    'dock.radarClean': 'Radar temiz — çakışma, Cross-PR, CI veya işlem hatası yok.',
    'dock.noErrors': 'Hata yok',
    'radar.warn': '⚠️ UYARI',
    'radar.critical': '🚨 KRİTİK',
    'radar.info': 'ℹ️ BİLGİ',
    'radar.kind.ci_failure': 'CI Test Hatası',
    'radar.kind.conflict': 'Merge Çakışması',
    'radar.kind.cross_pr': 'Cross-PR Çarpışması',
    'radar.kind.prune_candidate': 'Silinmiş/Kalıntı Dal',
    'radar.kind.main_ci_failure': 'Omurga Testleri Kırık',
    'radar.kind.stale_branch': 'Eskimiş Dal',
    'radar.kind.stash': 'Stash',
    'radar.act.inspect': '🎯 Odaklan & İncele',
    'radar.act.studio': '⚡ Çakışma Stüdyosu',
    'radar.act.ci': '🔍 CI Hatasını Gör',
    'radar.act.branch': '🎯 Dalı İncele',
    'radar.act.prune': '🧹 Dalı Temizle',
    'radar.act.openRun': '🔗 Çalıştırmayı Aç',
    'radar.act.copyAiPrompt': '🤖 AI İstemi Kopyala',
    'radar.act.stashDiff': '🔍 İçeriği Gör',
    'radar.act.stashDrop': '🗑️ Sil',
    'radar.toast.aiPromptCopied': '🤖 AI CI çözüm istemi panoya kopyalandı',
    'radar.toast.stashDropped': '🗑️ Stash kaydı silindi',
    'radar.confirm.stashDrop': 'Bu stash kaydı kalıcı olarak silinsin mi? Bu işlem geri alınamaz.',
    'radar.stashNote': 'GitArc stash kayıtlarını kendiliğinden uygulamaz veya silmez. Silmeden önce içeriği inceleyebilirsiniz.',
    'radar.affectedFiles': 'Etkilenen Dosyalar:',
    'radar.general': 'Genel',
    'radar.actionError': 'İşlem Hatası',
    'radar.openQueue': '🚦 Kuyruk Penceresini Aç',
    'studio.branchCommit': '🚀 Dala Aktar / Commit',
    'studio.diff': '🔍 Değişiklikler',
    'studio.remotePr': '☁️ Uzak · PR',
    'studio.localWip': '✏️ Yerel · Çalışma',
    'studio.local': '💻 Yerel',
    'studio.filesWord': 'dosya',
    'head.uncommitted': 'kaydedilmemiş',
    'prot.protected': 'Korumalı',
    'prot.activeBadge': '🛡️ Aktif Korumalı',
    'prot.unknownBtn': '❔ Koruma ?',
    'prot.unknownBadge': '❔ Bilinmiyor',
    'prot.noneBtn': '🔓 Korumasız',
    'status.liveConnected': '● Canlı Repo Bağlı',
    'status.noProject': '● Proje yok',
    'status.simReady': '● Simülasyon Hazır',
    'mode.live': 'Canlı Git · Aktif',
    'mode.sim': 'Simülasyon · Etkileşimli',
    'mode.offline': 'Offline Simülasyon',
    'mode.none': 'Proje yok',
    'common.cancel': 'İptal',
    'common.close': 'Kapat',
    'modal.newBranch.title': 'Yeni Parabolik Dal Aç (Branch from main)',
    'modal.newBranch.name': 'Dal Adı (Branch Name)',
    'modal.newBranch.namePh': 'örn: feat/zero-copy',
    'modal.newBranch.mode': 'Başlangıç Modu (Hangi Rayda Açılsın?)',
    'modal.newBranch.localTitle': 'Sadece Yerel (Local)',
    'modal.newBranch.localDesc': 'Yerelde kesikli mor yarım parabol olarak başlar',
    'modal.newBranch.remoteTitle': 'Push & PR Aç',
    'modal.newBranch.remoteDesc': 'Uzakta GitHub PR & CI aktif açılır',
    'modal.newBranch.base': 'Kaynak main Commit Düğümü',
    'modal.newBranch.submit': 'Dal Aç & Eğriyi Çiz',
    'modal.queue.title': '🚦 Merge Kuyruğu',
    'modal.queue.badge': 'plan salt okunur',
    'modal.queue.desc': 'PR\'ları aşağıdaki sırayla main\'e sırayla birleştirmiş gibi bellekte denenir: her PR, kuyruktaki öncekiler birleşmiş olarak test edilir. Plan hiçbir şey birleştirmez, güncellemez ya da push etmez; adımlar yalnızca senin onayınla uygulanır.',
    'modal.queue.empty': 'Kuyruğa girecek açık PR yok.',
    'modal.queue.calculating': '⏳ Plan hesaplanıyor...',
    'modal.queue.runBtn': '▶ Kuyruğu çalıştır (ilk sorunda durur)',
    'modal.queue.stepBtn': '▶ Sıradaki adımı planla',
    'modal.publish.title': '🚀 Toplu Yayınla',
    'modal.publish.desc': 'Pushlanmamış commit\'i olan yerel dalları tek onayla yayınlar: her dalı pushlar, PR yoksa açar, istersen kuyruk koşusunu başlatır. Hiçbir adımda zorla push (--force) yoktur; ilk sorunda durur.',
    'modal.publish.empty': 'Yayınlanacak yerel dal yok (pushlanmamış commit\'i olan açık dal bulunamadı).',
    'modal.publish.calculating': 'Plan hesaplanıyor…',
    'modal.publish.queueOpt': ' PR\'lar açılınca kuyruk koşusunu da başlat (CI bekler, sırayla birleştirir, ilk sorunda durur)',
    'modal.publish.go': '🚀 Yayınla',
    'modal.publish.running': 'Yayınlanıyor…',
    'modal.sec.title': '🛡️ Dal Koruması & Sürüm',
    'modal.sec.heading': 'Ana dal koruması (GitHub)',
    'modal.sec.intro': 'Koruma, ana dala kontrolsüz değişiklik girmesini engeller. GitArc yalnızca güçlendirir: mevcut hiçbir kuralı gevşetmez. Önce planı görürsünüz, onaylayınca uygulanır.',
    'modal.sec.step1': '1 · Şu an',
    'modal.sec.step2': '2 · Hedef profili seçin',
    'modal.sec.step3': '3 · Değişecekler',
    'modal.sec.verHeading': 'Sürüm & güncelleme',
    'modal.sec.checkBtn': '🔄 Yeni sürüm var mı?',
    'modal.sec.copyCmd': '📋 Güncelleme komutunu kopyala',
    'modal.mcp.title': '🔌 MCP & AI Bağlantısı',
    'modal.mcp.intro': 'MCP, AI aracınızın (Claude Code, Cursor, Windsurf…) GitArc\'ı doğrudan kullanmasını sağlar: durumu okur, planı çıkarır, size gösterir. Geri alınması zor işlemler varsayılan olarak kapalıdır.',
    'modal.mcp.step1': '1 · Yapılandırmayı AI aracınıza ekleyin (aşağıdan açılacak araçları seçince burası güncellenir)',
    'modal.mcp.step2': '2 · Araçlar (22)',
    'modal.mcp.step3': '3 · Skill\'ler (Claude Code)',
    'modal.mcp.copyBtn': '📋 Yapılandırmayı kopyala',
    'modal.addProj.title': '➕ Yerel Git Deposu Ekle',
    'modal.addProj.pathLabel': 'Yerel Depo Dizin Yolu (.git içeren klasör)',
    'modal.addProj.browse': '📂 Gözat / Seç...',
    'modal.addProj.nameLabel': 'Görünen Proje Adı (İsteğe bağlı)',
    'modal.addProj.namePh': 'Örn: Müşteri Portalı (varsayılan: klasör adı)',
    'modal.addProj.submit': '💾 Depoyu Ekle & Aç',
    'modal.logs.title': '📜 Sistem & Hata Günlüğü',
    'modal.logs.copyAll': '📋 Tüm Logları Kopyala',
    'modal.logs.clear': '🧹 Logları Temizle',
    'modal.diff.title': '🔍 Kod Değişiklikleri (Diff)',
    'modal.diff.copy': '📋 Diff\'i Kopyala',
    'modal.studio.title': '⚡ Çakışma Çözüm Stüdyosu',
    'modal.studio.apply': '✅ Çözümü Uygula & Pushla',
    'queue.summaryEmpty': 'Kuyruğa girecek açık PR/dal yok.',
    'queue.clean': '✓ Temiz',
    'queue.conflict': '⚠ Çakışır',
    'queue.unknown': '? Bilinmiyor',
    'prot.profile.temel.title': 'Temel',
    'prot.profile.temel.desc': 'Doğrudan push yok, PR zorunlu; force-push ve dal silme kapalı.',
    'prot.profile.ci.title': 'CI zorunlu (önerilen)',
    'prot.profile.ci.desc': 'Temel + CI kontrolleri yeşil olmadan ve dal main\'e göre güncel değilken birleştirme yok. AI/ekip PR kuyruğu için uygun.',
    'prot.profile.siki.title': 'Sıkı',
    'prot.profile.siki.desc': 'CI zorunlu + 1 onay + kurallar yöneticiler için de geçerli. Tek geliştiricide kendi PR\'ınızı birleştirmenizi engeller.',
    'prot.row.requirePR': 'PR olmadan push yok',
    'prot.row.checks': 'CI kontrolleri geçmeden merge yok',
    'prot.row.strict': 'Dal main\'e göre güncel olmalı',
    'prot.row.approvals': 'Gereken onay sayısı',
    'prot.row.forcePush': 'Force-push engelli',
    'prot.row.deletion': 'Dal silme engelli',
    'prot.row.admins': 'Yöneticiler de kurala uyar',
    'prot.val.on': 'açık',
    'prot.val.off': 'kapalı',
    'prot.val.noChecks': 'zorunlu kontrol yok',
    'prot.apply.default': '🛡️ Planı Uygula',
    'prot.apply.none': '🛡️ Değişecek Bir Şey Yok',
    'cap.workingTree': '✏️ Çalışma Alanı',
    'cap.noRemote': '☁ Uzakta yok',
    'cap.filesWord': 'dosya',
    'cap.badge.wip': '📍 main üzerinde · Uncommitted',
    'cap.badge.local': 'Yarım Parabol · Local',
    'cap.badge.synced': '✓ main ile Senkronize',
    'cap.badge.fresh': '🌱 Yeni Yerel Dal',
    'cap.btn.merge': '⚡ Merge (Parabolü Kapat)',
    'cap.btn.updateMerge': '↻ Güncelle & Birleştir',
    'cap.btn.waitCI': '⏳ CI Bitince Merge Et',
    'cap.btn.cancelCI': '⏳ CI Bekleniyor (İptal)',
    'upd.notChecked': 'Henüz denetlenmedi: "Yeni sürüm var mı?" ile denetleyin',
    'upd.upToDate': '✓ Güncel',
  },
};

let currentLang = 'en';

export function normalizeLang(val) {
  const s = String(val || '').trim().toLowerCase().slice(0, 2);
  return SUPPORTED_LANGS.includes(s) ? s : 'en';
}

export function getLang() {
  return currentLang;
}

export function t(key, lang = currentLang) {
  const l = normalizeLang(lang);
  return DICT[l]?.[key] ?? DICT.en[key] ?? key;
}

// Sunucunun ürettiği sık kullanılan Türkçe Radar / Log metinlerini EN kipinde okunur İngilizceye çevirir (TR kipinde dokunmaz).
const SERVER_EN_PATTERNS = [
  [/^Unutulmuş olabilecek (\d+) stash kaydı$/i, 'Potentially forgotten stash ($1 entry/entries)'],
  [/GitArc stash'i silmez ya da uygulamaz; içeriğe bakmak için:/gi, 'GitArc never drops or applies stashes; to inspect run:'],
  [/^(.+?) başarısız$/i, '$1 failed'],
  [/dal adı geçersiz karakter içeriyor:/gi, 'branch name contains invalid characters:'],
  [/^Push & PR Aç$/i, 'Push & Open PR'],
  [/^Dal Birleştirme$/i, 'Merge Branch'],
  [/^Kuyruk Koşusu$/i, 'Queue Run'],
  [/^Omurga Senkronu$/i, 'Sync Spine'],
  [/^Dal Silme$/i, 'Delete Branch'],
  [/^Kalıntı Temizliği$/i, 'Prune Remnants'],
  [/^Sürüm Kontrolü$/i, 'Update Check'],
  [/^Dal Koruması$/i, 'Branch Protection'],
  [/^Uzakta Silinmiş Dal \(origin: gone\)$/i, 'Deleted Remote Branch (origin: gone)'],
  [/^Merge Çakışması$/i, 'Merge Conflict'],
  [/^CI Test Hatası$/i, 'CI Test Failure'],
];

export function localizeServerText(str, lang = currentLang) {
  const s = String(str ?? '');
  if (!s || normalizeLang(lang) !== 'en') return s;
  let out = s;
  for (const [re, rep] of SERVER_EN_PATTERNS) {
    out = out.replace(re, rep);
  }
  return out;
}

export function applyLangToDOM(doc = globalThis.document, lang = currentLang) {
  if (!doc) return;
  const l = normalizeLang(lang);
  if (doc.documentElement) doc.documentElement.lang = l;
  doc.querySelectorAll?.('[data-i18n]').forEach((node) => {
    const key = node.getAttribute('data-i18n');
    if (key) node.textContent = t(key, l);
  });
  doc.querySelectorAll?.('[data-i18n-placeholder]').forEach((node) => {
    const key = node.getAttribute('data-i18n-placeholder');
    if (key) node.setAttribute('placeholder', t(key, l));
  });
  doc.querySelectorAll?.('[data-i18n-title]').forEach((node) => {
    const key = node.getAttribute('data-i18n-title');
    if (key) node.setAttribute('title', t(key, l));
  });
  const btn = doc.getElementById?.('btn-lang');
  if (btn) {
    btn.textContent = l.toUpperCase();
    btn.title = t('topbar.langTitle', l);
  }
}

export function setLang(lang, { persist = true, doc = globalThis.document, storage = globalThis.localStorage } = {}) {
  currentLang = normalizeLang(lang);
  if (persist) {
    try { storage?.setItem(LANG_STORAGE_KEY, currentLang); } catch {}
  }
  applyLangToDOM(doc, currentLang);
  return currentLang;
}

export function toggleLang(opts = {}) {
  return setLang(currentLang === 'en' ? 'tr' : 'en', opts);
}

export function initLang(btnEl, onChange = null, { doc = globalThis.document, storage = globalThis.localStorage } = {}) {
  let saved = 'en';
  try {
    const raw = storage?.getItem(LANG_STORAGE_KEY);
    if (raw) saved = normalizeLang(raw);
  } catch {}
  setLang(saved, { persist: false, doc, storage });
  btnEl?.addEventListener('click', () => {
    toggleLang({ persist: true, doc, storage });
    if (typeof onChange === 'function') onChange(currentLang);
  });
  return currentLang;
}
