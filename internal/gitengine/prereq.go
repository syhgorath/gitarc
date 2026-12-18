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
	if !gitOK {
		out = append(out, model.DiagnosticItem{
			ID:         "prereq-git-missing",
			Severity:   "critical",
			Kind:       "prereq",
			Title:      "Git bulunamadı (PATH içinde git yok)",
			Detail:     "GitArc yerel depo işlemleri için Git 2.38+ gerektirir. Git kuruluysa uygulamayı yeniden başlatın; kurulu değilse aşağıdaki komutla kurabilirsiniz.",
			ActionHint: gitUpgradeCmd(goos),
		})
	} else if gitMajor < 2 || (gitMajor == 2 && gitMinor < 38) {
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
			Severity:   "info",
			Kind:       "prereq",
			Title:      "GitHub CLI (gh) kurulu değil — isteğe bağlı ama önerilir",
			Detail:     "Zorunlu değildir: yerel Git özellikleri (dal, commit, push, diff, stash, çakışma çözümü) gh olmadan da çalışır. GitHub PR, CI takibi, Merge Kuyruğu ve Dal Koruması için gh kurmanız deneyimi çok güçlendirir.",
			ActionHint: ghInstallCmd(goos),
		})
		return out
	}
	for _, st := range syncSteps {
		if (st.State == "failed" || st.State == "unknown") && isGHAuthError(st.Detail) {
			out = append(out, model.DiagnosticItem{
				ID:         "prereq-gh-auth",
				Severity:   "info",
				Kind:       "prereq",
				Title:      "GitHub CLI (gh) oturumu açık değil — isteğe bağlı",
				Detail:     "Yerel Git özellikleri çalışmaya devam eder; GitHub PR, CI ve Dal Koruması verilerini görmek için terminalde bir kez oturum açmanız yeterlidir.",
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
