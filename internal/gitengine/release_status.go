package gitengine

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"

	"gitarc/internal/model"
)

// latestReleaseFor returns the cached latest tag release + CI status for repoPath (nil if none).
func latestReleaseFor(repoPath string) *model.ReleaseStatus {
	st := bgFor(repoPath)
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.data.latestRelease == nil {
		return nil
	}
	cp := *st.data.latestRelease
	if len(st.data.latestRelease.Checks) > 0 {
		cp.Checks = append([]model.CICheckStep(nil), st.data.latestRelease.Checks...)
	}
	if len(st.data.latestRelease.Assets) > 0 {
		cp.Assets = append([]string(nil), st.data.latestRelease.Assets...)
	}
	return &cp
}

type ghReleaseViewPayload struct {
	TagName string `json:"tagName"`
	IsDraft bool   `json:"isDraft"`
	URL     string `json:"url"`
	Assets  []struct {
		Name string `json:"name"`
	} `json:"assets"`
}

type ghTagRunPayload struct {
	WorkflowName string `json:"workflowName"`
	Status       string `json:"status"`
	Conclusion   string `json:"conclusion"`
	URL          string `json:"url"`
	UpdatedAt    string `json:"updatedAt"`
}

// fetchLatestReleaseStatus inspects the latest local v* tag's GitHub Release state (Draft/Published)
// and tag-triggered GitHub Actions workflows (e.g. Desktop Packages, Release Artifacts).
func fetchLatestReleaseStatus(ctx context.Context, repoPath, defaultBranch string) *model.ReleaseStatus {
	tagOut, _, err := runCmd(ctx, repoPath, "git", "tag", "-l", "v*", "--sort=-v:refname")
	if err != nil {
		return nil
	}
	var latestTag string
	for _, line := range strings.Split(tagOut, "\n") {
		if t := strings.TrimSpace(line); t != "" && reReleaseSemVer.MatchString(t) {
			latestTag = t
			break
		}
	}
	if latestTag == "" {
		return nil
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return nil
	}
	remoteName := pushRemoteFor(ctx, repoPath, defaultBranch)
	if _, err := ghRepoFor(ctx, repoPath, remoteName); err != nil {
		return nil
	}

	rel := &model.ReleaseStatus{Tag: latestTag}
	if out, _, rerr := runGH(ctx, repoPath, remoteName, "release", "view", latestTag, "--json", "tagName,isDraft,url,assets"); rerr == nil {
		var p ghReleaseViewPayload
		if json.Unmarshal([]byte(out), &p) == nil && p.TagName != "" {
			if p.IsDraft {
				rel.State = "DRAFT"
			} else {
				rel.State = "PUBLISHED"
			}
			if strings.HasPrefix(p.URL, "https://") {
				rel.URL = p.URL
			}
			for _, a := range p.Assets {
				if name := strings.TrimSpace(a.Name); name != "" {
					rel.Assets = append(rel.Assets, name)
				}
			}
		}
	}

	if out, _, werr := runGH(ctx, repoPath, remoteName, "run", "list", "--branch", latestTag, "--limit", "10", "--json", "workflowName,status,conclusion,url,updatedAt"); werr == nil {
		applyTagRunsToReleaseStatus(rel, out)
	}

	if rel.State == "" && len(rel.Checks) == 0 {
		return nil
	}
	return rel
}

