package gitengine

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"gitarc/internal/model"
)

var (
	reGitVersion = regexp.MustCompile(`git version (\d+)\.(\d+)`)

	cachedGitVerOnce  sync.Once
	cachedGitVerMajor int
	cachedGitVerMinor int
	cachedGitVerOK    bool
)

// parseGitVersion parses `git --version` output (e.g. "git version 2.45.2" or "git version 2.39.3 (Apple Git-146)").
func parseGitVersion(out string) (major, minor int, ok bool) {
	m := reGitVersion.FindStringSubmatch(out)
	if len(m) < 3 {
		return 0, 0, false
	}
	maj, err1 := strconv.Atoi(m[1])
	min, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return maj, min, true
}

func detectGitVersion(ctx context.Context) (int, int, bool) {
	cachedGitVerOnce.Do(func() {
		out, _, err := runCmd(ctx, ".", "git", "--version")
		if err == nil {
			cachedGitVerMajor, cachedGitVerMinor, cachedGitVerOK = parseGitVersion(out)
		}
	})
	return cachedGitVerMajor, cachedGitVerMinor, cachedGitVerOK
}

func ghInstallCmd(goos string) string {
	switch goos {
	case "darwin":
		return "brew install gh && gh auth login"
	case "windows":
		return "winget install GitHub.cli && gh auth login"
	default:
		return "sudo apt install gh && gh auth login"
	}
}

func gitUpgradeCmd(goos string) string {
	switch goos {
	case "darwin":
		return "brew install git"
	case "windows":
		return "winget install Git.Git"
	default:
		return "sudo apt update && sudo apt install git"
	}
}

func isGHAuthError(msg string) bool {
	low := strings.ToLower(msg)
	return strings.Contains(low, "gh auth login") ||
		strings.Contains(low, "not logged into") ||
		strings.Contains(low, "to get started with github cli") ||
		strings.Contains(low, "authentication failed") ||
		strings.Contains(low, "http 401")
}

// buildPrereqDiagnostics: saf ön-koşul denetimi (unit-test edilebilir).
// Eksik `gh`, oturumu kapalı `gh`, veya eski `git < 2.38` durumlarında Radar'a net kurulum/giriş komutuyla kart ekler.
func buildPrereqDiagnostics(gitMajor, gitMinor int, gitOK, ghInstalled bool, syncSteps []model.SyncStep, goos string) []model.DiagnosticItem {
	var out []model.DiagnosticItem
	if gitOK && (gitMajor < 2 || (gitMajor == 2 && gitMinor < 38)) {
		out = append(out, model.DiagnosticItem{
			ID:         "prereq-git-version",
			Severity:   "warning",
			Kind:       "prereq",
			Title:      fmt.Sprintf("Git 2.38+ önerilir (mevcut: %d.%d)", gitMajor, gitMinor),
			Detail:     "Çakışma önizlemesi ve Merge Kuyruğu (git merge-tree --write-tree) için Git 2.38 veya üstü gerekir.",
			ActionHint: gitUpgradeCmd(goos),
		})
	}
	if !ghInstalled {
		out = append(out, model.DiagnosticItem{
			ID:         "prereq-gh-missing",
			Severity:   "warning",
			Kind:       "prereq",
			Title:      "GitHub CLI (gh) kurulu değil",
			Detail:     "PR listesi, CI durumu, Dal Koruması ve tek tıkla Merge için GitHub CLI (gh) gerekir. Yerel Git özellikleri çalışmaya devam eder.",
			ActionHint: ghInstallCmd(goos),
		})
		return out
	}
	for _, st := range syncSteps {
		if (st.State == "failed" || st.State == "unknown") && isGHAuthError(st.Detail) {
			out = append(out, model.DiagnosticItem{
				ID:         "prereq-gh-auth",
				Severity:   "warning",
				Kind:       "prereq",
				Title:      "GitHub CLI (gh) oturumu açık değil",
				Detail:     "GitHub PR, CI ve Dal Koruması verilerini okumak için terminalde oturum açın.",
				ActionHint: "gh auth login",
			})
			break
		}
	}
	return out
}

func envPrereqDiagnostics(ctx context.Context, syncSteps []model.SyncStep) []model.DiagnosticItem {
	maj, min, ok := detectGitVersion(ctx)
	_, ghErr := exec.LookPath("gh")
	return buildPrereqDiagnostics(maj, min, ok, ghErr == nil, syncSteps, runtime.GOOS)
}
