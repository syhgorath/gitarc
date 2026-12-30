package gitengine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// git_ops.go: internal/gitengine genelinde tekrar eden 4 çekirdek alt işlemin tek merkezi:
//   1. openTempWorktree       — izole geçici git worktree açma ve temizleme
//   2. advanceLocalBranchSafe — aktif HEAD ve bağlı git worktree duyarlı yerel dal ilerletme
//   3. createGitHubPR         — tek kapıdan (`runGH`) GitHub Pull Request oluşturma
//   4. classifyCheckStatus    — GitHub statusCheckRollup / CheckRun / StatusContext tek sınıflandırıcı

// openTempWorktree: belirtilen ref'ten (newBranch boşsa --detach, doluysa -b <newBranch>) geçici bir
// izole git worktree açar ve işi bitince kaldıracak temizleyici fonksiyonu döner.
func openTempWorktree(ctx context.Context, repoPath, prefix, ref, newBranch string) (wtDir string, cleanup func(), err error) {
	wtDir, err = os.MkdirTemp("", prefix)
	if err != nil {
		return "", nil, fmt.Errorf("izole worktree dizini oluşturulamadı: %w", err)
	}
	var args []string
	if newBranch != "" {
		args = []string{"worktree", "add", "-b", newBranch, wtDir, ref}
	} else {
		args = []string{"worktree", "add", "--detach", wtDir, ref}
	}
	if _, errOut, _, werr := runCmdStdout(ctx, repoPath, "git", args...); werr != nil {
		_ = os.RemoveAll(wtDir)
		return "", nil, fmt.Errorf("izole worktree açılamadı: %s", strings.TrimSpace(errOut))
	}
	cleanup = func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_, _, _, _ = runCmdStdout(cleanCtx, repoPath, "git", "worktree", "remove", "--force", wtDir)
		_ = os.RemoveAll(wtDir)
	}
	return wtDir, cleanup, nil
}

type localBranchAdvanceResult struct {
	Updated bool
	Note    string
}

// advanceLocalBranchSafe: yerel dalı yeni commit SHA'sına güvenli ve ileri-sarmalı olarak taşır.
// - Ana çalışma dizininde açıksa (HEAD): teamMode veya kirli ağaçta dokunmaz; temizse `merge --ff-only`.
// - Başka bir bağlı `git worktree` klasöründe açıksa: `git branch -f` reddedileceği için o klasöre bakar;
//   teamMode veya kirli ağaçta dokunmaz; temizse o worktree'de `merge --ff-only`.
// - Hiçbir worktree'de açık değilse: `git branch -f <branch> <newSHA>`.
func advanceLocalBranchSafe(ctx context.Context, repoPath, branch, newSHA string, teamMode bool) (localBranchAdvanceResult, error) {
	curOut, _, _, _ := runCmdStdout(ctx, repoPath, "git", "branch", "--show-current")
	if strings.TrimSpace(curOut) == branch {
		if teamMode {
			return localBranchAdvanceResult{Updated: false, Note: " (Team Server modunda aktif yerel HEAD değiştirilmedi)"}, nil
		}
		statusOut, _, _, _ := runCmdStdout(ctx, repoPath, "git", "status", "--porcelain")
		if strings.TrimSpace(statusOut) != "" {
			return localBranchAdvanceResult{Updated: false, Note: " (aktif dalda kaydedilmemiş değişiklik var, yerel dal ilerletilmedi)"}, nil
		}
		if _, errOut, _, err := runCmdStdout(ctx, repoPath, "git", "merge", "--ff-only", newSHA); err != nil {
			return localBranchAdvanceResult{}, fmt.Errorf("aktif dal güncellenemedi: %s", strings.TrimSpace(errOut))
		}
		return localBranchAdvanceResult{Updated: true}, nil
	}

	if wtMap := worktreeBranches(ctx, repoPath); wtMap != nil {
		if wtPath, inOther := wtMap[branch]; inOther && wtPath != "" {
			if teamMode {
				return localBranchAdvanceResult{Updated: false, Note: " (Team Server modunda bağlı worktree değiştirilmedi)"}, nil
			}
			statusOut, _, _, _ := runCmdStdout(ctx, wtPath, "git", "status", "--porcelain")
			if strings.TrimSpace(statusOut) != "" {
				return localBranchAdvanceResult{Updated: false, Note: " (dal başka bir worktree'de kirli olduğu için yerel dal ilerletilmedi)"}, nil
			}
			if _, errOut, _, err := runCmdStdout(ctx, wtPath, "git", "merge", "--ff-only", newSHA); err != nil {
				return localBranchAdvanceResult{}, fmt.Errorf("bağlı worktree (%s) güncellenemedi: %s", wtPath, strings.TrimSpace(errOut))
			}
			return localBranchAdvanceResult{Updated: true}, nil
		}
	}

	if _, errOut, _, err := runCmdStdout(ctx, repoPath, "git", "branch", "-f", branch, newSHA); err != nil {
		return localBranchAdvanceResult{}, fmt.Errorf("yerel dal güncellenemedi: %s", strings.TrimSpace(errOut))
	}
	return localBranchAdvanceResult{Updated: true}, nil
}

