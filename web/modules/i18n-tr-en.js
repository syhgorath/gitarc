// web/modules/i18n-tr-en.js - EN kipi için Türkçe → İngilizce DOM çeviri katmanı (sıfır bağımlılık).
//
// Neden var: arayüz metinlerinin büyük kısmı (modül şablonları, sunucudan gelen Radar/Log metinleri, index.html ipuçları) doğrudan
// Türkçe yazılmış ve `t(anahtar)` sözlüğünden geçmiyor. EN kipinde bunlar karışık dil olarak görünüyordu. Bu dosya, ekrana basılan
// metni (metin düğümleri + title / aria-label / placeholder) EN kipinde çevirir; TR kipinde hiçbir şeye dokunmaz ve TR'ye dönünce
// özgün metni geri yükler. Yeni metin eklerken tercih edilen yol hâlâ `i18n.js` sözlüğüdür (t()); bu katman güvenlik ağıdır.
// Eşleşmeyen metin olduğu gibi kalır (yanlış çeviri yerine Türkçe kalmasını yeğleriz).

// Tam metin eşleşmeleri (baştaki emoji/numara/simge öneki ayrıca ayıklanır; anahtarlar öneksiz yazılır).
const EXACT = new Map(Object.entries({
  // --- Üst çubuk / depo seçici ---
  'Depo Seç': 'Select repository',
  'Depo seçici': 'Repository selector',
  'Yeni yerel Git deposu ekle': 'Add a new local Git repository',
  'Seçili projeyi GitArc listesinden kaldır (yerel dosyalarınız silinmez)': 'Remove the selected project from the GitArc list (your local files are not deleted)',
  'Sürüm, güncelleme ve Team modu': 'Version, updates and Team mode',
  'Birleşmiş Paraboller: birleşmiş tam parabol kemerlerini göster veya gizle': 'Merged arcs: show or hide the fully merged parabolic arcs',
  'Korumasız (Doğrudan push/force-push açık)': 'Unprotected (direct push / force-push allowed)',
  "Yayınla & Merge Kuyruğu: yerel dalları pushlayıp PR açın, açık PR'ları sırayla main'e birleştirin": 'Publish & Merge Queue: push local branches and open PRs, then merge open PRs into main in order',
  'Release Stüdyosu: SemVer tag, Release PR veya .gitarc.json özel release scripti': 'Release Studio: SemVer tag, Release PR or a custom .gitarc.json release script',
  'Uzakta silinmiş veya birleşmiş dalları temizle': 'Clean up branches that were deleted on the remote or already merged',
  'main omurgasından yeni parabolik dal aç': 'Open a new parabolic branch from the main spine',
  'AI & MCP bağlantısını yapılandır': 'Configure the AI & MCP connection',
  'Açık temaya geç': 'Switch to light theme',
  'Tema değiştir': 'Toggle theme',
  // --- Süzgeçler / kapsüller ---
  'Giriş yapan kullanıcıya ait açık dallar': 'Open branches that belong to the signed-in user',
  'PR açılmamış açık yerel dallar': 'Open local branches without a PR',
  'Çakışan veya aynı dosyaları değiştiren açık dallar': 'Open branches that conflict or touch the same files',
  'CI testleri başarısız olan dallar': 'Branches whose CI tests failed',
  'Main ile birleşmiş veya uzaktaki dalı silinmiş temizleme adayları': 'Cleanup candidates: merged into main or deleted on the remote',
  "GitHub üzerinde açık olan Pull Request'ler": 'Pull Requests that are open on GitHub',
  'Klasör veya dosya merceği': 'Folder or file lens',
  'Parabolik Git Dallanma Grafiği': 'Parabolic Git branching graph',
  'Parabolik Git SVG Tuvali': 'Parabolic Git SVG canvas',
  'Kokpit durumu': 'Cockpit status',
  'Ben': 'Me',
  // --- Dal kartları ---
  'Çakışma Stüdyosu': 'Conflict Studio',
  'Hatayı Gör': 'View failure',
  'CI Bitince Merge Et': 'Merge when CI finishes',
  'Uzakta yok': 'Not on remote',
  'Pushla (PR güncellenir)': 'Push (updates the PR)',
  'İncele': 'Review',
  'Hatalı': 'Failed',
  'adım ayrıntısı bildirilmedi': 'no step detail reported',
  "main'e Geç": 'Switch to main',
  'Merge Et': 'Merge',
  'Diff İncele': 'Review diff',
  'Dalı Sil': 'Delete branch',
  'Dala Geç': 'Switch to branch',
  'Push & PR': 'Push & PR',
  'Commit & PR': 'Commit & PR',
  'Kalıntı yerel dalı temizle': 'Clean up the leftover local branch',
  'Yerelde dal kopyası duruyor': 'A local copy of the branch is still there',
  'Birleşen Kod Değişikliklerini Gör (Diff)': 'View the merged code changes (Diff)',
  'Kod Değişikliklerini Gör (Diff)': 'View the code changes (Diff)',
  'Bu dal sizin tarafınızdan açıldı (@me)': 'This branch was opened by you (@me)',
  'Bu dala geç (git switch)': 'Switch to this branch (git switch)',
  "Bu dal henüz GitHub'a pushlanmamış": 'This branch has not been pushed to GitHub yet',
  "Pushlanmamış commit'leri origin'e gönder; mevcut PR güncellenir": 'Send the unpushed commits to origin; the existing PR is updated',
  "Bu commit'ler henüz uzak omurgaya pushlanmadı": 'These commits have not been pushed to the remote spine yet',
  'Ayrıntıları incele': 'Inspect the details',
  'Çalışma Alanı': 'Working tree',
  'Çalışma ağacı': 'Working tree',
  // --- Köşe çipleri ---
  'Omurga dalı': 'Spine branch',
  "GitArc'ın \"ana hat\" saydığı dal. Yanlış tespit edildiyse buradan seçin; seçim bu proje için saklanır.": 'The branch GitArc treats as the "main line". If it was detected wrongly, pick the right one here; the choice is saved for this project.',
  'Omurga dalı seç': 'Choose spine branch',
  'Geçmiş birleşmiş dallar': 'Merged branch history',
  "Merge noktaları omurga penceresinde (son commit'ler) bulunamadığı için parabol olarak çizilmez.": 'Their merge points are outside the spine window (recent commits), so they are not drawn as arcs.',
  'Merge noktası omurga penceresinde bulunamayan birleşmiş dallar': 'Merged branches whose merge point is outside the spine window',
  'Uzun ömürlü dallar': 'Long-lived branches',
  'Bu dallar özellik dalı gibi birleşince silinmez; kalıntı temizliği ve silme onları atlar.': 'These branches are not deleted when merged like feature branches; cleanup and delete skip them.',
  'develop, release/* gibi uzun ömürlü dallar': 'Long-lived branches such as develop, release/*',
  'Uzak: GitHub Remote & PR hatlarını odakla / filtrele': 'Remote: focus / filter the GitHub Remote & PR lanes',
  'Yerel: yerel çalışma & taslak hatlarını odakla / filtrele': 'Local: focus / filter the local work & draft lanes',
  'GitHub verisi yükleniyor…': 'Loading GitHub data…',
  'Uzak main ileride (↓1); önce sağdaki sync rozetiyle eşitleyin.': 'Remote main is ahead (↓1); sync first with the sync badge on the right.',
  // --- Boş durum ---
  'Henüz proje yok': 'No project yet',
  'İpucu:': 'Tip:',
  'olsa bile kökü kendisi bulur.': 'it finds the root by itself.',
  'Dal ve Ray Detayları': 'Branch & rail details',
  // --- Alt çekmece / Radar ---
  'CI Hatası Bulundu': 'CI failure found',
  'CI Test Hatası': 'CI test failure',
  'Merge Çakışması': 'Merge conflict',
  'CHANGELOG / Lockfile Çakışması': 'CHANGELOG / lockfile conflict',
  'Ne Yapmalıyım? (Akıllı Rehber)': 'What should I do? (Smart guide)',
  'İkisini Alt Alta Koru': 'Keep both, one after the other',
  "Main'deki Güncel Kodu Kullan": 'Use the current code from main',
  'Sadece Bu Dalın Kodunu Kullan': "Use only this branch's code",
  'AI / Elle Düzenle': 'AI / edit by hand',
  'Özel Editör': 'Custom editor',
  'Seçim': 'Selection',
  'yalnızca açık dosya': 'the open file only',
  'içindir; her dosyaya ayrı strateji verebilirsiniz (sekmelerde görünür).': 'applies to; you can give each file its own strategy (shown in the tabs).',
  'Tüm dosyalara uygula': 'Apply to all files',
  'ŞU AN OLAN — Çakışan Bloklar': 'CURRENT — Conflicting blocks',
  'OLACAK OLAN — Çözüm Önizleme & Editör': 'RESULT — Resolution preview & editor',
  'Çözüm Uygulanamadı — Tam Hata Çıktısı': 'Resolution failed — full error output',
  'Hatayı Kopyala': 'Copy error',
  'AI Çözüm İstemi Kopyala (MCP)': 'Copy AI resolution prompt (MCP)',
  'AI İstemi Kopyala': 'Copy AI prompt',
  'go vet Doğrulama Kilidi': 'go vet verification lock',
  "Commit/Push öncesi izole worktree içinde go vet ./... çalıştırır": 'Runs go vet ./... in an isolated worktree before commit/push',
  '4 adımlı çakışma çözüm yöntemleri': '4-step conflict resolution methods',
  'Seçili stratejiyi tüm çakışan dosyalara uygula': 'Apply the selected strategy to all conflicting files',
  'Olacak olan çözüm önizlemesi ve editör': 'Resulting resolution preview and editor',
  'Değişecekler': 'What will change',
  'Satır': 'Line',
  'Yükleniyor...': 'Loading...',
  'Değişiklikler yükleniyor...': 'Loading changes...',
  'İpucu: Sol listeden dosya seçerek ilgili kod bloğuna hızlıca atlayabilirsiniz.': 'Tip: pick a file from the list on the left to jump straight to its code block.',
  'GitArc Canlı Teşhis ve Kod Stüdyosu': 'GitArc Live Diagnostics & Code Studio',
  'Kopyala: görüntülenen tüm logları panoya kopyala': 'Copy: copy all displayed logs to the clipboard',
  'Temizle: logları temizle': 'Clear: clear the logs',
  'Alt stüdyoyu daralt / genişlet': 'Collapse / expand the bottom studio',
  // --- Tuval ---
  'Tuval yakınlaştırma': 'Canvas zoom',
  'Uzaklaştır': 'Zoom out',
  'Yakınlaştır': 'Zoom in',
  'Tuval ekrandan geniş: okunabilir ölçekte gösteriliyor, kaydırarak gezin. Tıklayınca en güncel bölgeye döner.': 'The canvas is wider than the screen: shown at a readable scale, drag to pan. Click to jump back to the latest region.',
  // --- Modallar / MCP / sürüm ---
  'Kapat': 'Close',
  'Kapat (ESC)': 'Close (ESC)',
  'İptal': 'Cancel',
  'Turu Kapat': 'Close tour',
  'Bireysel Masaüstü': 'Personal desktop',
  'Güncelleme Kanalı:': 'Update channel:',
  'Güncelleme kanalı': 'Update channel',
  'Yalnızca main kararlı sürümleri': 'Stable releases from main only',
  'Planı Uygula': 'Apply plan',
  'Ekledikten sonra AI aracınızı (oturumu) yeniden başlatın; MCP süreci oturum başında açılır.': 'After adding it, restart your AI tool (session); the MCP process starts with the session.',
  "altından okur; kurulum yalnızca sizin tıklamanızla yapılır, farklı bir dosyanın üzerine onaysız yazılmaz.": 'it reads them from there; installing only happens when you click, and a different existing file is never overwritten without confirmation.',
  "GitArc'ın getirdiği hazır talimatlar. Claude Code bunları": 'Ready-made instructions that ship with GitArc. Claude Code reads them from',
  'Yeni proje': 'New project',
  'GitArc açık bir Git deposu bulamadı. Başlamak için bir proje ekleyin: seçtiğiniz klasör bir deponun alt klasörü ya da': 'GitArc could not find an open Git repository. Add a project to get started: even if the folder you pick is a subfolder of a repository or',
  'komutunu bir depo klasöründe çalıştırırsanız o depo doğrudan açılır. Demo verisiyle denemek için': 'command in a repository folder, that repository opens directly. To try it with demo data run',
  // --- Senkron adımları ---
  'git fetch': 'git fetch',
  'Birleşmiş PR': 'Merged PR',
  'PR listesi': 'PR list',
  'Koruma': 'Protection',
  'az önce': 'just now',

  // --- main CI penceresi ---
  'Commit Değişikliklerini Gör (Diff)': 'View commit changes (Diff)',
  'Diff Gör': 'View diff',
  'Commit Mesajı': 'Commit message',
  'İş akışı:': 'Workflow:',
  'Başlık:': 'Title:',
  'Merge sonrası testler başarılı.': 'Post-merge tests passed.',
  'omurgasındaki commit mesajları tarihçe güvenliği için kilitlidir.': 'branch commit messages are locked for history safety.',
  // --- MCP penceresi ---
  "PR'ları sırayla günceller + birleştirir, ilk sorunda durur": 'Updates + merges PRs in order, stops at the first problem',
  'Kuyruğun tek adımı: dalı günceller ya da birleştirir': 'A single queue step: updates or merges the branch',
  'PR dalını main ile günceller (uzak dala push)': 'Updates the PR branch with main (pushes to the remote branch)',
  'Çakışmayı çözer, dalı uzağa push eder': 'Resolves the conflict and pushes the branch to the remote',
  'Dal korumasını güçlendirir (gevşetmez)': 'Strengthens branch protection (never relaxes it)',
  'kurulu değil': 'not installed',
  // --- Dal koruması / sürüm boru hattı ---
  'Hangi CI kontrolleri geçmeden birleştirilemesin? (dalın son çalışmasından listelenir)': "Which CI checks must pass before merging? (listed from the branch's latest run)",
  'hayır → evet': 'no → yes',
  'Dal güncel olmalı': 'Branch must be up to date',
  'Force-push kapalı': 'Force-push disabled',
  'Dal silme kapalı': 'Branch deletion disabled',
  'Zorunlu CI kontrolü seçilmedi: yalnızca “dal güncel olmalı” eklenir, CI geçmeden merge yine engellenmez. Aşağıdan en az bir kontrol seçin.': 'No required CI check selected: only “branch must be up to date” is added, and merging is still not blocked until CI passes. Select at least one check below.',
  'Aktif PR yok': 'No active PR',
  'Testler geçti': 'Tests passed',
  'Henüz yayın yok': 'No release yet',
  'Sürüm boru hattı': 'Release pipeline',
  'Metni panoya kopyalamak için tıklayın': 'Click to copy the text to the clipboard',
  'Yalnızca main kararlı sürümleri (latest.json)': 'Stable releases from main only (latest.json)',
  // --- Kuyruk ---
  'kuyruğa girmeden önce de main ile çakışıyor': 'already conflicts with main before entering the queue',
  'Kuyruk daha önce durduğu için bu dal engel aşılana kadar bekler.': 'The queue stopped earlier, so this branch waits until the blocker is cleared.',
  "Plan metin düzeyindeki çakışmayı gösterir; anlamsal uyumsuzluğu güncellenmiş dalın CI'ı yakalar. Plan hiçbir şey değiştirmedi.": "The plan shows text-level conflicts; the updated branch's CI catches semantic incompatibility. The plan changed nothing.",

  // --- Çakışma stüdyosu ---
  'Çakışan dosyalarda kilit dosyası (components.lock / go.sum) bulunmaktadır. Kilit dosyaları paket bağımlılıkları ve SHA256 bütünlük imzaları içerir; union (alt alta ekleme) dosya formatını ve imza doğrulamasını bozar. İnsan onayı ile paket yöneticisi çalıştırılmalı veya doğru blok seçilmelidir.': 'The conflicting files include a lockfile (components.lock / go.sum). Lockfiles hold package dependencies and SHA256 integrity signatures; a union merge (stacking both sides) breaks the file format and signature verification. Run the package manager with human approval, or pick the correct block.',
  'İmza / Format Bozulma Riski': 'Signature / format corruption risk',
  'Dal Kilidi': 'Branch lock',
  'İNSAN ONAYI GEREKLİ': 'HUMAN APPROVAL REQUIRED',
  'AI / Elle Düzenlendi': 'AI / Edited by hand',
  // --- Dal & CI/CD denetçisi ---
  'Uzak · PR': 'Remote · PR',
  'HEAD (Aktif Dal)': 'HEAD (active branch)',
  'Birleştir': 'Merge',
  'CI kontrolleri başarısız; merge kilidi aktif': 'CI checks failed; merge lock is active',
  'Sil / Temizle': 'Delete / Clean up',
  'Uzak · Remote / PR': 'Remote · Remote / PR',
  'Yerel · Local': 'Local · Local',
  'Cross-PR Dosya Çarpışması': 'Cross-PR file collision',
  'GitHub Actions CI Adımları': 'GitHub Actions CI steps',
  'Başarısız Kontrol': 'Failed check',
  'İş Akışı:': 'Workflow:',
  'Hatayı Düzelt & CI Yeniden Çalıştır': 'Fix the error & re-run CI',
  'Yerelde Testi Çalıştır': 'Run the test locally',
  'Konsolsuz Commit & PR Stüdyosu': 'Console-free Commit & PR Studio',
  "Terminal açmadan çalışma alanındaki açık dosyaları yeni bir dala aktarabilir, commit atabilir veya doğrudan origin'e pushlayıp GitHub PR açabilirsiniz.": 'Without opening a terminal you can move the open files in the working tree onto a new branch, commit them, or push straight to origin and open a GitHub PR.',
  'Hedef Dal Adı': 'Target branch name',
  'PR Başlığı (Opsiyonel)': 'PR title (optional)',
  'PR Açıklaması': 'PR description',
  'Sadece Dal Aç & Commit At': 'Only create branch & commit',
  'Değişiklikleri Geri Al (Discard)': 'Discard changes',
  'Değişen Dosyalar': 'Changed files',
  'PR Bilgisini Güncelle': 'Update PR info',
  'Son Commit Mesajını Değiştir (--amend --only)': 'Change the last commit message (--amend --only)',
  'Commit Mesajını Güncelle': 'Update commit message',
  'Tek Tıkla Terminal Komutu': 'One-click terminal command',
  'Dal/PR Sahibi': 'Branch / PR owner',
  'Kod değişikliklerini (diff) görüntüle': 'View the code changes (diff)',
  'Neler değişti ve nasıl doğrulandı?': 'What changed and how was it verified?',
  'PR başlığı': 'PR title',
  'PR açıklaması (opsiyonel)': 'PR description (optional)',
  'Yeni commit mesajı': 'New commit message',

  // --- Kurumsal demo / ortam rayları ---
  'Güncelle & Birleştir': 'Update & merge',
  'Merge (Parabolü Kapat)': 'Merge (close the arc)',
  'Yerelde yok': 'Not local',
  'eşit': 'in sync',
  'Korumalı': 'Protected',
  'Merge Çakışması Tespit Edildi': 'Merge conflict detected',
  'Tek Tıkla Temizle (Prune Gone)': 'Clean up in one click (Prune Gone)',
  'Proje yükleniyor...': 'Loading project...',
  'Dal main\'in gerisinde: güncelle, CI\'ı bekle, birleştir': 'Branch is behind main: update, wait for CI, merge',
  'Bu dalın yerel kopyası yok': 'This branch has no local copy',
  'Yerelde İndir & Geç (git switch --track)': 'Fetch locally & switch (git switch --track)',
  'PR Kapat & Uzak Dalı Sil': 'Close PR & delete remote branch',
  'Yerel kopya main ile eşit, bekleyen değişiklik yok': 'The local copy matches main; no pending changes',
  'Kalıntı dalı sil': 'Delete the leftover branch',
  'Korumalı dal: doğrudan push engelli': 'Protected branch: direct push is blocked',
  'Tüm ortam rayları arasında geçiş yap': 'Switch between all environment rails',
  'Ortam rayı seç': 'Choose environment rail',
  'Yukarı (daha önce birleşir)': 'Up (merges earlier)',
  'Aşağı': 'Down',
  'Koyu temaya geç': 'Switch to dark theme',

  // --- index.html (statik) ---
  'Merge sonrası omurga testleri': 'Post-merge spine tests',
  'GitHub main dal koruma ve güvenlik durumu': 'GitHub main branch protection and security status',
  'Tema değiştir (Koyu / Açık)': 'Toggle theme (Dark / Light)',
  '📂 Klasör/dosya merceği (örn: internal/mcp)': '📂 Folder/file lens (e.g. internal/mcp)',
  'Omurga dalını değiştir': 'Change spine branch',
  "Yerel omurga commit'lerini uzağa pushla": 'Push the local spine commits to the remote',
  'main ↔ origin/main · Eşitlemek için tıklayın': 'main ↔ origin/main · Click to sync',
  'Görünümü sıfırla': 'Reset view',
  'Birleşmiş': 'Merged',
  'Hazır': 'Ready',
}));

