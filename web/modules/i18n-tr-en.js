// web/modules/i18n-tr-en.js - EN kipi için Türkçe → İngilizce DOM çeviri katmanı (sıfır bağımlılık).
//
// Neden var: arayüz metinlerinin büyük kısmı (modül şablonları, sunucudan gelen Radar/Log metinleri, index.html ipuçları) doğrudan
// Türkçe yazılmış ve `t(anahtar)` sözlüğünden geçmiyor. EN kipinde bunlar karışık dil olarak görünüyordu. Bu dosya, ekrana basılan
// metni (metin düğümleri + title / aria-label / placeholder) EN kipinde çevirir; TR kipinde hiçbir şeye dokunmaz ve TR'ye dönünce
// özgün metni geri yükler. Yeni metin eklerken tercih edilen yol hâlâ `i18n.js` sözlüğüdür (t()); bu katman güvenlik ağıdır.
// Eşleşmeyen metin olduğu gibi kalır (yanlış çeviri yerine Türkçe kalmasını yeğleriz).

// Go `fmt` biçimli sunucu mesajları (kuyruk / dal güncelleme / toplu yayın). `%s %v %q %w` = serbest metin (içte Türkçe varsa o da çevrilir),
// `%d` = sayı, `%S` = boşluksuz sözcük. Sunucu metni değişirse buradaki çift de güncellenmeli; eşleşmeyen mesaj Türkçe kalır.
const FMT = [
  // queue_step.go
  ['PR açık değil (%s)', 'PR is not open (%s)'],
  ['PR taslak (draft); önce "Ready for review" yapın', 'PR is a draft; mark it "Ready for review" first'],
  ["ana dalla çakışıyor (%s); önce Çakışma Stüdyosu'ndan çözün", 'conflicts with the base branch (%s); resolve it in Conflict Studio first'],
  ["GitHub'daki dal ucu yerel uzak kaydından farklı; yenileyip (git fetch) planı yeniden hesaplayın", 'the branch tip on GitHub differs from the local remote record; refresh (git fetch) and recompute the plan'],
  ['incelemede değişiklik istendi', 'changes were requested in review'],
  ['inceleme onayı gerekli', 'review approval required'],
  ['CI başarısız; kuyruk durur, önce testleri düzeltin', 'CI failed; the queue stops, fix the tests first'],
  ["main'in %d yeni commit'i dalın içine merge edilip uzak PR dalına push edilir; CI yeniden başlar", '%d new commit(s) from main are merged into the branch and pushed to the remote PR branch; CI restarts'],
  ["dal main'e göre güncel ve CI yeşil; PR birleştirilebilir (merge commit)", 'the branch is up to date with main and CI is green; the PR can be merged (merge commit)'],
  ['CI sürüyor; bitince bu adım yeniden planlanır', 'CI is still running; this step is re-planned when it finishes'],
  ['CI durumu bilinmiyor (kontrol yok ya da henüz başlamadı); yeşil varsayılmaz', 'CI status unknown (no checks, or not started yet); never assumed green'],
  ["ana dalın %d yeni commit'i dalın içine merge edilip uzak dala push edilir", '%d new commit(s) from the base branch are merged into the branch and pushed to the remote branch'],
  ['yerel/GitHub-dışı depo: dal ana dala göre güncel ve temiz; izole worktree ile birleştirilebilir', 'local / non-GitHub repository: the branch is up to date with the base and clean; it can be merged with an isolated worktree'],
  ["bu dalın açık bir PR'ı yok", 'this branch has no open PR'],
  ["PR durumu GitHub'dan okunamadı (gh); yeşil varsayılmaz", 'PR status could not be read from GitHub (gh); never assumed green'],
  ['%s için şimdilik yapılacak bir şey yok: %s', 'Nothing to do for %s for now: %s'],
  ['%s için adım uygulanamaz: %s', 'The step cannot be applied for %s: %s'],
  ['kuyruk adımı planı değişti veya onaylanmadı (dal, main ya da CI durumu ilerlemiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey değiştirilmedi', 'the queue step plan changed or was not confirmed (the branch, main or CI status may have moved); review and confirm the plan again. Nothing was changed'],
  ['dal bulunamadı: %s', 'branch not found: %s'],
  ['henüz açık bir proje yok', 'no project is open yet'],
  ['Simülasyon: inceleme durumu değerlendirilmez.', 'Simulation: review status is not evaluated.'],
  ['uzak depo okunamadı (git fetch): %s', 'could not read the remote (git fetch): %s'],
  ['#%d güncellendi; CI yeniden başladı, bitince sıradaki adım birleştirmedir', '#%d updated; CI restarted, the next step is the merge once it finishes'],
  ['%s → %s birleştirildi (izole worktree, dal ucu %s)', '%s → %s merged (isolated worktree, branch tip %s)'],
  ['PR #%d birleştirilemedi, hiçbir şey değiştirilmedi: %s', 'PR #%d could not be merged, nothing was changed: %s'],
  ['PR #%d birleştirildi (merge commit, dal ucu %s)', 'PR #%d merged (merge commit, branch tip %s)'],
  ['izole worktree dizini oluşturulamadı: %s', 'could not create the isolated worktree directory: %s'],
  ['izole worktree açılamadı (%s): %s', 'could not open the isolated worktree (%s): %s'],
  ['%s birleştirilemedi: %s', '%s could not be merged: %s'],
  ['%s → %s pushlanamadı: %s', '%s → %s could not be pushed: %s'],
  // queue_run.go
  ['kullanıcı durdurdu', 'stopped by the user'],
  ['etkin proje değişti; koşu durduruldu (başka projeye işlem gitmesin)', 'the active project changed; the run was stopped (so no action reaches another project)'],
  ['%s için plan alınamadı: %s', 'could not get a plan for %s: %s'],
  ['%s dalının ucu onaylanandan farklı (beklenen %s, bulunan %s): biri dışarıdan push etmiş olabilir', 'the tip of %s differs from the approved one (expected %s, found %s): someone may have pushed from outside'],
  ['%s zaten birleşmiş (atlandı)', '%s is already merged (skipped)'],
  ['%s için CI %d dk içinde bitmedi (%s)', 'CI for %s did not finish within %d min (%s)'],
  ['%s adımı uygulanamadı: %s', 'the step for %s could not be applied: %s'],
  ['%s güncellendi ancak yeni dal ucu okunamadı; güvenlik için durduruldu', '%s was updated but the new branch tip could not be read; stopped for safety'],
  ["%s main'e göre güncellendi; CI yeniden başladı", '%s was updated against main; CI restarted'],
  ['%s birleştirildi', '%s merged'],
  ['%s için bilinmeyen adım: %s', 'unknown step for %s: %s'],
  ["%s açık bir PR'a bağlı değil; koşu PR'sız dalı birleştirmez", '%s is not linked to an open PR; the run does not merge branches without a PR'],
  ['%s dalının uzak ucu okunamadı (git fetch gerekebilir); koşu başlatılamaz', 'could not read the remote tip of %s (a git fetch may be needed); the run cannot start'],
  ["kuyruğun ilk PR'ı sorunsuz birleşemiyor; koşu başlatılamaz", 'the first PR in the queue cannot merge cleanly; the run cannot start'],
  ['%d PR koşuya girmez (ilk sorunlu PR ve sonrakiler); koşu bitince yeniden planlayın.', '%d PR(s) will not enter the run (the first problematic PR and those after it); re-plan when the run finishes.'],
  ["Her PR için sırayla: gerekirse dalı main'e göre güncelle (uzak PR dalına push) → CI yeşil olana kadar bekle → PR'ı birleştir (--match-head-commit; koruma atlatılmaz).", 'For each PR in order: update the branch against main if needed (push to the remote PR branch) → wait until CI is green → merge the PR (--match-head-commit; protection is never bypassed).'],
  ['İlk sorunda durur (çakışma, kırmızı CI, inceleme engeli, dışarıdan değişen dal ucu, zaman aşımı); CI beklemesi en fazla %d dk. CI bilinmiyorsa yeşil varsayılmaz.', 'Stops at the first problem (conflict, red CI, review blocker, branch tip changed from outside, timeout); CI waiting is at most %d min. Unknown CI is never assumed green.'],
  ['GitArc kapanırsa koşu kendiliğinden devam etmez; yeniden planlayıp onaylarsınız. İstediğiniz an durdurabilirsiniz.', 'If GitArc closes, the run does not resume by itself; you re-plan and confirm again. You can stop it at any time.'],
  ['GitArc kapandı ya da yeniden başladı; koşu kendiliğinden devam etmez. Yeniden planlayıp onaylayın.', 'GitArc was closed or restarted; the run does not resume by itself. Re-plan and confirm.'],
  ['bu projede zaten çalışan bir kuyruk koşusu var; önce durdurun ya da bitmesini bekleyin', 'a queue run is already running in this project; stop it or wait for it to finish'],
  ['bu projede zaten çalışan bir kuyruk koşusu var (başka bir süreçte, örn. MCP; orada durdurun)', 'a queue run is already running in this project (in another process, e.g. MCP; stop it there)'],
  ['bu projede zaten çalışan bir kuyruk koşusu var', 'a queue run is already running in this project'],
  ['koşu başlatılamaz: %s', 'the run cannot start: %s'],
  ['koşu planı değişti veya onaylanmadı (dal ucu ya da main ilerlemiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey başlatılmadı', 'the run plan changed or was not confirmed (a branch tip or main may have moved); review and confirm the plan again. Nothing was started'],
  ['Koşu başladı: %d PR sırayla işlenecek', 'Run started: %d PR(s) will be processed in order'],
  ['Koşu bitti: %d PR birleştirildi', 'Run finished: %d PR(s) merged'],
  ['Koşu durdu (%s): %s', 'Run stopped (%s): %s'],
  ['koşu başka bir süreçte (örn. MCP sunucusu) çalışıyor; oradan durdurun', 'the run is active in another process (e.g. the MCP server); stop it there'],
  ['bu projede çalışan bir kuyruk koşusu yok', 'there is no running queue run in this project'],
  ['#%d %S: %s', '#%d %S: %s'], // "#233 dal-adı: <neden>" — nedeni özyinelemeli çevirir
  // branch_update.go
  ['%s ana dala göre güncellendi (%d commit)', '%s was updated against the base branch (%d commit(s))'],
  ['%s zaten ana dala göre güncel; yapılacak bir şey yok', '%s is already up to date with the base branch; nothing to do'],
  ["%s ana dalla çakışıyor (%s); güncelleme yapılmadı, önce çakışmayı Çakışma Stüdyosu'ndan çözün", '%s conflicts with the base branch (%s); no update was made, resolve the conflict in Conflict Studio first'],
  ['%s güncellenemez: %s', '%s cannot be updated: %s'],
  ['güncelleme planı değişti veya onaylanmadı (dal ya da ana dal ilerlemiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey değiştirilmedi', 'the update plan changed or was not confirmed (the branch or the base branch may have moved); review and confirm the plan again. Nothing was changed'],
  ['dal açık değil (birleşmiş ya da silinmiş)', 'the branch is not open (merged or deleted)'],
  ['ana dalla çakışıyor', 'conflicts with the base branch'],
  ['ana dala göre güncel', 'up to date with the base branch'],
  ["ana dalın %d yeni commit'i temiz merge edilir", '%d new commit(s) from the base branch merge cleanly'],
  ['ana dalın kendisi güncellenemez', 'the base branch itself cannot be updated'],
  ['dal uzakta yok; önce push edin (güncelleme uzak PR dalını günceller)', 'the branch is not on the remote; push it first (the update changes the remote PR branch)'],
  ['dalın ya da ana dalın ucu çözümlenemedi (uzak referanslar eski olabilir; `git fetch` gerekebilir)', 'could not resolve the tip of the branch or the base branch (remote refs may be stale; `git fetch` may be needed)'],
  ['simülasyon zaman aşımına uğradı', 'the simulation timed out'],
  ['%s ile çakışıyor', 'conflicts with %s'],
  ['simülasyon başarısız (git merge-tree hata kodu %d)', 'the simulation failed (git merge-tree error code %d)'],
  ["PR bir fork'tan geliyor ve bakımcıların düzenlemesine izin vermiyor; dal güncellenemez", 'the PR comes from a fork and does not allow maintainer edits; the branch cannot be updated'],
  ["PR'ın fork olup olmadığı `gh` ile okunamadı; fork PR'ında push reddedilebilir.", 'Could not read via `gh` whether the PR is from a fork; the push may be rejected on a fork PR.'],
  ["Yerel dal yalnızca uzakla AYNI noktadaysa ilerletilir; yerel-only commit'leriniz varsa dokunulmaz.", 'The local branch is only advanced if it is at the SAME point as the remote; local-only commits are left untouched.'],
  ["Güncelleme uzak PR dalına merge commit ekler (rebase/force-push yok) ve CI'ı yeniden başlatır.", 'The update adds a merge commit to the remote PR branch (no rebase / force-push) and restarts CI.'],
  ['izole worktree oluşturulamadı: %s', 'could not create the isolated worktree: %s'],
  ['ana dal dalın içine merge edilemedi, uzak dal DEĞİŞTİRİLMEDİ: %s', 'the base branch could not be merged into the branch; the remote branch was NOT changed: %s'],
  ['yeni commit çözümlenemedi: %s', 'could not resolve the new commit: %s'],
  ['güncelleme pushlanamadı, uzak dal DEĞİŞTİRİLMEDİ (uzak dal değişmiş ya da yazma izni yok olabilir): %s', 'the update could not be pushed; the remote branch was NOT changed (the remote branch may have changed or you may lack write access): %s'],
  ["%s, %s'e göre güncellendi (%d commit, yeni uç %s)%s", '%s was updated against %s (%d commit(s), new tip %s)%s'],
  [' (yerel dal uzakla aynı noktada değildi, dokunulmadı)', ' (the local branch was not at the same point as the remote; left untouched)'],
  [' (Team Server modunda aktif yerel HEAD değiştirilmedi)', ' (the active local HEAD was not changed in Team Server mode)'],
  [' (aktif dalda kaydedilmemiş değişiklik var, yerel dal ilerletilmedi)', ' (the active branch has unsaved changes; the local branch was not advanced)'],
  // publish.go
  ['temiz önek', 'clean prefix'],
  ["ana daldaki yerel commit'ler Push main ile gönderilir", 'local commits on the main branch are sent with Push main'],
  ['kaydedilmemiş dosyalar: önce commit edin (Çalışma Alanı)', 'unsaved files: commit them first (Working tree)'],
  ['ana/uzun ömürlü dal yayınlanmaz', 'the main / long-lived branch is not published'],
  ['dal birleşmiş ya da uzakta silinmiş; yeni bir dal açın', 'the branch is merged or deleted on the remote; open a new branch'],
  ['yerel kopyası yok (zaten yalnızca uzakta)', 'no local copy (already remote-only)'],
  ['aktif dalda %d kaydedilmemiş dosya var: önce commit edin', 'the active branch has %d unsaved file(s): commit them first'],
  ["ana dalla çakışıyor; önce Çakışma Stüdyosu'ndan çözün", 'conflicts with the base branch; resolve it in Conflict Studio first'],
  ['PR #%d zaten güncel (pushlanacak commit yok)', 'PR #%d is already up to date (no commits to push)'],
  ['ana dala göre yeni commit yok; yayınlanacak bir şey yok', 'no new commits against the base branch; nothing to publish'],
  ['yayınlanacak yerel dal yok', 'no local branch to publish'],
  ['%d dal yayınlanamıyor (aşağıdaki nedenlere bakın); onları listeden çıkarın', '%d branch(es) cannot be published (see the reasons below); remove them from the list'],
  ['Sıra, kuyruğun birleştirme sırasıdır: çakışma ihtimali olan dalları sonraya koyun.', 'The order is the queue merge order: put branches likely to conflict later.'],
  ['yayınlanamaz: %s', 'cannot be published: %s'],
  ['yayın planı değişti veya onaylanmadı (dal ucu ilerlemiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey yapılmadı', 'the publish plan changed or was not confirmed (a branch tip may have moved); review and confirm the plan again. Nothing was done'],
  ['Kuyruk başlatılmadı: ilk sorunda durdu.', 'Queue not started: stopped at the first problem.'],
  ['pushlandı, PR açıldı', 'pushed, PR opened'],
  ['pushlandı; mevcut PR güncellendi', 'pushed; the existing PR was updated'],
  // başlıklar / etiketler
  ['Toplu yayınla', 'Publish in bulk'],
  ['Toplu Yayınla', 'Bulk Publish'],
  ['Dal Güncelleme', 'Branch Update'],
  ['dal güncel olmalı', 'branch must be up to date'],
  ['Kuyruk Adımı', 'Queue Step'],
  ['sıradaki adım', 'next step'],
  ['planlanıyor', 'planning'],
  // --- Eylem günlüğü (gerçek ~/.gitarc/logs.json örneklerinden): başlıklar ---
  ['Omurga Dalı', 'Spine Branch'],
  ['Omurga Sync', 'Spine Sync'],
  ['Kalıntı Temizliği', 'Leftover Cleanup'],
  ['Push & PR Aç', 'Push & Open PR'],
  ['AI Önerisi Onaylandı', 'AI Suggestion Approved'],
  ['AI Önerisi Onayı', 'AI Suggestion Approval'],
  ['Çakışma Çözümü (%s)', 'Conflict Resolution (%s)'],
  ['Sürüm Kontrolü', 'Update Check'],
  ['Kuyruk Koşusu', 'Queue Run'],
  ['CI Yeniden Çalıştır', 'Re-run CI'],
  ['Kendini Güncelleme', 'Self-update'],
  ['Dal Silme', 'Delete Branch'],
  // mesajlar
  ["Dal origin'e pushlandı ve PR açıldı", 'Branch pushed to origin and PR opened'],
  ['omurga dalı %S olarak sabitlendi', 'spine branch pinned as %S'],
  ['main ↔ origin/main eşitlendi', 'main ↔ origin/main synced'],
  ['İzole git worktree içinde çözüldü (%s)', 'Resolved in an isolated git worktree (%s)'],
  ['%s çalıştırıldı', '%s was run'],
  ['Mevcut v%s · Uzak v%s (Güncelleme: %s)', 'Current v%s · Remote v%s (Update: %s)'],
  ['%d dal yayınlandı', '%d branch(es) published'],
  ['%s geçerli bir git deposu değil: %s', '%s is not a valid git repository: %s'],
  ['origin/main sürümü baz alınarak çakışma çözüldü; çalışma dizini temiz.', 'Conflict resolved based on the origin/main version; the working directory is clean.'],
  ['bekleyen AI önerisi yok (zaten onaylanmış, reddedilmiş veya süresi dolmuş olabilir)', 'no pending AI suggestion (it may already be approved, rejected or expired)'],
  ["Başarısız/iptal edilen işler GitHub Actions'ta yeniden kuyruğa alındı (--failed)", 'Failed/cancelled jobs were re-queued in GitHub Actions (--failed)'],
  ['Dal açıldı, commitlendi, pushlandı ve PR oluşturuldu (%s)', 'Branch opened, committed, pushed and PR created (%s)'],
  ['%S dalında main dalına göre henüz yeni bir commit veya değişiklik yok; önce değişiklik yapın ya da boş dalı silin', '%S has no new commit or change against main yet; make a change first or delete the empty branch'],
  ['dal pushlandı ancak PR açılamadı: %s', 'branch pushed but the PR could not be opened: %s'],
  ['push başarısız: %s', 'push failed: %s'],
  ['simülasyon deposunda omurga dalı değiştirilemez', 'the spine branch cannot be changed in a simulation repository'],
  ['%S uzun ömürlü bir dal (develop/release); GitArc bunu silmez, gerekiyorsa git ile elle silin', '%S is a long-lived branch (develop/release); GitArc does not delete it, delete it manually with git if needed'],
  ['omurga dalı uzağa pushlandı', 'spine branch pushed to the remote'],
  ["Değişiklikler '%s' dalına commitlendi", "Changes were committed to branch '%s'"],
  ['güvenli stage hatası: %s', 'safe stage error: %s'],
  ["GÜVENLİK ENGELİ: Gizli/korumalı dosya tespit edildi: '%s' (eşleşen kural: %s). Commit durduruldu!", "SECURITY BLOCK: secret/protected file detected: '%s' (matching rule: %s). Commit stopped!"],
  ["Yerel commit'ler origin'e pushlandı; mevcut PR güncellendi (yeni PR açılmadı)", 'Local commits were pushed to origin; the existing PR was updated (no new PR opened)'],
  ['%S kaldırıldı', '%S removed'],
  ['v%s → v%s kuruldu (imza doğrulandı); yeniden başlatın. Yedek: %s', 'v%s → v%s installed (signature verified); restart. Backup: %s'],
  ['koruma kuralı engelliyor: %s', 'blocked by a protection rule: %s'],
  [`PR #%d şu an birleştirilemiyor: %S dalının koruma kuralı engelliyor (zorunlu CI kontrolü henüz bitmemiş/geçmemiş olabilir). "⏳ CI Bitince Merge Et" ile kontroller yeşil olunca otomatik birleşmesini sağlayın; hiçbir şey değiştirilmedi`, `PR #%d cannot be merged right now: the protection rule of %S is blocking it (required CI checks may not have finished or passed yet). Use "⏳ Merge when CI finishes" so it merges automatically once the checks are green; nothing was changed`],
  ['%S dalı %d dosyayla oluşturuldu, commitlendi ve PR açıldı', 'branch %S was created with %d file(s), committed, and a PR was opened'],
  ['%S dalı (%S) açıldı', 'branch %S (%S) was opened'],
  ['Dala Geçiş', 'Switch Branch'],
  ['Dal Oluştur', 'Create Branch'],
  ['Aktif çalışma dalı değiştirildi', 'The active working branch was changed'],
  ['main omurgasına otomatik geçilemedi (kaydedilmemiş değişiklikleriniz çakışıyor olabilir): %s', 'could not switch to the main spine automatically (your unsaved changes may conflict): %s'],
  [`PR #%d %S an birleştirilemiyor: %S dalının koruma kuralı engelliyor (zorunlu CI kontrolü henüz bitmemiş/geçmemiş ya da onay eksik olabilir). "⏳ CI Bitince Merge Et" ile kontroller yeşil olunca otomatik birleşmesini sağlayın; hiçbir şey değiştirilmedi`, `PR #%d %S cannot be merged right now: the protection rule of %S is blocking it (required CI checks may not have finished or passed yet, or an approval may be missing). Use "⏳ Merge when CI finishes" so it merges automatically once the checks are green; nothing was changed`],
  [`PR #%d %S an birleştirilemiyor: %S dalının koruma kuralı engelliyor (zorunlu CI kontrolü henüz bitmemiş/geçmemiş olabilir). "⏳ CI Bitince Merge Et" ile kontroller yeşil olunca otomatik birleşmesini sağlayın; hiçbir şey değiştirilmedi`, `PR #%d %S cannot be merged right now: the protection rule of %S is blocking it (required CI checks may not have finished or passed yet). Use "⏳ Merge when CI finishes" so it merges automatically once the checks are green; nothing was changed`],
  ['Öneri Kartı (MCP)', 'Suggestion Card (MCP)'],
  ['commit mesajı boş olamaz', 'the commit message cannot be empty'],
  ['kuyruğa eklenemeyen dal: "%s" bulunamadı', 'branch that could not be queued: "%s" not found'],
  ["'%s' dosyası stage edilemedi: %s", "'%s' could not be staged: %s"],
  ['%S dalı için %d dosyalık öneri oluşturuldu (Kullanıcı onayı bekleniyor)', 'A suggestion for branch %S with %d file(s) was created (waiting for user approval)'],
  // arayüz
  ['Kalıntıyı Sil', 'Delete leftover'],
  ['Canlı Terminal', 'Live Terminal'],
  ['Kuyruk koşusu durdu', 'Queue run stopped'],
  ['İşlem', 'Action'],
  // release.go / release_channel.go (kanal modu)
  ["'%s' ön-sürüm kanalıdır; kararlı sürüm (%s) kesilemez. Örn: %s", "'%s' is a pre-release channel; a stable version (%s) cannot be cut from it. E.g. %s"],
  ["'%s' ön-sürüm kanalıdır; kararlı sürüm (%s) kesilemez", "'%s' is a pre-release channel; a stable version (%s) cannot be cut from it"],
  ['Release PR (CHANGELOG) yalnızca kararlı kanal içindir', 'Release PR (CHANGELOG) is for the stable channel only'],
  ['%S kanalının en yeni sürümü (v%S), kurulu sürümden (v%S) eski; geri sürüme düşülmez', "The newest version on the %S channel (v%S) is older than the installed one (v%S); GitArc never downgrades"],
  ['beta kanalı bilgisi okunamadı (%s); yalnızca kararlı sürüme bakıldı', 'beta channel info could not be read (%s); only the stable release was checked'],
  ['beta güncelleme dosyasında bu platform (%S) yok', 'the beta update file has no entry for this platform (%S)'],
  ['Kesilecek commit (%s) zaten %s etiketli; yeni sürüm öncekiyle birebir aynı olur. Önce yeni değişiklikleri o kanala birleştirin ya da doğru kanalı seçin', 'The commit to be cut (%s) is already tagged %s; the new release would be identical to it. Merge the new changes into that channel first, or pick the right channel'],
  ["Çalışma klasörü hiçbir dalda değil (detached HEAD); sürüm eski bir commit'ten kesilebilir. Bir kanal (main/beta) seçmeniz önerilir.", 'The working folder is not on any branch (detached HEAD); the release could be cut from an old commit. Picking a channel (main/beta) is recommended.'],
  ["'%s' kanalının ucu bulunamadı", "The tip of channel '%s' was not found"],
  ["'%s' kanalı uzakta bulunamadı; yerel dalın ucu kullanılacak", "Channel '%s' was not found on the remote; the local branch tip will be used"],
  ["Yerel '%s' dalında pushlanmamış %d commit var; etiket yalnızca uzaktaki uca (%s) konur.", "Local branch '%s' has %d unpushed commit(s); the tag is placed on the remote tip (%s) only."],
  ["Ön-sürüm (%s) '%s' kanalının ucundan oluşturulacak; kararlı kanalı etkilemez. Bu kanalın CI durumu denetlenmedi.", "Pre-release (%s) will be cut from the tip of channel '%s'; the stable channel is not affected. This channel's CI status was not checked."],
  ['.gitarc.json içinde release.script tanımlı değil', 'release.script is not defined in .gitarc.json'],
  ["%S betiği '%s' kanalının ucunda yok; betik kanalın ucunda (izole klasörde) koşar. Önce betiği o kanala birleştirin", "%S script is missing at the tip of channel '%s'; the script runs at the channel tip (in an isolated folder). Merge the script into that channel first"],
  ['bilinmeyen release kanalı: %S', 'unknown release channel: %S'],
  ['bir release zaten çalışıyor (%s); bitmesini bekleyin ya da "Durdur & Sil" ile geri alın', 'a release is already running (%s); wait for it to finish or undo it with "Stop & delete"'],
  ['geçersiz sürüm etiketi: %q (örn. v1.2.3)', 'invalid version tag: %q (e.g. v1.2.3)'],
  ['simülasyonda geri alınacak gerçek bir release yok', 'there is no real release to roll back in the simulation'],
  ['uzak etiketler okunamadı (ağ ya da yetki); hiçbir şey yapılmadı', 'could not read the remote tags (network or permission); nothing was done'],
  ['%s için silinecek bir şey yok (ne etiket, ne taslak, ne süren iş)', 'nothing to delete for %s (no tag, no draft, no running job)'],
  ["%s YAYINLANMIŞ bir sürüm; kullanıcılar indirmiş ya da güncelleme almış olabilir. GitArc yayınlanmış sürümü silmez: gerekirse GitHub'da elle silin", "%s is a PUBLISHED release; users may have downloaded it or received the update. GitArc never deletes a published release: delete it by hand on GitHub if needed"],
  ["%s taslağı olmayan eski bir etiket (en yeni sürüm değil, bu uygulama da az önce kesmedi); güvenlik için silinmez", "%s is an old tag without a draft (not the newest release, and this app did not just cut it); it is not deleted for safety"],
  ['çalışan release betiği durdurulur', 'the running release script is stopped'],
  ['GitHub Actions koşusu durdurulur: %s', 'GitHub Actions run is stopped: %s'],
  ['GitHub taslak sürümü ve yüklenen dosyaları silinir', 'the GitHub draft release and its uploaded files are deleted'],
  ['uzaktaki %s etiketi silinir', 'the remote %s tag is deleted'],
  ['yerel %s etiketi silinir', 'the local %s tag is deleted'],
  ['release betiği durduruldu', 'the release script was stopped'],
  ['release betiği henüz durmadı; birkaç saniye sonra yeniden deneyin. Hiçbir şey silinmedi', 'the release script has not stopped yet; try again in a few seconds. Nothing was deleted'],
  ['%d koşu henüz durmadı; birkaç saniye sonra yeniden deneyin. Hiçbir şey silinmedi (yayına alma adımı taslağı yayımlayabilir)', '%d run(s) have not stopped yet; try again in a few seconds. Nothing was deleted (the publish step could publish the draft)'],
  ['%d GitHub Actions koşusu durduruldu', '%d GitHub Actions run(s) stopped'],
  ['taslak sürüm silindi', 'the draft release was deleted'],
  ['uzak etiket silindi', 'the remote tag was deleted'],
  ['yerel etiket silindi', 'the local tag was deleted'],
  ['✓ %s geri alındı: %s', '✓ %s rolled back: %s'],
  ['geri alınamaz: %s', 'cannot roll back: %s'],
  ['geri alma planı değişti veya onaylanmadı (etiket, taslak ya da süren koşular değişmiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey değiştirilmedi', 'the rollback plan changed or was not confirmed (the tag, draft or running jobs may have changed); review and confirm the plan again. Nothing was changed'],
  ['geri alma yalnızca canlı (GitHub) depoda çalışır', 'rollback only works on a live (GitHub) repository'],
  ['%s bu arada YAYINLANMIŞ; GitArc yayınlanmış sürümü silmez. Taslak silinmedi; etiketlere de dokunulmadı', '%s was PUBLISHED in the meantime; GitArc never deletes a published release. The draft was not deleted and the tags were left alone'],
  ['taslak sürüm silinemedi: %s', 'could not delete the draft release: %s'],
  ['uzak etiket silinemedi: %s', 'could not delete the remote tag: %s'],
  ['yerel etiket silinemedi: %s', 'could not delete the local tag: %s'],
  ['PR #%d GitHub birleştiremiyor: PR %s ile GitHub tarafında çakışıyor (genelde CHANGELOG.md gibi dosyada; yerel `merge=union` kuralını GitHub uygulamaz). "↻ Güncelle & Birleştir" ile ana dalı PR dalının içine yerel olarak birleştirip pushlayın; hiçbir şey değiştirilmedi', 'GitHub cannot merge PR #%d: it conflicts with %s on GitHub (usually in a file like CHANGELOG.md; GitHub does not apply the local `merge=union` rule). Use "↻ Update & merge" to merge the base branch into the PR branch locally and push; nothing was changed'],
  ["Yerelde kalan bir dal okundu; GitHub'daki hâli farklı olabilir.", 'A local-only branch was read; its GitHub state may differ.'],
  ["İçerik birebir aynı; fark yalnızca commit geçmişinde (örn. karşılıklı birleştirme commit'leri).", 'Content is identical; the difference is only in commit history (e.g. mutual merge commits).'],
  ['Simülasyon: commit listesi ve satır sayıları yok.', 'Simulation: no commit list or line counts.'],
  ['dal bulunamadı: %S (ne yerelde ne uzakta; `git fetch` gerekebilir)', 'branch not found: %S (neither local nor remote; `git fetch` may be needed)'],
  ['simülasyon yalnızca ana dal (%s) ile bir dalı karşılaştırır', 'the simulation only compares the default branch (%s) with another branch'],
  ["Bu bağlantı tek bir işi göstermiyor; çalıştırmanın işleri listelendi.", "This link does not point to a single job; the run's jobs are listed."],
  ["İş henüz bitmedi; günlük bitince görünür.", "The job has not finished yet; its log appears when it does."],
  ["Günlük okunamadı (süresi dolmuş ya da yetki yok olabilir).", "The log could not be read (it may have expired, or access is missing)."],
  ["Simülasyon: gerçek CI günlüğü yok.", "Simulation: no real CI log."],
  ["Çevrimdışı yedek: gerçek CI günlüğü yok.", "Offline fallback: no real CI log."],
  ["bu kontrol bir GitHub Actions işi değil (üçüncü taraf kontrol olabilir); ayrıntısı uygulama içinde gösterilemez", "this check is not a GitHub Actions job (it may be a third-party check); its details cannot be shown in the app"],
  ['kontrol ayrıntısı GitHub\'dan okunamadı (gh): %s', 'could not read the check details from GitHub (gh): %s'],
  ["kontrol ayrıntısı çözümlenemedi", "could not parse the check details"],
  ['%S ucu güncellenemedi; ağı kontrol edin: %s', 'could not refresh %S tip; check the network: %s'],
  ['İzole klasörde (%s ucu %s) GITARC_RELEASE_VERSION=%s GITARC_RELEASE_CHANNEL=%s %s', 'In an isolated folder (%s tip %s) GITARC_RELEASE_VERSION=%s GITARC_RELEASE_CHANNEL=%s %s'],
  ['Kanal ucu (%s %s) için izole klasör açılıyor', 'Opening an isolated folder for the channel tip (%s %s)'],
];

