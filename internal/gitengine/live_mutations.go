package gitengine

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"gitarc/internal/model"
)

// realBranchName: git'e gidecek GERÇEK dal adı. "(yerel)" eşlik kartının görünen adı geçerli bir dal adı değildir.
func realBranchName(b model.BranchArc) string {
	if b.ParentBranch != "" {
		return b.ParentBranch
	}
	return b.Name
}

func (m *Manager) findLiveBranch(live *repoEntry, branchID string) (model.BranchArc, model.CockpitSnapshot, error) {
	m.mu.RLock()
	opts := m.repoOptionsLocked()
	m.mu.RUnlock()

	snap, err := CollectLiveRepo(live.id, live.name, live.path, opts)
	if err != nil {
		return model.BranchArc{}, snap, err
	}
	for _, b := range snap.Branches {
		if b.ID == branchID {
			if err := validateBranchName(realBranchName(b)); err != nil {
				return model.BranchArc{}, snap, err
			}
			return b, snap, nil
		}
	}
	var fallback *model.BranchArc
	for i := range snap.Branches {
		b := snap.Branches[i]
		if b.Name == branchID {
			if b.State == "open" {
				if err := validateBranchName(b.Name); err != nil {
					return model.BranchArc{}, snap, err
				}
				return b, snap, nil
			}
			if fallback == nil {
				cp := b
				fallback = &cp
			}
		}
	}
	if fallback != nil {
		if err := validateBranchName(fallback.Name); err != nil {
			return model.BranchArc{}, snap, err
		}
		return *fallback, snap, nil
	}
	return model.BranchArc{}, snap, fmt.Errorf("%w: '%s' (az önce birleştirilmiş/silinmiş ya da ekran eski kalmış olabilir; ekran yenilenir, hiçbir şey değiştirilmedi)", errBranchGone, branchID)
}

func (m *Manager) createBranchLive(live *repoEntry, name, hemisphere, fromSHA string) (model.CockpitSnapshot, error) {
	snap, _ := m.Snapshot()
	for _, b := range snap.Branches {
		if strings.EqualFold(b.Name, name) {
			statusTxt := "açık"
			if b.State == "merged" || b.OriginGone {
				statusTxt = "birleşmiş/kalıntı"
			}
			return model.CockpitSnapshot{}, fmt.Errorf("'%s' dalı depoda zaten mevcut (%s); lütfen benzersiz bir dal adı belirleyin", name, statusTxt)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	args := []string{"branch", name}
	if fromSHA != "" {
		if !reSafeSHA.MatchString(fromSHA) {
			return model.CockpitSnapshot{}, fmt.Errorf("geçersiz kaynak SHA: %q", fromSHA)
		}
		args = append(args, fromSHA)
	}
	if out, _, err := runCmd(ctx, live.path, "git", args...); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("dal oluşturulamadı: %s (%v)", strings.TrimSpace(out), err)
	}
	if hemisphere == "upper" || m.IsTeamMode() {
		remoteName := pushRemoteFor(ctx, live.path, name)
		if _, err := checkPushRemote(ctx, live.path, remoteName); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("dal yerelde açıldı ancak pushlanamadı: %v", err)
		}
		if out, _, err := runCmd(ctx, live.path, "git", "push", "-u", remoteName, name); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("dal yerelde açıldı ancak %s uzak deposuna pushlanamadı: %s", remoteName, strings.TrimSpace(out))
		}
	}
	InvalidateGHCache(live.path)
	removeProposalFile(live.path)
	m.mu.Lock()
	m.pendingProposal = nil
	m.mu.Unlock()
	return m.Snapshot()
}

func (m *Manager) checkoutBranchLive(live *repoEntry, branchID string) (model.CockpitSnapshot, error) {
	b, _, err := m.findLiveBranch(live, branchID)
	if err != nil {
		return model.CockpitSnapshot{}, err
	}
	if b.ID == "local-wip-working-tree" || strings.HasPrefix(b.ID, "local-wip-") {
		return model.CockpitSnapshot{}, fmt.Errorf("sanal çalışma dalına doğrudan geçiş yapılamaz")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	args := []string{"switch", b.Name}
	if !b.HasLocal && b.HasRemote {
		remoteRef := b.RemoteRef
		if remoteRef == "" {
			remoteRef = "origin/" + b.Name
		}
		args = []string{"switch", "--track", remoteRef}
	}
	if out, _, err := runCmd(ctx, live.path, "git", args...); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("%s dalına geçilemedi (uncommitted çakışma olabilir): %s", b.Name, strings.TrimSpace(out))
	}
	return m.Snapshot()
}