// Sayı / dal adı içeren desenler. Sıra önemli: önce uzun/özel olanlar.
const PATTERNS = [
  [/^(\d+) (saniye|dakika|saat|gün|hafta|ay|yıl) önce$/, (m, n, u) => `${n} ${({ saniye: 'second', dakika: 'minute', saat: 'hour', gün: 'day', hafta: 'week', ay: 'month', yıl: 'year' })[u]}${n === '1' ? '' : 's'} ago`],
  [/^(✓ )?(\d+) artık dal temizlendi$/, '$1$2 leftover branch(es) cleaned up'],
  [/^Çakışan dosyalar: (.+)$/, 'Conflicting files: $1'],
  [/^İnceleme: (.+)$/, 'Review: $1'],
  [/^Kuyruk (\d+)\. sırada \((.+?)\) durur: (.+)\. Ondan sonrakiler, engel aşılana kadar bekler\.$/, 'The queue stops at position $1 ($2): $3. Later ones wait until the blocker is cleared.'],
  [/kuyruğa girmeden önce de main ile çakışıyor/g, 'already conflicts with main before entering the queue'],
  [/^(#\d+ \S+): CI kırmızı; birleşmeden önce düzeltilmeli\.$/, '$1: CI is red; fix it before merging.'],
  [/^(#\d+ \S+): CI sürüyor\.$/, '$1: CI is still running.'],
  [/^\[Demo\] (.+?) için (.+?) akışı simüle edilir$/, '[Demo] The $2 flow is simulated for $1'],
  [/^Satır (\d+)[–-](\d+)$/, 'Lines $1–$2'],
  [/^(\d+) satır$/, '$1 lines'],
  [/^Simülasyon: (.+)$/, 'Simulation: $1'],
  [/^main farkı: (.+)$/, 'Difference from main: $1'],
  [/^Uncommitted \(Staged \+ Untracked\): (\d+) dosya$/, 'Uncommitted (Staged + Untracked): $1 file(s)'],
  [/ · Süre: /, ' · Duration: '],
  [/^Patlayan Adım: (.+)$/, 'Failing step: $1'],
  [/^Gürültüsüz CI Hata Ayıklayıcı \((\d+) kritik bulgu\):$/, 'Noise-free CI debugger ($1 critical finding(s)):'],
  [/^(\d+) Dosya Bekliyor$/, '$1 file(s) waiting'],
  [/^Kaydedilecek Açık Dosyalar \((\d+) dosya\)$/, 'Open files to save ($1 file(s))'],
  [/^(\d+) dosya · (\+\d+ \/ -\d+)$/, '$1 file(s) · $2'],
  [/^Commit & PR #(\d+)['’][a-zıüö]+ Pushla$/, 'Commit & push to PR #$1'],
  [/^PR #(\d+) Başlık & Açıklama Düzenle$/, 'Edit PR #$1 title & description'],
  [/^Örn: (.+)$/, 'e.g. $1'],
  [/^main omurgasıyla eşitlendi · Yeni commi…$/, 'In sync with the main spine · No new commi…'],
  [/^main omurgasıyla eşitlendi · Yeni commit veya değişiklik yok$/, 'In sync with the main spine · No new commit or change'],
  [/^(↑\d+ ↓\d+) · yerel \+ uzak$/, '$1 · local + remote'],
  [/^(↑\d+ ↓\d+) · uzak$/, '$1 · remote'],
  [/^(↑\d+ ↓\d+) · yerel$/, '$1 · local'],
  [/^Proje değiştirildi: (.+?) \((\d+) Geliştirici\)$/, 'Project switched: $1 ($2 developers)'],
  [/^Korumalı \(PR Zorunlu \+ (\d+) Onay \+ Strict CI \+ Force-Push Kilitli\)$/, 'Protected (PR required + $1 approvals + Strict CI + force-push locked)'],
  [/^Ortam terfi PR'ı: (.+)$/, 'Environment promotion PR: $1'],
  [/^(.+) rayını öne al \(aktif omurga yap\)$/, 'Bring the $1 rail forward (make it the active spine)'],
  [/^(\S+) koruma altında: doğrudan push edilemez\. '\+ New Branch' ile dal açıp PR gönderin\.$/, "$1 is protected: you cannot push directly. Open a branch with '+ New Branch' and send a PR."],
  // Depo seçici seçenekleri
  [/\(Canlı\)$/, '(Live)'],
  [/\(Temel Demo\)$/, '(Basic Demo)'],
  [/\((\d+) Geliştirici · Enterprise Demo\)/, '($1 Developers · Enterprise Demo)'],
  // Kart etiketleri
  [/^PR #(\d+) · Çakışma$/, 'PR #$1 · Conflict'],
  [/^PR #(\d+) · CI Çalışıyor$/, 'PR #$1 · CI Running'],
  [/^PR #(\d+) · CI Hatası$/, 'PR #$1 · CI Failed'],
  [/^PR #(\d+) · Hazır$/, 'PR #$1 · Ready'],
  [/^PR #(\d+) CI Hatası: (.+)$/, 'PR #$1 CI failure: $2'],
  [/^Cross-PR Çarpışma \(([^)]+)\)$/, 'Cross-PR collision ($1)'],
  [/^(\d+) dosya bekliyor · İncelemek için tıkla(?:…|yın)$/, '$1 file(s) waiting · Click to review'],
  [/^Çalışma ağacında (\d+) adet kaydedilmemiş dosya var\.$/, 'There are $1 unsaved file(s) in the working tree.'],
  [/^(\d+) dosya$/, '$1 file(s)'],
  [/^(\d+) Dosya Değişti$/, '$1 file(s) changed'],
  [/^main omurgasında taze dal · İlk commit(?:inizi bekliyor|i…)$/, 'Fresh branch on main · Waiting for your first commit'],
  [/^Yerel: main'e göre (\d+) commit ileride(?:, (\d+) kaydedilmemiş dosya)?$/, (m, a, d) => `Local: ${a} commit(s) ahead of main${d ? `, ${d} uncommitted file(s)` : ''}`],
  [/^Uzakta açık Pull Request #(\d+)$/, 'Open Pull Request #$1 on the remote'],
  [/^Geliştirici: (.+)$/, 'Developer: $1'],
  [/^(.+) uzakta merge edilip silinmiş; yerelde temizlenebilir$/, '$1 was merged and deleted on the remote; it can be cleaned up locally'],
  [/^(.+) \(yerel\) → (.+) \(PR #(\d+)\)$/, '$1 (local) → $2 (PR #$3)'],
  [/^(.+) \(yerel\)$/, '$1 (local)'],
  [/^Tümü \((\d+) düğüm\):$/, 'All ($1 nodes):'],
  [/^• (\d+) yerel dal \(klasik 'git branch' sayısı\)$/, "• $1 local branches (the classic 'git branch' count)"],
  [/^• (\d+) GitHub birleşmiş PR parabolü$/, '• $1 GitHub merged PR arc(s)'],
  [/^• (\d+) diğer uzak\/sanal dal\.$/, '• $1 other remote/virtual branches.'],
  [/^main testleri başarılı · CI · (.+)$/, 'main tests passed · CI · $1'],
  [/^main testleri (başarısız|koşuyor)(.*)$/, (m, s, rest) => `main tests ${s === 'koşuyor' ? 'running' : 'failed'}${rest}`],
  [/^✓ main CI: ayrıntı için tıklayın$/, '✓ main CI: click for details'],
  [/^Çalışma klasörü şu an "([^"]+)" dalında \(main değil\); (\d+) dosya kaydedilmemiş\.$/, 'The working folder is currently on "$1" (not main); $2 file(s) are unsaved.'],
  [/^Çalışma klasörü şu an "([^"]+)" dalında \(main değil\)\.$/, 'The working folder is currently on "$1" (not main).'],
  [/^Omurga dalı: (\S+) \(otomatik tespit\) — değiştir$/, 'Spine branch: $1 (auto-detected) — change'],
  [/^Omurga dalı: (\S+) \(elle seçildi\) — değiştir$/, 'Spine branch: $1 (manually chosen) — change'],
  [/^(?:Fark var|Difference) \(([^)]*)\) · Şimdi senkronize etmek için tıklayın!$/, 'Difference ($1) · Click to sync now!'],
  [/^Fark var \(([^)]*)\)/, 'Difference ($1)'],
  [/^Veri toplama:$/, 'Data collection:'],
  [/ · (\d+(?:\.\d+)?) sn · /, ' · $1 s · '],
  [/^git fetch: tamamlandı · (.+)$/, 'git fetch: done · $1'],
  [/^(PR listesi|Birleşmiş PR): (\d+) kayıt alındı · (.+)$/, (m, k, n, rest) => `${k === 'PR listesi' ? 'PR list' : 'Merged PR'}: ${n} record(s) fetched · ${rest}`],
  [/^Koruma: tamamlandı · (.+)$/, 'Protection: done · $1'],
  [/^Birleşmiş PR ✓ (\d+)$/, 'Merged PR ✓ $1'],
  [/^PR listesi ✓ (\d+)$/, 'PR list ✓ $1'],
  [/^Koruma ✓$/, 'Protection ✓'],
  [/^Mevcut sürüm: (.+)$/, 'Current version: $1'],
  [/^Adım (\d+) \/ (\d+)$/, 'Step $1 / $2'],
  [/ · az önce$/, ' · just now'],
  [/ · (\d+) sn önce$/, ' · $1 s ago'],
  [/ · (\d+) dk önce$/, ' · $1 min ago'],
  [/ · (\d+) sa önce$/, ' · $1 h ago'],
  [/ · (\d+) gün önce$/, ' · $1 d ago'],
  [/ · tamamlandı · /, ' · done · '],
  [/^Satır (\d+)$/, 'Line $1'],
  [/^Satır (\d+)–(\d+)$/, 'Lines $1–$2'],
  [/^(\d+) dosya, (\d+) çakışma bloğu$/, '$1 file(s), $2 conflict block(s)'],
  [/^(\d+) çakışma bloğu$/, '$1 conflict block(s)'],
];

function lookupExact(core) {
  const hit = EXACT.get(core);
  if (hit !== undefined) return hit;
  // Baştaki emoji / numara / simge önekini ayır: "🌿 main'e Geç", "1. ✦ İkisini Alt Alta Koru".
  const m = core.match(/^([^\p{L}]*?)([\p{L}].*)$/u);
  if (m && m[1]) {
    const inner = EXACT.get(m[2]);
    if (inner !== undefined) return m[1] + inner;
  }
  return undefined;
}

const cache = new Map(); // tuval her yenilendiğinde aynı metinler tekrar tekrar gelir; deseni baştan koşturma
/** Saf: Türkçe arayüz metnini İngilizceye çevirir; tanınmayan metin AYNEN döner. */
export function translateTrToEn(str) {
  if (typeof str !== 'string' || !str) return str;
  const hit = cache.get(str);
  if (hit !== undefined) return hit;
  const out = translateUncached(str);
  if (cache.size > 4000) cache.clear();
  cache.set(str, out);
  return out;
}

function translateUncached(str) {
  if (str.includes('\n')) { // çok satırlı ipuçları: satır satır çevir (boş satırlar ve girintiler korunur)
    const lines = str.split('\n');
    const out = lines.map((ln) => translateTrToEn(ln));
    return out.some((v, i) => v !== lines[i]) ? out.join('\n') : str;
  }
  const core = str.trim();
  if (!core) return str;
  const lead = str.slice(0, str.indexOf(core));
  const trail = str.slice(str.indexOf(core) + core.length);
  const exact = lookupExact(core);
  if (exact !== undefined) return lead + exact + trail;
  let out = core;
  for (const [re, rep] of PATTERNS) {
    const next = out.replace(re, rep);
    if (next !== out) out = next;
  }
  if (out === core) {
    const m = core.match(/^([^\p{L}\d#"(]+)([\s\S]+)$/u); // baştaki emoji / simge öneki
    if (m) {
      const inner = translateTrToEn(m[2]);
      if (inner !== m[2]) return lead + m[1] + inner + trail;
    }
    return str;
  }
  return lead + out + trail;
}

// ------------------------- DOM katmanı -------------------------
const ATTRS = ['title', 'aria-label', 'placeholder'];
const SKIP_TAGS = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'CODE', 'PRE']);
const textState = new WeakMap(); // Text düğümü → {tr, en}
const attrState = new WeakMap(); // Element → {attr: {tr, en}}
const observers = new WeakMap(); // Document → MutationObserver

function skipped(node) {
  const elem = node.nodeType === 1 ? node : node.parentElement;
  return !elem || SKIP_TAGS.has(elem.tagName) || Boolean(elem.closest?.('[data-no-i18n]'));
}

function xlateText(node) {
  const v = node.nodeValue;
  const st = textState.get(node);
  if (st && st.en === v) return; // kendi yazdığımız çeviri
  if (!v || !v.trim() || skipped(node)) { if (st) textState.delete(node); return; }
  const en = translateTrToEn(v);
  if (en !== v) { textState.set(node, { tr: v, en }); node.nodeValue = en; } else if (st) textState.delete(node);
}

function xlateAttrs(elem) {
  if (elem.nodeType !== 1 || elem.tagName === 'SCRIPT' || elem.tagName === 'STYLE' || elem.closest?.('[data-no-i18n]')) return; // TEXTAREA/CODE içeriği çevrilmez ama aria-label/title/placeholder çevrilir
  let st = attrState.get(elem);
  for (const a of ATTRS) {
    const v = elem.getAttribute(a);
    if (v == null) continue;
    if (st?.[a] && st[a].en === v) continue;
    const en = translateTrToEn(v);
    if (en !== v) {
      if (!st) { st = {}; attrState.set(elem, st); }
      st[a] = { tr: v, en };
      elem.setAttribute(a, en);
    } else if (st?.[a]) delete st[a];
  }
}

function walk(root, fn, attrFn) {
  if (!root) return;
  if (root.nodeType === 3) { fn(root); return; }
  if (root.nodeType !== 1 && root.nodeType !== 9 && root.nodeType !== 11) return;
  if (root.nodeType === 1) attrFn(root);
  const doc = root.ownerDocument || root;
  const tw = doc.createTreeWalker(root, 0x1 | 0x4); // SHOW_ELEMENT | SHOW_TEXT
  let n = tw.nextNode();
  while (n) {
    if (n.nodeType === 3) fn(n); else attrFn(n);
    n = tw.nextNode();
  }
}

function restore(root) {
  walk(root, (n) => {
    const st = textState.get(n);
    if (st && n.nodeValue === st.en) n.nodeValue = st.tr;
    textState.delete(n);
  }, (elem) => {
    const st = attrState.get(elem);
    if (!st) return;
    for (const a of Object.keys(st)) if (elem.getAttribute(a) === st[a].en) elem.setAttribute(a, st[a].tr);
    attrState.delete(elem);
  });
}

/** EN kipinde sayfadaki (ve sonradan eklenen) Türkçe metni çevirir; TR kipinde özgün metni geri yükler. Tarayıcı dışında (testte sahte doc) etkisizdir. */
export function syncDomTranslation(doc, lang) {
  const root = doc?.body;
  if (!root || typeof doc.createTreeWalker !== 'function') return;
  const win = doc.defaultView || globalThis;
  const Obs = win.MutationObserver || globalThis.MutationObserver;
  let obs = observers.get(doc);
  if (lang !== 'en') {
    if (obs) { obs.disconnect(); observers.delete(doc); }
    restore(root);
    return;
  }
  walk(root, xlateText, xlateAttrs);
  if (obs || !Obs) return;
  obs = new Obs((muts) => {
    for (const m of muts) {
      if (m.type === 'childList') m.addedNodes.forEach((n) => walk(n, xlateText, xlateAttrs));
      else if (m.type === 'characterData') xlateText(m.target);
      else if (m.type === 'attributes') xlateAttrs(m.target);
    }
  });
  obs.observe(root, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ATTRS });
  observers.set(doc, obs);
}
