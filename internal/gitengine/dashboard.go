package gitengine

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gitarc/internal/model"
)

const (
	dashboardLocalTimeout = 3 * time.Second
	dashboardMaxWorkers   = 6
)

// DashboardOverview: tüm kayıtlı projelerin yerel Git özetini (hızlı, ağ çağrısız) ve önbellekteki GitHub verisini
// tek bir anlık görüntüde toplar. Aktif çalışma ağacına, HEAD'e ve parabolik tuvale dokunmaz.
func (m *Manager) DashboardOverview() (model.DashboardSnapshot, error) {
	now := time.Now().Format(time.RFC3339)
	if m.NoProject() {
		return model.DashboardSnapshot{
			GeneratedAt: now,
			Operations:  []model.DashboardOperation{},
			Repos:       []model.DashboardRepoCard{},
		}, nil
	}

	m.mu.RLock()
	activeID := m.activeRepoID
	repos := append([]repoEntry(nil), m.liveRepos...)
	m.mu.RUnlock()

	if len(repos) == 0 {
		return m.dashboardOverviewSim(now, activeID), nil
	}

	cards := make([]model.DashboardRepoCard, len(repos))
	sem := make(chan struct{}, dashboardMaxWorkers)
	var wg sync.WaitGroup
	for i, lr := range repos {
		wg.Add(1)
		go func(idx int, entry repoEntry) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ctx, cancel := context.WithTimeout(context.Background(), dashboardLocalTimeout)
			defer cancel()
			cards[idx] = m.collectDashboardRepoCard(ctx, entry, activeID)
		}(i, lr)
	}
	wg.Wait()

	// Etkin proje üstte, ardından en çok dikkat gerektirenler (danger > running > warn > healthy), sonra ada göre.
	healthRank := map[string]int{"danger": 0, "running": 1, "warn": 2, "healthy": 3}
	sort.SliceStable(cards, func(i, j int) bool {
		if cards[i].Active != cards[j].Active {
			return cards[i].Active
		}
		ri, rj := healthRank[cards[i].Health], healthRank[cards[j].Health]
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(cards[i].Name) < strings.ToLower(cards[j].Name)
	})

	return assembleDashboardSnapshot(now, activeID, cards), nil
}

// RefreshDashboardRepo: tek bir projenin GitHub önbelleğini etkin projeyi DEĞİŞTİRMEDEN tazeler ve güncel dashboard özetini döner.
func (m *Manager) RefreshDashboardRepo(repoID string) (model.DashboardSnapshot, error) {
	if m.NoProject() {
		return m.DashboardOverview()
	}
	m.mu.RLock()
	activeID := m.activeRepoID
	targetID := strings.TrimSpace(repoID)
	if targetID == "" {
		targetID = activeID
	}
	var target *repoEntry
	for i := range m.liveRepos {
		if m.liveRepos[i].id == targetID {
			e := m.liveRepos[i]
			target = &e
			break
		}
	}
	hasLive := len(m.liveRepos) > 0
	m.mu.RUnlock()

	if !hasLive || strings.HasPrefix(targetID, "sim-") {
		return m.DashboardOverview()
	}
	if target == nil {
		return model.DashboardSnapshot{}, fmt.Errorf("proje bulunamadı: %s", targetID)
	}
	InvalidateGHCache(target.path)
	if _, err := CollectLiveRepo(target.id, target.name, target.path, nil); err != nil {
		return model.DashboardSnapshot{}, err
	}
	return m.DashboardOverview()
}