func (m *Manager) commitWorkingTreeLive(live *repoEntry, branchName, commitMsg, prTitle, prBody string, pushAndPR bool, explicitFiles []string) (model.CockpitSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	defBranch := detectDefaultBranch(ctx, live.path)
	curOut, _, _ := runCmd(ctx, live.path, "git", "branch", "--show-current")
	curBranch := strings.TrimSpace(curOut)

	targetBranch := branchName
	if targetBranch == "" {
		targetBranch = curBranch
	}

	if pushAndPR {
		if targetBranch == "" || targetBranch == defBranch {
			return model.CockpitSnapshot{}, fmt.Errorf("PR açmak için %s dışında yeni bir özellik dalı adı girin", defBranch)
		}
		// Block pushing to an already merged branch BEFORE switching
		snap, _ := m.Snapshot()
		for _, b := range snap.Branches {
			if strings.EqualFold(b.Name, targetBranch) {
				if b.State == "merged" || b.OriginGone || (b.PR != nil && b.PR.ReviewState == "MERGED") {
					return model.CockpitSnapshot{}, fmt.Errorf("'%s' dalı zaten birleşmiş (merged/gone). Birleşmiş bir dalın üzerine push yapılamaz, lütfen yeni bir dal açın", targetBranch)
				}
				break
			}
		}
	}

	// Yeni dal açıldıktan sonra stage/commit patlarsa işlem YARIM kalmamalı: eskiden boş bir dal geride kalıyor, HEAD ona
	// taşınmış duruyor, yeniden deneme "dal zaten var/birleşmiş" diye engelleniyordu. Başlangıç noktası saklanır; yalnızca
	// bu işlemin açtığı VE hiç commit atılmamış dal geri alınır (çalışma ağacı ve indeks korunur).
	origBranch := curBranch
	origSHA := ""
	if out, _, err := runCmd(ctx, live.path, "git", "rev-parse", "HEAD"); err == nil {
		origSHA = strings.TrimSpace(out)
	}
	createdBranch := false
	rollbackBranch := func() string {
		if !createdBranch {
			return ""
		}
		back := []string{"switch", origBranch}
		if origBranch == "" {
			back = []string{"switch", "--detach", origSHA}
		}
		if _, _, err := runCmd(ctx, live.path, "git", back...); err != nil {
			return " (açılan dal geri alınamadı; elle `git switch` gerekebilir)"
		}
		if _, _, err := runCmd(ctx, live.path, "git", "branch", "-d", branchName); err != nil {
			return " (HEAD eski dala döndü ama açılan boş dal silinemedi)"
		}
		return " (açılan dal geri alındı, HEAD eski dalına döndü)"
	}

	if branchName != "" && branchName != curBranch {
		if _, _, err := runCmd(ctx, live.path, "git", "show-ref", "--verify", "--quiet", "refs/heads/"+branchName); err == nil {
			if out, _, swErr := runCmd(ctx, live.path, "git", "switch", branchName); swErr != nil {
				return model.CockpitSnapshot{}, fmt.Errorf("%s dalına geçilemedi: %s", branchName, strings.TrimSpace(out))
			}
		} else {
			out, _, cbErr := runCmd(ctx, live.path, "git", "checkout", "-b", branchName)
			if cbErr != nil {
				return model.CockpitSnapshot{}, fmt.Errorf("%s dalı açılamadı: %s", branchName, strings.TrimSpace(out))
			}
			createdBranch = true
		}
		curBranch = branchName
	}

	cfg := LoadGuardConfig(live.path)
	stagedFiles, err := StageSafeFiles(ctx, live.path, explicitFiles, cfg)
	if err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("%v%s", err, rollbackBranch())
	}
	_ = stagedFiles

	if out, _, err := runCmd(ctx, live.path, "git", "commit", "-m", commitMsg); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("commit atılamadı: %s%s", strings.TrimSpace(out), rollbackBranch())
	}
	createdBranch = false // commit atıldı: dal artık gerçek iş taşıyor, bundan sonra geri alınmaz

	if pushAndPR {
		remoteName := pushRemoteFor(ctx, live.path, curBranch)
		if _, err := checkPushRemote(ctx, live.path, remoteName); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("commit atıldı ancak %s dalı pushlanamadı: %v", curBranch, err)
		}
		if out, _, err := runCmd(ctx, live.path, "git", "push", "-u", remoteName, curBranch); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("commit atıldı ancak %s dalı pushlanamadı: %s", curBranch, strings.TrimSpace(out))
		}
		if _, err := exec.LookPath("gh"); err == nil {
			if _, rerr := ghRepoFor(ctx, live.path, remoteName); rerr == nil {
				title := strings.TrimSpace(prTitle)
				if title == "" {
					title = commitMsg
				}
				body := strings.TrimSpace(prBody)
				if body == "" {
					body = "GitArc kokpitinden oluşturuldu."
				}
				if _, prErr := createGitHubPR(ctx, live.path, createPRParams{
					Remote:        remoteName,
					HeadBranch:    curBranch,
					BaseBranch:    defBranch,
					Title:         title,
					Body:          body,
					IgnoreExists:  true,
					FriendlyError: true,
				}); prErr != nil {
					return model.CockpitSnapshot{}, prErr
				}
			}
		}
	}

	InvalidateGHCache(live.path)
	removeProposalFile(live.path)
	m.mu.Lock()
	m.pendingProposal = nil
	m.mu.Unlock()
	return m.Snapshot()
}