// applyTagRunsToReleaseStatus parses `gh run list --branch <tag>` JSON and aggregates workflow statuses.
func applyTagRunsToReleaseStatus(rel *model.ReleaseStatus, rawJSON string) {
	var runs []ghTagRunPayload
	if json.Unmarshal([]byte(rawJSON), &runs) != nil || len(runs) == 0 {
		return
	}
	// Deduplicate by workflowName (latest run per workflow wins since gh run list returns newest first).
	seen := map[string]bool{}
	hasRunning := false
	hasFailed := false
	hasSuccess := false
	hasUnknown := false
	var failWorkflow, failURL string
	for _, r := range runs {
		name := strings.TrimSpace(r.WorkflowName)
		if name == "" {
			name = "Workflow"
		}
		if seen[name] {
			continue
		}
		seen[name] = true

		st := strings.ToLower(strings.TrimSpace(r.Status))
		conc := strings.ToLower(strings.TrimSpace(r.Conclusion))
		u := ""
		if strings.HasPrefix(r.URL, "https://") {
			u = r.URL
		}
		if rel.UpdatedAt == "" && r.UpdatedAt != "" {
			rel.UpdatedAt = r.UpdatedAt
		}
		rel.Checks = append(rel.Checks, model.CICheckStep{
			Name:       name,
			Workflow:   name,
			Status:     strings.ToUpper(st),
			Conclusion: strings.ToUpper(conc),
			DetailsURL: u,
		})

		switch {
		case st != "completed":
			hasRunning = true
		case conc == "failure" || conc == "cancelled" || conc == "timed_out" || conc == "startup_failure" || conc == "action_required":
			hasFailed = true
			if failWorkflow == "" {
				failWorkflow = name
				failURL = u
			}
		case conc == "success":
			hasSuccess = true
		case conc == "skipped" || conc == "neutral":
			// tek başına yeşil sayılmaz
		default:
			hasUnknown = true
		}
	}

	switch {
	case hasFailed:
		rel.CIState = "FAILURE"
		rel.Workflow = failWorkflow
		rel.FailedRun = failURL
	case hasRunning:
		rel.CIState = "RUNNING"
		rel.Workflow = rel.Checks[0].Name
	case hasSuccess && !hasUnknown:
		rel.CIState = "SUCCESS"
		rel.Workflow = rel.Checks[0].Name
	}
}

// releaseStatusDiag surfaces actionable Release pipeline issues (failed/cancelled tag workflow or stuck Draft) in Error Radar.
func releaseStatusDiag(rel *model.ReleaseStatus) *model.DiagnosticItem {
	if rel == nil || rel.Tag == "" {
		return nil
	}
	draftTag := ""
	if rel.State == "DRAFT" {
		draftTag = " (Taslak / Draft)"
	}
	if rel.CIState == "FAILURE" {
		wf := rel.Workflow
		if wf == "" {
			wf = "Release CI"
		}
		url := rel.FailedRun
		if url == "" {
			url = rel.URL
		}
		return &model.DiagnosticItem{
			ID:         "diag-release-ci-" + rel.Tag,
			Kind:       "release_ci_failure",
			Severity:   "critical",
			BranchName: rel.Tag,
			Title:      fmt.Sprintf("Release %s%s: %s başarısız/iptal", rel.Tag, draftTag, wf),
			Detail:     fmt.Sprintf("%s etiketindeki %s iş akışı tamamlanamadı. '↻ Yeniden Çalıştır' ile yalnızca başarısız işleri tekrar tetikleyebilir veya AI istemi kopyalayabilirsiniz.", rel.Tag, wf),
			ActionHint: "↻ Yeniden Çalıştır",
			URL:        url,
		}
	}
	if rel.State == "DRAFT" && rel.CIState == "RUNNING" {
		return &model.DiagnosticItem{
			ID:         "diag-release-running-" + rel.Tag,
			Kind:       "release_running",
			Severity:   "info",
			BranchName: rel.Tag,
			Title:      fmt.Sprintf("Release %s (Taslak) derleniyor…", rel.Tag),
			Detail:     fmt.Sprintf("%s paket iş akışları GitHub Actions'ta çalışıyor; tamamlanınca taslak otomatik yayına alınır.", rel.Tag),
			ActionHint: "🏷️ Release Stüdyosu",
			URL:        rel.URL,
		}
	}
	if rel.State == "DRAFT" {
		return &model.DiagnosticItem{
			ID:         "diag-release-draft-" + rel.Tag,
			Kind:       "release_draft",
			Severity:   "warning",
			BranchName: rel.Tag,
			Title:      fmt.Sprintf("Release %s hâlâ Taslak (Draft) durumunda", rel.Tag),
			Detail:     fmt.Sprintf("%s GitHub üzerinde henüz yayımlanmadı (Draft). Paket iş akışlarını kontrol edip Release Stüdyosu'ndan veya GitHub'dan yayımlayabilirsiniz.", rel.Tag),
			ActionHint: "🔗 Release'i Aç",
			URL:        rel.URL,
		}
	}
	return nil
}