func (m *Manager) collectDashboardRepoCard(ctx context.Context, entry repoEntry, activeID string) model.DashboardRepoCard {
	card := model.DashboardRepoCard{
		ID:              entry.id,
		Name:            entry.name,
		Path:            entry.path,
		Mode:            "live",
		Active:          entry.id == activeID,
		DefaultBranch:   "main",
		ProtectionState: "unknown",
		Health:          "healthy",
	}

	if fi, err := os.Stat(entry.path); err != nil || !fi.IsDir() {
		card.Error = "depo klasörü bulunamadı"
		card.Health = "danger"
		return card
	}

	if def := detectDefaultBranch(ctx, entry.path); def != "" {
		card.DefaultBranch = def
	}
	if out, _, err := runCmd(ctx, entry.path, "git", "branch", "--show-current"); err == nil {
		card.CurrentBranch = strings.TrimSpace(out)
	}
	if out, _, err := runCmd(ctx, entry.path, "git", "status", "--porcelain"); err == nil {
		card.DirtyCount = len(parsePorcelainFiles(out))
	}
	baseRef := card.DefaultBranch
	if baseRef != "" {
		if out, _, err := runCmd(ctx, entry.path, "git", "rev-list", "--left-right", "--count", baseRef+"...origin/"+baseRef); err == nil {
			fields := strings.Fields(strings.TrimSpace(out))
			if len(fields) == 2 {
				card.Ahead, _ = strconv.Atoi(fields[0])
				card.Behind, _ = strconv.Atoi(fields[1])
			}
		}
	}
	if out, _, err := runCmd(ctx, entry.path, "git", "for-each-ref", "--format=%(refname:short)", "refs/heads"); err == nil {
		cnt := 0
		for _, line := range strings.Split(out, "\n") {
			if strings.TrimSpace(line) != "" {
				cnt++
			}
		}
		card.LocalBranchCount = cnt
	}
	if out, _, err := runCmd(ctx, entry.path, "git", "rev-list", "--count", "--since=7.days.ago", "HEAD"); err == nil {
		card.Commits7d, _ = strconv.Atoi(strings.TrimSpace(out))
	}
	card.StashCount = len(stashEntries(ctx, entry.path))

	// Önbellekteki GitHub verisi (ağ çağrısı YAPILMAZ).
	type namedPR struct {
		branch string
		pr     model.PRStatus
	}
	st := bgFor(entry.path)
	st.mu.Lock()
	haveGH := st.haveData
	openPRs := make([]namedPR, 0, len(st.data.openPRs))
	for br, pr := range st.data.openPRs {
		openPRs = append(openPRs, namedPR{branch: br, pr: pr})
	}
	mainCI := st.data.mainCI
	protState := st.data.protectionState
	latestRel := st.data.latestRelease
	st.mu.Unlock()

	card.GitHubLoaded = haveGH
	if protState != "" {
		card.ProtectionState = protState
	}
	if mainCI != nil {
		card.MainCIState = strings.ToUpper(strings.TrimSpace(mainCI.State))
		card.MainCIWorkflow = mainCI.Workflow
		card.MainCIURL = mainCI.URL
	}
	if latestRel != nil {
		card.LatestReleaseTag = latestRel.Tag
		card.LatestReleaseState = latestRel.State
	}
	if haveGH && len(openPRs) > 0 {
		sort.Slice(openPRs, func(i, j int) bool {
			if openPRs[i].pr.Number != openPRs[j].pr.Number {
				return openPRs[i].pr.Number < openPRs[j].pr.Number
			}
			return openPRs[i].branch < openPRs[j].branch
		})
		card.OpenPRs = make([]model.DashboardPRBrief, 0, len(openPRs))
		for _, item := range openPRs {
			pr := item.pr
			ciState := ""
			if pr.CI != nil {
				ciState = strings.ToUpper(strings.TrimSpace(pr.CI.State))
			}
			mergeable := strings.ToUpper(strings.TrimSpace(pr.Mergeable))
			hasConflict := mergeable == "CONFLICTING"
			brief := model.DashboardPRBrief{
				RepoID:      entry.id,
				RepoName:    entry.name,
				Number:      pr.Number,
				Branch:      item.branch,
				Title:       pr.Title,
				URL:         pr.URL,
				CIState:     ciState,
				ReviewState: strings.ToUpper(strings.TrimSpace(pr.ReviewState)),
				Mergeable:   mergeable,
				HasConflict: hasConflict,
			}
			card.OpenPRs = append(card.OpenPRs, brief)
			card.OpenPRCount++
			switch {
			case hasConflict:
				card.ConflictPRCount++
			case ciState == "FAILURE" || ciState == "CANCELLED":
				card.FailedPRCount++
			case ciState == "RUNNING" || ciState == "PENDING":
				card.PendingPRCount++
			case ciState == "SUCCESS" && brief.ReviewState != "CHANGES_REQUESTED" && brief.ReviewState != "REVIEW_REQUIRED":
				card.ReadyPRCount++
			}
		}
	}

	card.QueueRun = m.queueRunBrief(entry.path, entry.path, true)
	if lastRun, _ := m.queueRunStateFor(entry.path, entry.path, true); lastRun != nil {
		card.LastQueueStatus = lastRun.Status
		card.LastQueueStopReason = lastRun.StopReason
	}
	card.PendingProposal = proposalFileSig(entry.path) != ""
	card.Health = computeDashboardHealth(card)
	return card
}