func (m *Manager) promoteBranchLive(live *repoEntry, branchID, prTitle, prBody string) (model.CockpitSnapshot, error) {
	b, snap, err := m.findLiveBranch(live, branchID)
	if err != nil {
		return model.CockpitSnapshot{}, err
	}
	if b.ParentBranch != "" {
		// "(yerel)" eşlik kartı: pushlanmamış commit'leri olan AÇIK PR dalı. İşlem gerçek dala gider; PR zaten var, yenisi açılmaz.
		for _, p := range snap.Branches {
			if p.Name == b.ParentBranch && p.ParentBranch == "" {
				b = p
				break
			}
		}
		if b.ParentBranch != "" || b.PR == nil {
			return model.CockpitSnapshot{}, fmt.Errorf("%s dalının açık PR'ı bulunamadı; yerel commit'leri pushlamak için önce \"Push & PR\" ile PR açın", realBranchName(b))
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	title := strings.TrimSpace(prTitle)
	if title == "" {
		title = b.LastCommitMsg
	}
	if title == "" {
		title = "feat: " + b.Name
	}

	if b.IsHEAD && snap.Repo.DirtyCount > 0 && !m.IsTeamMode() {
		commitMsg := strings.TrimSpace(prTitle)
		if commitMsg == "" {
			if sug, _, _ := buildSuggestedCommitAndPR(ctx, live.path, b.Name, nil, "", "", "", false); strings.TrimSpace(sug) != "" {
				commitMsg = strings.TrimSpace(sug)
			}
		}
		if commitMsg == "" {
			commitMsg = title
		}
		cfg := LoadGuardConfig(live.path)
		if _, addErr := StageSafeFiles(ctx, live.path, nil, cfg); addErr != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("güvenli stage hatası: %w", addErr)
		}
		if out, _, comErr := runCmd(ctx, live.path, "git", "commit", "-m", commitMsg); comErr != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("otomatik commit atılamadı: %s", strings.TrimSpace(out))
		}
	} else if b.AheadMain == 0 {
		// Uzun ömürlü kanallar (beta, develop vb.) daha önce merge edildiği için snapshot'ta merged/AheadMain=0
		// görünebilir; hata dönmeden önce gerçek git rev-list ile ana dala göre ileride commit var mı denetle.
		def := snap.Repo.DefaultBranch
		if def == "" {
			def = "main"
		}
		baseRef := def
		if rn := snap.Repo.RemoteName; rn != "" {
			if _, _, rerr := runCmd(ctx, live.path, "git", "rev-parse", "--verify", "--quiet", "refs/remotes/"+rn+"/"+def); rerr == nil {
				baseRef = rn + "/" + def
			}
		}
		targetRef := b.Name
		if _, _, lerr := runCmd(ctx, live.path, "git", "rev-parse", "--verify", "--quiet", "refs/heads/"+b.Name); lerr != nil && snap.Repo.RemoteName != "" {
			targetRef = snap.Repo.RemoteName + "/" + b.Name
		}
		aheadOut, _, aerr := runCmd(ctx, live.path, "git", "rev-list", "--count", baseRef+".."+targetRef)
		realAhead := 0
		if aerr == nil {
			_, _ = fmt.Sscanf(strings.TrimSpace(aheadOut), "%d", &realAhead)
		}
		if realAhead <= 0 {
			return model.CockpitSnapshot{}, fmt.Errorf("%s dalında %s dalına göre henüz yeni bir commit veya değişiklik yok; önce değişiklik yapın ya da boş dalı silin", b.Name, snap.Repo.DefaultBranch)
		}
		b.AheadMain = realAhead
	}

	remoteName := pushRemoteFor(ctx, live.path, b.Name)
	if _, err := checkPushRemote(ctx, live.path, remoteName); err != nil {
		return model.CockpitSnapshot{}, err
	}
	if out, _, err := runCmd(ctx, live.path, "git", "push", "-u", remoteName, b.Name); err != nil {
		if !isPushRejectedNonFastForward(out) {
			return model.CockpitSnapshot{}, fmt.Errorf("push başarısız: %s (%v)", strings.TrimSpace(out), err)
		}
		// Uzak dal ilerlemiş (örn. kuyruk PR dalına main'i birleştirip pushladı): ham git hatası yerine izole worktree'de birleştirip pushla.
		sha, ierr := m.integrateRemoteAndPush(live, snap, b, remoteName)
		if ierr != nil {
			return model.CockpitSnapshot{}, ierr
		}
		m.recordLog("ok", "Iraksayan Dal", b.Name, fmt.Sprintf("Uzakta ilerlemiş commit'ler yerel dalla birleştirildi (%s) ve pushlandı; zorla push yapılmadı", shortSHA(sha)), "")
	}
	// Daha önce birleşmiş uzun ömürlü dalda (örn. #218 beta MERGED) b.PR eski birleşmiş PR'ı taşır;
	// bu açık bir PR değildir, yeni terfi PR'ı açılmalıdır.
	hasOpenPR := b.PR != nil && b.PR.Number > 0 && b.State == "open" && !strings.EqualFold(b.PR.ReviewState, "MERGED") && !strings.EqualFold(b.PR.ReviewState, "CLOSED")
	if !hasOpenPR {
		if _, err := exec.LookPath("gh"); err == nil {
			if _, rerr := ghRepoFor(ctx, live.path, remoteName); rerr == nil {
				body := strings.TrimSpace(prBody)
				if body == "" {
					body = "GitArc canlı kokpitinden açıldı."
				}
				defBranch := detectDefaultBranch(ctx, live.path)
				if _, prErr := createGitHubPR(ctx, live.path, createPRParams{
					Remote:        remoteName,
					HeadBranch:    b.Name,
					BaseBranch:    defBranch,
					Title:         title,
					Body:          body,
					IgnoreExists:  true,
					FriendlyError: true,
				}); prErr != nil {
					return model.CockpitSnapshot{}, prErr
				}
			}
		}
	}
	InvalidateGHCache(live.path)
	removeProposalFile(live.path)
	m.mu.Lock()
	m.pendingProposal = nil
	m.mu.Unlock()
	return m.Snapshot()
}