type createPRParams struct {
	WorkDir       string
	Remote        string
	HeadBranch    string
	BaseBranch    string
	Title         string
	Body          string
	IgnoreExists  bool
	FriendlyError bool
}

// createGitHubPR: tüm GitHub PR oluşturma çağrılarının tek merkezi (`runGH` üzerinden).
func createGitHubPR(ctx context.Context, repoPath string, p createPRParams) (string, error) {
	workDir := p.WorkDir
	if workDir == "" {
		workDir = repoPath
	}
	args := append([]string{"pr", "create", "--head", p.HeadBranch, "--title", p.Title, "--body", p.Body}, prBaseArgsFor(ctx, repoPath, p.Remote, p.BaseBranch)...)
	out, _, err := runGH(ctx, workDir, p.Remote, args...)
	if err != nil {
		if p.IgnoreExists && strings.Contains(strings.ToLower(out), "already exists") {
			return "", nil
		}
		if p.FriendlyError {
			targetRepo, _ := ghRepoFor(ctx, repoPath, p.Remote)
			return "", fmt.Errorf("%s", friendlyPRCreateError(out, p.HeadBranch, p.BaseBranch, targetRepo, targetRepo))
		}
		return "", fmt.Errorf("%s", strings.TrimSpace(out))
	}
	return strings.TrimSpace(out), nil
}

// classifyCheckStatus: GitHub CheckRun / StatusContext alanlarını tek kuralda normalize eder.
// Dönen normalized değerleri: SUCCESS | FAILURE | CANCELLED | PENDING | SKIPPED | UNKNOWN.
func classifyCheckStatus(status, state, conclusion string) (normalized, resolvedConclusion string) {
	conc := strings.ToUpper(strings.TrimSpace(conclusion))
	st := strings.ToUpper(strings.TrimSpace(status))
	ctxSt := strings.ToUpper(strings.TrimSpace(state))
	if conc == "" && ctxSt != "" {
		conc = ctxSt
	}
	resolvedConclusion = conc
	switch conc {
	case "SUCCESS":
		normalized = "SUCCESS"
	case "FAILURE", "TIMED_OUT", "ERROR", "STARTUP_FAILURE", "ACTION_REQUIRED":
		normalized = "FAILURE"
	case "CANCELLED":
		normalized = "CANCELLED"
	case "PENDING", "EXPECTED":
		normalized = "PENDING"
	case "SKIPPED", "NEUTRAL":
		normalized = "SKIPPED"
	case "":
		if st != "" && st != "COMPLETED" {
			normalized = "PENDING"
		} else {
			normalized = "UNKNOWN"
		}
	default:
		normalized = "UNKNOWN"
	}
	return normalized, resolvedConclusion
}

// findGoModDirs: depo kökünde ve en fazla 2 seviye alt klasörlerde (örn. go/go.mod, services/api/go.mod)
// bulunan Go modül dizinlerini deterministik sırada döndürür (kök varsa ilk sırada; en çok 16 dizin).
func findGoModDirs(root string) []string {
	const maxDirs = 16
	isFile := func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	}
	shouldSkip := func(name string) bool {
		if strings.HasPrefix(name, ".") {
			return true
		}
		switch name {
		case "node_modules", "vendor", "dist", "target", "build", "testdata":
			return true
		}
		return false
	}

	var out []string
	if isFile(filepath.Join(root, "go.mod")) {
		out = append(out, root)
	}

	var subDirs []string
	level1, err := os.ReadDir(root)
	if err != nil {
		return out
	}
	for _, e1 := range level1 {
		if !e1.IsDir() || shouldSkip(e1.Name()) {
			continue
		}
		d1 := filepath.Join(root, e1.Name())
		if isFile(filepath.Join(d1, "go.mod")) {
			subDirs = append(subDirs, d1)
			continue
		}
		level2, err2 := os.ReadDir(d1)
		if err2 != nil {
			continue
		}
		for _, e2 := range level2 {
			if !e2.IsDir() || shouldSkip(e2.Name()) {
				continue
			}
			d2 := filepath.Join(d1, e2.Name())
			if isFile(filepath.Join(d2, "go.mod")) {
				subDirs = append(subDirs, d2)
			}
		}
	}
	sort.Strings(subDirs)
	for _, d := range subDirs {
		if len(out) >= maxDirs {
			break
		}
		out = append(out, d)
	}
	return out
}