func (m *Manager) dashboardOverviewSim(now, activeID string) model.DashboardSnapshot {
	snap, err := m.Snapshot()
	if err != nil {
		return model.DashboardSnapshot{
			GeneratedAt:  now,
			ActiveRepoID: activeID,
			Operations:   []model.DashboardOperation{},
			Repos:        []model.DashboardRepoCard{},
		}
	}
	r := snap.Repo
	card := model.DashboardRepoCard{
		ID:               r.ID,
		Name:             r.Name,
		Path:             r.Path,
		Mode:             "simulation",
		Active:           true,
		DefaultBranch:    r.DefaultBranch,
		CurrentBranch:    r.CurrentBranch,
		Ahead:            r.Ahead,
		Behind:           r.Behind,
		DirtyCount:       r.DirtyCount,
		StashCount:       len(r.Stashes),
		Commits7d:        len(snap.Nodes),
		GitHubLoaded:     true,
		ProtectionState:  r.ProtectionState,
		QueueRun:         r.QueueRun,
		PendingProposal:  snap.PendingProposal != nil,
		Health:           "healthy",
	}
	if card.ProtectionState == "" {
		card.ProtectionState = "unknown"
	}
	if r.MainCI != nil {
		card.MainCIState = strings.ToUpper(strings.TrimSpace(r.MainCI.State))
		card.MainCIWorkflow = r.MainCI.Workflow
		card.MainCIURL = r.MainCI.URL
	}
	if r.LatestRelease != nil {
		card.LatestReleaseTag = r.LatestRelease.Tag
		card.LatestReleaseState = r.LatestRelease.State
	}
	for _, b := range snap.Branches {
		if b.HasLocal && !strings.HasPrefix(b.ID, "gh-merged-") && b.ID != "local-wip-working-tree" && b.ID != "local-spine-unpushed" {
			card.LocalBranchCount++
		}
		if b.State != "open" || b.PR == nil || b.PR.Number <= 0 || b.PR.ReviewState == "MERGED" {
			continue
		}
		ciState := ""
		if b.PR.CI != nil {
			ciState = strings.ToUpper(strings.TrimSpace(b.PR.CI.State))
		}
		hasConf := b.Conflict != nil && b.Conflict.HasConflict && !b.Conflict.Resolved
		mergeable := "MERGEABLE"
		if hasConf {
			mergeable = "CONFLICTING"
		}
		brief := model.DashboardPRBrief{
			RepoID:      r.ID,
			RepoName:    r.Name,
			Number:      b.PR.Number,
			Branch:      b.Name,
			Title:       b.PR.Title,
			URL:         b.PR.URL,
			CIState:     ciState,
			ReviewState: strings.ToUpper(strings.TrimSpace(b.PR.ReviewState)),
			Mergeable:   mergeable,
			HasConflict: hasConf,
		}
		card.OpenPRs = append(card.OpenPRs, brief)
		card.OpenPRCount++
		switch {
		case hasConf:
			card.ConflictPRCount++
		case ciState == "FAILURE" || ciState == "CANCELLED":
			card.FailedPRCount++
		case ciState == "RUNNING" || ciState == "PENDING":
			card.PendingPRCount++
		case ciState == "SUCCESS" && brief.ReviewState != "CHANGES_REQUESTED" && brief.ReviewState != "REVIEW_REQUIRED":
			card.ReadyPRCount++
		}
	}
	sort.Slice(card.OpenPRs, func(i, j int) bool { return card.OpenPRs[i].Number < card.OpenPRs[j].Number })
	card.Health = computeDashboardHealth(card)
	return assembleDashboardSnapshot(now, activeID, []model.DashboardRepoCard{card})
}

func computeDashboardHealth(c model.DashboardRepoCard) string {
	switch {
	case c.Error != "" || c.MainCIState == "FAILURE" || c.FailedPRCount > 0 || c.ConflictPRCount > 0:
		return "danger"
	case c.QueueRun != nil || c.PendingPRCount > 0 || c.MainCIState == "RUNNING":
		return "running"
	case c.DirtyCount > 0 || c.Ahead > 0 || c.PendingProposal ||
		c.LastQueueStatus == "blocked" || c.LastQueueStatus == "timeout" || c.LastQueueStatus == "interrupted":
		return "warn"
	default:
		return "healthy"
	}
}