// friendlyPRCreateError turns raw GitHub GraphQL `gh pr create` errors into honest Turkish guidance
// stating the exact GitHub repo tried for PR creation and the repo the branch was pushed to.
func friendlyPRCreateError(rawOut, branch, defBranch, prRepo, pushedRepo string) string {
	low := strings.ToLower(rawOut)
	if strings.Contains(low, "head sha can't be blank") || strings.Contains(low, "base sha can't be blank") || strings.Contains(low, "head ref must be a branch") {
		if prRepo != "" && pushedRepo != "" && prRepo != pushedRepo {
			return fmt.Sprintf("PR %s deposunda açılmaya çalışıldı ama '%s' dalı %s deposuna pushlandı (uzak depo uyuşmazlığı).", prRepo, branch, pushedRepo)
		}
		if prRepo != "" {
			return fmt.Sprintf("'%s' dalı %s deposuna pushlandı ancak GitHub PR oluşturamadı: %s içinde '%s' taban dalı veya '%s' dalı bulunamadı (taban dal henüz pushlanmamış olabilir).", branch, prRepo, prRepo, defBranch, branch)
		}
		return fmt.Sprintf("'%s' dalı pushlandı ancak GitHub PR oluşturamadı: '%s' taban dalı veya '%s' dalı uzak depoda eşleşmedi.", branch, defBranch, branch)
	}
	if strings.Contains(low, "no commits between") {
		if prRepo != "" {
			return fmt.Sprintf("%s deposunda '%s' ile '%s' arasında yeni commit farkı yok; önce yeni bir commit atıp tekrar deneyin.", prRepo, defBranch, branch)
		}
		return fmt.Sprintf("'%s' ile '%s' arasında GitHub'da yeni commit farkı yok; önce bu dalda yeni bir commit atıp tekrar deneyin.", defBranch, branch)
	}
	return fmt.Sprintf("dal pushlandı ancak PR açılamadı: %s", strings.TrimSpace(rawOut))
}

func (m *Manager) mergeBranchLive(live *repoEntry, branchID, strategy string) (model.CockpitSnapshot, error) {
	b, snap, err := m.findLiveBranch(live, branchID)
	if err != nil {
		return model.CockpitSnapshot{}, err
	}
	if b.Conflict != nil && b.Conflict.HasConflict && !b.Conflict.Resolved {
		return model.CockpitSnapshot{}, fmt.Errorf("%s dalında git merge-tree çakışması tespit edildi; önce çakışmayı çözün", b.Name)
	}
	if b.PR != nil && b.PR.CI != nil && b.PR.CI.State == "FAILURE" {
		return model.CockpitSnapshot{}, fmt.Errorf("%s dalında GitHub Actions CI başarısız; merge öncesi testleri düzeltin", b.Name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	defBranch := snap.Repo.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}

	if b.PR != nil && b.PR.Number > 0 {
		if _, err := exec.LookPath("gh"); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("PR merge için gh CLI gerekli")
		}
		curOut, _, _ := runCmd(ctx, live.path, "git", "branch", "--show-current")
		curBranch := strings.TrimSpace(curOut)
		teamMode := m.IsTeamMode()
		if !teamMode && curBranch == b.Name && snap.Repo.DirtyCount == 0 {
			_, _, _ = runCmd(ctx, live.path, "git", "checkout", defBranch)
			curBranch = defBranch
		}
		strat := normalizeMergeStrategy(strategy)
		mergeArgs := []string{"pr", "merge", strconv.Itoa(b.PR.Number)}
		if strat == "auto" {
			mergeArgs = append(mergeArgs, "--merge", "--auto")
		} else {
			mergeArgs = append(mergeArgs, "--"+strat)
		}
		deleteWithGH := (!teamMode && (snap.Repo.DirtyCount == 0 || curBranch != b.Name)) || (teamMode && curBranch != b.Name)
		if deleteWithGH {
			mergeArgs = append(mergeArgs, "--delete-branch")
		}
		mergeRemote := pushRemoteFor(ctx, live.path, b.Name)
		out, _, err := runGH(ctx, live.path, mergeRemote, mergeArgs...)
		if err != nil {
			if isBehindMergeError(out) {
				return model.CockpitSnapshot{}, fmt.Errorf("PR #%d birleştirilemedi: dal %s dalının gerisinde kaldı (korumada \"dal güncel olmalı\" açık). Önce \"↻ Güncelle & Birleştir\" ile dalı güncelleyin; hiçbir şey değiştirilmedi", b.PR.Number, defBranch)
			}
			if isPolicyBlockedMergeError(out) {
				return model.CockpitSnapshot{}, fmt.Errorf("%w: PR #%d şu an birleştirilemiyor: %s dalının koruma kuralı engelliyor (zorunlu CI kontrolü henüz bitmemiş/geçmemiş olabilir). \"⏳ CI Bitince Merge Et\" ile kontroller yeşil olunca otomatik birleşmesini sağlayın; hiçbir şey değiştirilmedi", errMergePolicyBlocked, b.PR.Number, defBranch)
			}
			if isNotCleanlyMergeableError(out) {
				return model.CockpitSnapshot{}, fmt.Errorf("PR #%d GitHub birleştiremiyor: PR %s ile GitHub tarafında çakışıyor (genelde CHANGELOG.md gibi dosyada; yerel `merge=union` kuralını GitHub uygulamaz). \"↻ Güncelle & Birleştir\" ile ana dalı PR dalının içine yerel olarak birleştirip pushlayın; hiçbir şey değiştirilmedi", b.PR.Number, defBranch)
			}
			return model.CockpitSnapshot{}, fmt.Errorf("PR #%d merge edilemedi: %s", b.PR.Number, strings.TrimSpace(out))
		}
		if teamMode && curBranch == b.Name && mergeRemote != "" {
			_, _, _ = runCmd(ctx, live.path, "git", "push", mergeRemote, "--delete", b.Name)
		}
		syncDefaultBranchNonDestructive(ctx, live.path, defBranch, teamMode)
		InvalidateGHCache(live.path)
		return m.Snapshot()
	}

	if m.IsTeamMode() {
		return model.CockpitSnapshot{}, fmt.Errorf("Team Server modunda paylaşılan çalışma dizininde yerel merge yapılamaz; PR üzerinden birleştirin")
	}
	if snap.Repo.DirtyCount > 0 {
		return model.CockpitSnapshot{}, fmt.Errorf("çalışma dizininde %d uncommitted değişiklik var; yerel merge öncesi commit veya stash yapın", snap.Repo.DirtyCount)
	}
	if cur, _, err := runCmd(ctx, live.path, "git", "branch", "--show-current"); err == nil && strings.TrimSpace(cur) != defBranch {
		if out, _, err := runCmd(ctx, live.path, "git", "checkout", defBranch); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("%s dalına geçilemedi: %s", defBranch, strings.TrimSpace(out))
		}
	}
	args := []string{"merge", "--no-ff", b.Name}
	if strategy == "squash" {
		args = []string{"merge", "--squash", b.Name}
	}
	if out, _, err := runCmd(ctx, live.path, "git", args...); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("yerel merge başarısız: %s", strings.TrimSpace(out))
	}
	if strategy == "squash" {
		_, _, _ = runCmd(ctx, live.path, "git", "commit", "-m", fmt.Sprintf("squash merge %s", b.Name))
	}
	InvalidateGHCache(live.path)
	removeProposalFile(live.path)
	m.mu.Lock()
	m.pendingProposal = nil
	m.mu.Unlock()
	return m.Snapshot()
}