const FMT_EXACT = new Map();
const FMT_PATTERNS = [];
// Daha uzun (daha özgül) biçimler önce denenir: '%s birleştirildi' kısa kalıbı 'Koşu bitti: %d PR birleştirildi'yi yutmasın.
for (const [tr, en] of [...FMT].sort((a, b) => b[0].replace(/%[sdvqwS]/g, '').length - a[0].replace(/%[sdvqwS]/g, '').length)) {
  if (!/%[sdvqwS]/.test(tr)) { FMT_EXACT.set(tr.trim(), en.trim()); continue; }
  const parts = tr.split(/(%[sdvqwS])/);
  let src = '^';
  for (const part of parts) {
    if (/^%[sdvqwS]$/.test(part)) src += part === '%d' ? '(\\d+)' : part === '%S' ? '(\\S+)' : '([\\s\\S]*?)';
    else src += part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  }
  FMT_PATTERNS.push([new RegExp(`${src}$`), (...m) => { // m = [tam, g1, g2, ..., offset, string]
    let i = 1;
    return en.replace(/%[sdvqwS]/g, () => translateTrToEn(m[i++]));
  }]);
}

// Tam metin eşleşmeleri (baştaki emoji/numara/simge öneki ayrıca ayıklanır; anahtarlar öneksiz yazılır).
const EXACT = new Map(Object.entries({
  'Bu kanalda daha yeni sürüm yok': 'No newer version on this channel',
  // --- Üst çubuk / depo seçici ---
  'Depo Seç': 'Select repository',
  'Depo seçici': 'Repository selector',
  'Yeni yerel Git deposu ekle': 'Add a new local Git repository',
  'Seçili projeyi GitArc listesinden kaldır (yerel dosyalarınız silinmez)': 'Remove the selected project from the GitArc list (your local files are not deleted)',
  'Sürüm, güncelleme ve Team modu': 'Version, updates and Team mode',
  'Birleşmiş Paraboller: birleşmiş tam parabol kemerlerini göster veya gizle': 'Merged arcs: show or hide the fully merged parabolic arcs',
  'Korumasız (Doğrudan push/force-push açık)': 'Unprotected (direct push / force-push allowed)',
  "İki dal/ray arasındaki farkı gör: hangi commit'ler ve dosyalar farklı (salt okunur)": 'See what differs between two branches/rails: which commits and files (read-only)',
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
  'Karşılaştır': 'Compare',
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
  'Sürüm yayınlar: etiket atar ve uzağa iter, GitHub Release açar ya da release betiğini çalıştırır': 'Publishes a release: creates and pushes the tag, opens a GitHub Release or runs the release script',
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
  ...FMT_PATTERNS,
  [/^(\d+) (saniye|dakika|saat|gün|hafta|ay|yıl) önce$/, (m, n, u) => `${n} ${({ saniye: 'second', dakika: 'minute', saat: 'hour', gün: 'day', hafta: 'week', ay: 'month', yıl: 'year' })[u]}${n === '1' ? '' : 's'} ago`],
  [/^(✓ )?(\d+) artık dal temizlendi$/, '$1$2 leftover branch(es) cleaned up'],
  [/^Çakışan dosyalar: (.+)$/, 'Conflicting files: $1'],
  [/^İnceleme: (.+)$/, 'Review: $1'],
  [/^Kuyruk (\d+)\. sırada \((.+?)\) durur: (.+)\. Ondan sonrakiler, engel aşılana kadar bekler\.$/, 'The queue stops at position $1 ($2): $3. Later ones wait until the blocker is cleared.'],
  [/kuyruğa girmeden önce de main ile çakışıyor/g, 'already conflicts with main before entering the queue'],
  [/^(#\d+ \S+): CI kırmızı; birleşmeden önce düzeltilmeli\.$/, '$1: CI is red; fix it before merging.'],
  [/^(#\d+ \S+): CI sürüyor\.$/, '$1: CI is still running.'],
  [/^(#\d+ \S+): CI iptal edildi \(test hatası değil\); iptal olan işi yeniden koşturun\.$/, '$1: CI was cancelled (not a test failure); re-run the cancelled job.'],
  [/^CI: iptal edildi \(test hatası değil; çoğu kez GitHub runner kapasitesi\)$/, 'CI: cancelled (not a test failure; often GitHub runner capacity)'],
  [/CI iptal edildi \(çoğu kez GitHub runner kapasitesi; test hatası değil\)/g, 'CI was cancelled (often GitHub runner capacity; not a test failure)'],
  [/ — iptal olan: /g, ' — cancelled: '],
  [/\. İptal olan işi yeniden koşturun \(gh run rerun <koşu> --failed\) ve kuyruğu yeniden başlatın/g, '. Re-run the cancelled job (gh run rerun <run> --failed) and restart the queue'],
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
  const hit = EXACT.get(core) ?? FMT_EXACT.get(core);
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