func assembleDashboardSnapshot(now, activeID string, cards []model.DashboardRepoCard) model.DashboardSnapshot {
	summary := model.DashboardSummary{TotalRepos: len(cards)}
	ops := []model.DashboardOperation{}
	for _, c := range cards {
		if c.Health == "healthy" {
			summary.HealthyRepos++
		} else if c.Health == "danger" || c.Health == "warn" {
			summary.AttentionRepos++
		}
		summary.TotalOpenPRs += c.OpenPRCount
		summary.ReadyPRs += c.ReadyPRCount
		summary.PendingCIPRs += c.PendingPRCount
		summary.FailedCIPRs += c.FailedPRCount
		summary.ConflictingPRs += c.ConflictPRCount
		summary.TotalDirtyFiles += c.DirtyCount
		summary.Commits7d += c.Commits7d
		if c.DirtyCount > 0 {
			summary.DirtyRepos++
		}
		if c.Ahead > 0 {
			summary.UnpushedRepos++
		}
		if c.PendingProposal {
			summary.PendingProposals++
		}
		if c.QueueRun != nil {
			summary.ActiveQueues++
			ops = append(ops, model.DashboardOperation{
				Kind:     "queue_running",
				Severity: "info",
				RepoID:   c.ID,
				RepoName: c.Name,
				Title:    fmt.Sprintf("Kuyruk koşusu sürüyor (%d/%d PR)", c.QueueRun.Merged, c.QueueRun.Total),
				Detail:   c.QueueRun.Phase,
				Action:   "open_queue",
			})
		}
		if c.MainCIState == "FAILURE" {
			ops = append(ops, model.DashboardOperation{
				Kind:     "main_ci_failed",
				Severity: "danger",
				RepoID:   c.ID,
				RepoName: c.Name,
				Title:    fmt.Sprintf("%s CI başarısız", c.DefaultBranch),
				Detail:   c.MainCIWorkflow,
				Action:   "open_repo",
			})
		}
		if c.FailedPRCount > 0 {
			ops = append(ops, model.DashboardOperation{
				Kind:     "ci_failed",
				Severity: "danger",
				RepoID:   c.ID,
				RepoName: c.Name,
				Title:    fmt.Sprintf("%d PR'da CI kırmızı / iptal", c.FailedPRCount),
				Action:   "open_queue",
			})
		}
		if c.ConflictPRCount > 0 {
			ops = append(ops, model.DashboardOperation{
				Kind:     "conflict",
				Severity: "danger",
				RepoID:   c.ID,
				RepoName: c.Name,
				Title:    fmt.Sprintf("%d PR'da çakışma var", c.ConflictPRCount),
				Action:   "open_queue",
			})
		}
		if c.QueueRun == nil && (c.LastQueueStatus == "blocked" || c.LastQueueStatus == "timeout" || c.LastQueueStatus == "interrupted") {
			ops = append(ops, model.DashboardOperation{
				Kind:     "queue_stopped",
				Severity: "warn",
				RepoID:   c.ID,
				RepoName: c.Name,
				Title:    fmt.Sprintf("Son kuyruk koşusu durdu (%s)", c.LastQueueStatus),
				Detail:   c.LastQueueStopReason,
				Action:   "open_queue",
			})
		}
		if c.PendingProposal {
			ops = append(ops, model.DashboardOperation{
				Kind:     "proposal",
				Severity: "warn",
				RepoID:   c.ID,
				RepoName: c.Name,
				Title:    "Onay bekleyen AI commit önerisi",
				Action:   "open_repo",
			})
		}
		if c.DirtyCount > 0 {
			ops = append(ops, model.DashboardOperation{
				Kind:     "dirty",
				Severity: "warn",
				RepoID:   c.ID,
				RepoName: c.Name,
				Title:    fmt.Sprintf("%d kaydedilmemiş dosya", c.DirtyCount),
				Action:   "open_repo",
			})
		}
	}

	opRank := map[string]int{
		"queue_running":  0,
		"main_ci_failed": 1,
		"ci_failed":      2,
		"conflict":       3,
		"queue_stopped":  4,
		"proposal":       5,
		"dirty":          6,
	}
	sort.SliceStable(ops, func(i, j int) bool {
		return opRank[ops[i].Kind] < opRank[ops[j].Kind]
	})

	return model.DashboardSnapshot{
		GeneratedAt:  now,
		ActiveRepoID: activeID,
		Summary:      summary,
		Operations:   ops,
		Repos:        cards,
	}
}