func (m *Manager) updatePRMetaLive(live *repoEntry, branchID, title, body string) (model.CockpitSnapshot, error) {
	b, _, err := m.findLiveBranch(live, branchID)
	if err != nil {
		return model.CockpitSnapshot{}, err
	}
	if b.PR == nil || b.PR.Number <= 0 {
		return model.CockpitSnapshot{}, fmt.Errorf("%s dalında düzenlenecek açık PR yok", b.Name)
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("PR düzenlemek için gh CLI gerekli")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, _, err := runGH(ctx, live.path, pushRemoteFor(ctx, live.path, b.Name), "pr", "edit", strconv.Itoa(b.PR.Number), "--title", title, "--body", body)
	if err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("PR #%d güncellenemedi: %s", b.PR.Number, strings.TrimSpace(out))
	}
	InvalidateGHCache(live.path)
	removeProposalFile(live.path)
	m.mu.Lock()
	m.pendingProposal = nil
	m.mu.Unlock()
	return m.Snapshot()
}

func (m *Manager) amendLastCommitLive(live *repoEntry, branchID, message string) (model.CockpitSnapshot, error) {
	b, snap, err := m.findLiveBranch(live, branchID)
	if err != nil {
		return model.CockpitSnapshot{}, err
	}
	if !b.IsHEAD || b.State != "open" || b.Name == snap.Repo.DefaultBranch || b.AheadMain <= 0 {
		return model.CockpitSnapshot{}, fmt.Errorf("yalnızca aktif açık özellik dalının (HEAD) son commit mesajı değiştirilebilir")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if out, _, err := runCmd(ctx, live.path, "git", "commit", "--amend", "--only", "-m", message); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("commit mesajı güncellenemedi: %s", strings.TrimSpace(out))
	}
	if b.HasRemote {
		remoteName := pushRemoteFor(ctx, live.path, b.Name)
		if _, err := checkPushRemote(ctx, live.path, remoteName); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("yerelde mesaj değişti ancak push engellendi: %v", err)
		}
		if out, _, err := runCmd(ctx, live.path, "git", "push", "--force-with-lease", remoteName, b.Name); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("yerelde mesaj değişti ancak force-with-lease push başarısız: %s", strings.TrimSpace(out))
		}
	}
	InvalidateGHCache(live.path)
	removeProposalFile(live.path)
	m.mu.Lock()
	m.pendingProposal = nil
	m.mu.Unlock()
	return m.Snapshot()
}

