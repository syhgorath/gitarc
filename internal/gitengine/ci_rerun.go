package gitengine

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"gitarc/internal/model"
)

var (
	rePureDigits = regexp.MustCompile(`^[0-9]+$`)
	reRunURLID   = regexp.MustCompile(`/actions/runs/([0-9]+)`)
)

// extractActionsRunID extracts a strictly numeric GitHub Actions run ID from either a bare ID or a run/job URL.
func extractActionsRunID(raw string) string {
	s := strings.TrimSpace(raw)
	if rePureDigits.MatchString(s) {
		return s
	}
	if m := reRunURLID.FindStringSubmatch(s); len(m) == 2 {
		return m[1]
	}
	return ""
}

// RerunFailedCI re-triggers failed/cancelled jobs of a GitHub Actions workflow run (`gh run rerun <id> --failed`).
func (m *Manager) RerunFailedCI(runIDOrURL, branchID string) (model.CockpitSnapshot, error) {
	if m.NoProject() {
		return model.CockpitSnapshot{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if live, ok := m.activeLiveRepo(); ok {
		return m.rerunFailedCILive(live, runIDOrURL, branchID)
	}
	return m.rerunFailedCISim(runIDOrURL, branchID)
}

func (m *Manager) rerunFailedCILive(live *repoEntry, runIDOrURL, branchID string) (model.CockpitSnapshot, error) {
	runID := extractActionsRunID(runIDOrURL)
	if runID == "" {
		return model.CockpitSnapshot{}, fmt.Errorf("yeniden çalıştırılacak geçerli bir GitHub Actions koşu kimliği (run ID) bulunamadı")
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("gh CLI bulunamadı; GitHub Actions koşusu yeniden çalıştırılamaz")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	defBranch := detectDefaultBranch(ctx, live.path)
	remoteName := pushRemoteFor(ctx, live.path, defBranch)
	if _, err := ghRepoFor(ctx, live.path, remoteName); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("GitHub deposu doğrulanamadı: %w", err)
	}

	out, _, err := runGH(ctx, live.path, remoteName, "run", "rerun", runID, "--failed")
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		m.recordLog("error", "CI Yeniden Çalıştır", "run #"+runID, "Başarısız işler yeniden tetiklenemedi", msg)
		return model.CockpitSnapshot{}, fmt.Errorf("CI yeniden tetiklenemedi (run #%s): %s", runID, msg)
	}

	InvalidateGHCache(live.path)
	target := "run #" + runID
	if branchID != "" {
		target = branchID + " (" + target + ")"
	}
	m.recordLog("ok", "CI Yeniden Çalıştır", target, "Başarısız/iptal edilen işler GitHub Actions'ta yeniden kuyruğa alındı (--failed)", strings.TrimSpace(out))
	return m.Snapshot()
}

func (m *Manager) rerunFailedCISim(runIDOrURL, branchID string) (model.CockpitSnapshot, error) {
	m.mu.Lock()
	if branchID != "" {
		for i := range m.simRepo.branches {
			if m.simRepo.branches[i].ID == branchID && m.simRepo.branches[i].PR != nil && m.simRepo.branches[i].PR.CI != nil {
				m.simRepo.branches[i].PR.CI.State = "RUNNING"
				break
			}
		}
	} else if m.simRepo.repo.MainCI != nil {
		m.simRepo.repo.MainCI.State = "RUNNING"
	}
	m.mu.Unlock()
	target := extractActionsRunID(runIDOrURL)
	if target == "" {
		target = branchID
	}
	if target == "" {
		target = "main CI"
	}
	m.recordLog("ok", "CI Yeniden Çalıştır", target, "Demo: başarısız CI işleri yeniden kuyruğa alındı (RUNNING)", "")
	return m.Snapshot()
}