func (m *Manager) pruneGoneLive(live *repoEntry) (model.CockpitSnapshot, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	_, _, _ = runCmd(ctx, live.path, "git", "fetch", "--prune", "origin")
	snapBefore, snapErr := m.Snapshot()
	if snapErr != nil {
		return model.CockpitSnapshot{}, 0, snapErr
	}

	curOut, _, _ := runCmd(ctx, live.path, "git", "branch", "--show-current")
	currentBranch := strings.TrimSpace(curOut)
	defBranch := detectDefaultBranch(ctx, live.path)

	if currentBranch != "" && currentBranch != defBranch && !m.IsTeamMode() && snapBefore.Repo.DirtyCount == 0 {
		for _, b := range snapBefore.Branches {
			if b.Name != currentBranch {
				continue
			}
			isMergedPR := b.PR != nil && b.PR.ReviewState == "MERGED" && b.RemoteAhead == 0
			if (b.OriginGone || b.State == "gone" || b.State == "merged" || isMergedPR) && b.UncommittedCount == 0 {
				if _, swErr := switchOffBranchForDelete(ctx, live.path, defBranch, snapBefore.Repo.DirtyCount); swErr == nil {
					currentBranch = defBranch
				}
			}
			break
		}
	}

	removedNames := map[string]bool{}
	for _, b := range snapBefore.Branches {
		if !b.HasLocal || b.Name == currentBranch || b.Name == defBranch || b.LongLived || b.WorktreePath != "" {
			continue
		}
		if b.ID == "local-wip-working-tree" || strings.HasPrefix(b.ID, "local-wip-") {
			continue
		}
		isMergedPR := b.PR != nil && b.PR.ReviewState == "MERGED" && b.RemoteAhead == 0 && b.UncommittedCount == 0
		if !b.OriginGone && b.State != "gone" && !isMergedPR && b.State != "merged" {
			continue
		}
		if err := validateBranchName(b.Name); err != nil {
			continue
		}
		if _, _, err := runCmd(ctx, live.path, "git", "branch", "-d", b.Name); err == nil {
			removedNames[b.Name] = true
		} else if isMergedPR || b.OriginGone || b.State == "merged" {
			if _, _, err := runCmd(ctx, live.path, "git", "branch", "-D", b.Name); err == nil {
				removedNames[b.Name] = true
			}
		}
	}

	remoteName := snapBefore.Repo.RemoteName
	if remoteName == "" {
		remoteName = "origin"
	}
	// Uzak kopyalar TEK `git push --delete a b c` ile silinir: her dal için ayrı push (ve ağ gidiş-dönüşü) yavaş
	// bir bağlantıda zaman bütçesini bitiriyor, ilk birkaç dal silinip kalanı sessizce atlanıyordu.
	var remoteTargets []string
	for _, b := range snapBefore.Branches {
		if !b.HasRemote || b.Name == currentBranch || b.Name == defBranch || b.LongLived {
			continue
		}
		mergedPR := b.PR != nil && b.PR.ReviewState == "MERGED" && b.RemoteAhead == 0
		if (b.State != "merged" && !mergedPR) || b.AheadMain != 0 {
			continue
		}
		if err := validateBranchName(b.Name); err != nil {
			continue
		}
		if _, _, err := runCmd(ctx, live.path, "git", "show-ref", "--verify", "--quiet", "refs/remotes/"+remoteName+"/"+b.Name); err == nil {
			remoteTargets = append(remoteTargets, b.Name)
		}
	}
	var pushOut string
	var pushErr error
	if len(remoteTargets) > 0 {
		args := append([]string{"push", remoteName, "--delete"}, remoteTargets...)
		pushOut, _, pushErr = runCmd(ctx, live.path, "git", args...)
		for _, n := range remoteTargets {
			// Başarıyı komutun çıkış koduna değil gerçek sonuca bakarak say (kısmi başarı mümkün).
			if _, _, err := runCmd(ctx, live.path, "git", "show-ref", "--verify", "--quiet", "refs/remotes/"+remoteName+"/"+n); err != nil {
				removedNames[n] = true
			}
		}
	}

	InvalidateGHCache(live.path)
	snap, err := m.Snapshot()
	if err == nil && pushErr != nil {
		failed := len(remoteTargets)
		for _, n := range remoteTargets {
			if removedNames[n] {
				failed--
			}
		}
		if failed > 0 {
			detail := fmt.Sprintf("%d uzak dal silinemedi: %s", failed, strings.TrimSpace(pushOut))
			if len(removedNames) == 0 {
				return snap, 0, fmt.Errorf("%s", detail)
			}
			m.recordLog("info", "Kalıntı Temizliği", "", detail, "")
		}
	}
	return snap, len(removedNames), err
}

func syncDefaultBranchNonDestructive(ctx context.Context, repoPath, defBranch string, teamMode bool) error {
	remote := pushRemoteFor(ctx, repoPath, defBranch)
	if remote == "" {
		remote = "origin"
	}
	if out, _, err := runCmd(ctx, repoPath, "git", "fetch", "--prune", remote); err != nil {
		return fmt.Errorf("git fetch başarısız: %s", strings.TrimSpace(out))
	}
	curOut, _, _ := runCmd(ctx, repoPath, "git", "branch", "--show-current")
	cur := strings.TrimSpace(curOut)
	if teamMode {
		if cur != defBranch {
			_, _, _ = runCmd(ctx, repoPath, "git", "fetch", "--prune", remote, defBranch+":"+defBranch)
		}
		return nil
	}
	statusOut, _, _ := runCmd(ctx, repoPath, "git", "status", "--porcelain")
	if cur == defBranch && strings.TrimSpace(statusOut) == "" {
		_, _, _ = runCmd(ctx, repoPath, "git", "merge", "--ff-only", remote+"/"+defBranch)
	} else {
		_, _, _ = runCmd(ctx, repoPath, "git", "fetch", "--prune", remote, defBranch+":"+defBranch)
	}
	return nil
}

func (m *Manager) syncSpineLive(live *repoEntry) (model.CockpitSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	defBranch := detectDefaultBranch(ctx, live.path)
	if err := syncDefaultBranchNonDestructive(ctx, live.path, defBranch, m.IsTeamMode()); err != nil {
		return model.CockpitSnapshot{}, err
	}
	InvalidateGHCache(live.path)
	removeProposalFile(live.path)
	m.mu.Lock()
	m.pendingProposal = nil
	m.mu.Unlock()
	return m.Snapshot()
}

func (m *Manager) pushSpineLive(live *repoEntry) (model.CockpitSnapshot, error) {
	if m.IsTeamMode() {
		return model.CockpitSnapshot{}, fmt.Errorf("Team Server modunda doğrudan omurga push kapalıdır")
	}
	snap, err := m.Snapshot()
	if err != nil {
		return model.CockpitSnapshot{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	defBranch := snap.Repo.DefaultBranch
	if defBranch == "" {
		defBranch = detectDefaultBranch(ctx, live.path)
	}
	if snap.Repo.BranchProtected {
		return model.CockpitSnapshot{}, fmt.Errorf("'%s' koruma altında: doğrudan push edilemez. '+ Yeni Dal' ile dal açıp PR gönderin", defBranch)
	}
	if snap.Repo.Ahead <= 0 {
		return model.CockpitSnapshot{}, fmt.Errorf("%s zaten uzak dalla eşit; pushlanacak yerel commit yok", defBranch)
	}
	if snap.Repo.Behind > 0 {
		return model.CockpitSnapshot{}, fmt.Errorf("uzak %s ileride (↓%d); önce omurgayı eşitleyin", defBranch, snap.Repo.Behind)
	}
	remoteName := pushRemoteFor(ctx, live.path, defBranch)
	if _, err := checkPushRemote(ctx, live.path, remoteName); err != nil {
		return model.CockpitSnapshot{}, err
	}
	if out, _, err := runCmd(ctx, live.path, "git", "push", remoteName, defBranch); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("%s pushlanamadı (%s): %s", defBranch, remoteName, shortErr(out, err))
	}
	InvalidateGHCache(live.path)
	return m.Snapshot()
}

func (m *Manager) deleteBranchLive(live *repoEntry, branchID string) (model.CockpitSnapshot, error) {
	b, snap, err := m.findLiveBranch(live, branchID)
	if err != nil {
		return model.CockpitSnapshot{}, err
	}
	if b.ID == "local-wip-working-tree" || strings.HasPrefix(b.ID, "local-wip-") {
		return model.CockpitSnapshot{}, fmt.Errorf("sanal çalışma dalı doğrudan silinemez")
	}
	if !b.HasLocal && !b.HasRemote {
		return model.CockpitSnapshot{}, fmt.Errorf("silinebilecek yerel veya uzak dal bulunamadı: %s", b.Name)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if b.LongLived {
		return model.CockpitSnapshot{}, fmt.Errorf("%s uzun ömürlü bir dal (develop/release); GitArc bunu silmez, gerekiyorsa git ile elle silin", b.Name)
	}
	if b.Name == snap.Repo.DefaultBranch {
		return model.CockpitSnapshot{}, fmt.Errorf("aktif çalışma dalı (%s) silinemez; önce başka dala geçin", b.Name)
	}
	if b.IsHEAD {
		if m.IsTeamMode() {
			return model.CockpitSnapshot{}, fmt.Errorf("Team Server modunda aktif çalışma dalı (%s) silinemez", b.Name)
		}
		defBranch := snap.Repo.DefaultBranch
		if defBranch == "" {
			defBranch = "main"
		}
		if _, swErr := switchOffBranchForDelete(ctx, live.path, defBranch, snap.Repo.DirtyCount); swErr != nil {
			return model.CockpitSnapshot{}, swErr
		}
	}

	if b.State == "open" && b.PR != nil && b.PR.Number > 0 {
		if _, err := exec.LookPath("gh"); err == nil {
			if prOut, _, prErr := runGH(ctx, live.path, pushRemoteFor(ctx, live.path, b.Name), "pr", "close", strconv.Itoa(b.PR.Number), "--delete-branch"); prErr != nil {
				return model.CockpitSnapshot{}, fmt.Errorf("PR #%d kapatılamadı: %s", b.PR.Number, strings.TrimSpace(prOut))
			}
		}
	}

	if b.HasLocal {
		if _, _, err := runCmd(ctx, live.path, "git", "branch", "-d", b.Name); err != nil {
			if outD, _, errD := runCmd(ctx, live.path, "git", "branch", "-D", b.Name); errD != nil {
				return model.CockpitSnapshot{}, fmt.Errorf("yerel dal silinemedi: %s", strings.TrimSpace(outD))
			}
		}
	}

	if b.HasRemote {
		remoteName := snap.Repo.RemoteName
		if remoteName == "" {
			remoteName = "origin"
		}
		refPath := "refs/remotes/" + remoteName + "/" + b.Name
		if _, _, err := runCmd(ctx, live.path, "git", "show-ref", "--verify", "--quiet", refPath); err == nil {
			if _, _, errR := runCmd(ctx, live.path, "git", "push", remoteName, "--delete", b.Name); errR != nil {
				_, _, _ = runCmd(ctx, live.path, "git", "update-ref", "-d", refPath)
			}
		}
	}

	InvalidateGHCache(live.path)
	removeProposalFile(live.path)
	m.mu.Lock()
	m.pendingProposal = nil
	m.mu.Unlock()
	return m.Snapshot()
}

// switchOffBranchForDelete moves HEAD off a branch before deleting it.
// If defBranch is already checked out in another git worktree (and this working tree is clean),
// it safely detaches HEAD at defBranch instead of failing — never touching the other worktree.
func switchOffBranchForDelete(ctx context.Context, repoPath, defBranch string, dirtyCount int) (detached bool, err error) {
	out, _, swErr := runCmd(ctx, repoPath, "git", "switch", defBranch)
	if swErr == nil {
		return false, nil
	}
	combined := strings.TrimSpace(out)
	if strings.Contains(strings.ToLower(combined), "already used by worktree") {
		if dirtyCount > 0 {
			return false, fmt.Errorf("'%s' dalı başka bir worktree'de açık ve bu çalışma alanında %d kaydedilmemiş dosya var; önce commit veya stash yapın", defBranch, dirtyCount)
		}
		if _, _, dErr := runCmd(ctx, repoPath, "git", "switch", "--detach", defBranch); dErr == nil {
			return true, nil
		}
		if outD, _, dErr2 := runCmd(ctx, repoPath, "git", "checkout", "--detach", defBranch); dErr2 == nil {
			return true, nil
		} else {
			return false, fmt.Errorf("'%s' başka bir worktree'de açık ve detached HEAD'e geçilemedi: %s", defBranch, strings.TrimSpace(outD))
		}
	}
	if outCo, _, coErr := runCmd(ctx, repoPath, "git", "checkout", defBranch); coErr == nil {
		return false, nil
	} else {
		return false, fmt.Errorf("%s omurgasına otomatik geçilemedi (kaydedilmemiş değişiklikleriniz çakışıyor olabilir): %s", defBranch, combined+" "+strings.TrimSpace(outCo))
	}
}

// GetDiffStat returns summary statistics of uncommitted or staged changes.
func (m *Manager) GetDiffStat() (model.DiffStat, error) {
	if live, ok := m.activeLiveRepo(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		out, _, err := runCmd(ctx, live.path, "git", "diff", "--cached", "--stat")
		if err != nil || strings.TrimSpace(out) == "" {
			out, _, _ = runCmd(ctx, live.path, "git", "diff", "--stat", "HEAD")
			if strings.TrimSpace(out) == "" {
				out, _, _ = runCmd(ctx, live.path, "git", "diff", "--stat")
			}
		}
		return ParseDiffStat(out), nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	return m.getDiffStatSimLocked(), nil
}

// errBranchGone: işlem sırasında dal artık depoda yok. Genelde çift tıklama/eski ekran sonucudur (ilk istek dalı zaten birleştirip sildi):
// zararsızdır, günlükte hata değil bilgi olarak tutulur (Hata Radarı kartı çıkarmaz).
var errBranchGone = errors.New("dal artık depoda yok")

// errMergePolicyBlocked: koruma kuralı (bitmemiş zorunlu CI...) birleştirmeyi şimdilik engelledi. Hiçbir şey değişmedi ve çıkış yolu var
// ("CI bitince merge et"): günlükte hata değil bilgi olarak tutulur, Hata Radarı'nda kart çıkarmaz.
var errMergePolicyBlocked = errors.New("koruma kuralı engelliyor")

// isPolicyBlockedMergeError: `gh pr merge` çıktısı "dal koruma kuralı birleştirmeyi engelliyor" reddi mi (bitmemiş zorunlu CI, eksik
// onay...)? Ham metin `--auto` / `--admin` önerir; GitArc'ta doğru yol "CI Bitince Merge Et"tir, `--admin` hiçbir yerde kullanılmaz.
func isPolicyBlockedMergeError(out string) bool {
	return strings.Contains(strings.ToLower(out), "base branch policy prohibits the merge")
}

// isNotCleanlyMergeableError: `gh pr merge` "birleştirme commit'i temiz oluşturulamıyor" (GitHub çakışma görüyor) reddi mi?
func isNotCleanlyMergeableError(out string) bool {
	o := strings.ToLower(out)
	return strings.Contains(o, "is not mergeable") || strings.Contains(o, "cannot be cleanly created")
}

// isBehindMergeError: `gh pr merge` çıktısı "dal ana dala göre güncel değil" reddi mi? (Ham GitHub/CLI metni kullanıcıya sızdırılmaz.)
func isBehindMergeError(out string) bool {
	o := strings.ToLower(out)
	return strings.Contains(o, "not up to date with the base branch") || strings.Contains(o, "head branch is not up to date")
}

// prBaseArgs: `gh pr create`'e GitArc'ın omurgasını açıkça taban olarak verir. Vermezse gh GitHub'ın varsayılanını kullanır; GitArc'ın
// "kaç commit önde" hesabı başka bir omurgaya göre yapılmışsa ikisi ayrışır ("No commits between ..." hatası). Omurga uzakta yoksa
// (yalnızca yerel seçim) eski davranış: taban verilmez.
func prBaseArgs(ctx context.Context, repoPath, base string) []string {
	return prBaseArgsFor(ctx, repoPath, pushRemoteFor(ctx, repoPath, ""), base)
}

func prBaseArgsFor(ctx context.Context, repoPath, remote, base string) []string {
	if base == "" {
		return nil
	}
	if remote == "" {
		remote = "origin"
	}
	if _, _, err := runCmd(ctx, repoPath, "git", "show-ref", "--verify", "--quiet", "refs/remotes/"+remote+"/"+base); err != nil {
		return nil
	}
	return []string{"--base", base}
}
