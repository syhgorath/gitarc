package gitengine

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"gitarc/internal/model"
)

// AppVersion identifies the current GitArc release embedded at build time.
// Declared as var (not const) so release builds can stamp the exact tag via -ldflags -X.
var AppVersion = sourceBaselineVersion

const maxActiveBranches = 40

type cachedBranchEval struct {
	startResolved bool // omurga penceresinde olmayan bir merge-base için konum çözüldü mü
	startIdx      int
	baseOutside   bool
	mergeBaseSHA  string
	aheadMain     int
	behindMain    int
	changedFiles  []string
	conflict      *model.ConflictDetail
}

var (
	evalCacheMu sync.RWMutex
	evalCache   = map[string]cachedBranchEval{}
)

var (
	reMergeTreeConflict     = regexp.MustCompile(`CONFLICT\s*\([^)]+\):\s*Merge conflict in\s+(.+)$`)
	reMergeTreeModifyDelete = regexp.MustCompile(`CONFLICT\s*\([^)]+\):\s+(.+?)\s+(?:deleted in|renamed to|added in)\b`)
	reMergeTreeStageLine    = regexp.MustCompile(`^[0-7]{6}\s+[0-9a-f]{40,64}\s+[123]\t(.+)$`)
	reMergePRSubject        = regexp.MustCompile(`Merge pull request #(\d+) from [^/\s]+/([^\s]+)`)
	reMergeBranchSubj       = regexp.MustCompile(`Merge branch '([^']+)'`)
	reTrackAhead            = regexp.MustCompile(`ahead (\d+)`)
	reTrackBehind           = regexp.MustCompile(`behind (\d+)`)
)

// parseUpstreamTrack parses git %(upstream:track) values such as
// "[ahead 2, behind 1]", "[ahead 3]", "[behind 4]", or "[gone]".
func parseUpstreamTrack(track string) (ahead, behind int, gone bool) {
	if strings.Contains(track, "[gone]") {
		gone = true
	}
	if m := reTrackAhead.FindStringSubmatch(track); len(m) == 2 {
		ahead, _ = strconv.Atoi(m[1])
	}
	if m := reTrackBehind.FindStringSubmatch(track); len(m) == 2 {
		behind, _ = strconv.Atoi(m[1])
	}
	return ahead, behind, gone
}

// ParseMergeTreeOutput inspects the stdout/stderr of `git merge-tree --write-tree`
// and builds a ConflictDetail without touching the working directory.
func ParseMergeTreeOutput(exitCode int, output string) *model.ConflictDetail {
	if exitCode == 0 {
		return nil
	}
	var files []string
	seen := map[string]bool{}
	hasSpecial := false
	hasChangelog := false
	hasVersion := false
	hasComponentsLock := false
	hasLock := false

	for _, raw := range strings.Split(output, "\n") {
		var f string
		if m := reMergeTreeStageLine.FindStringSubmatch(strings.TrimSuffix(raw, "\r")); len(m) == 2 {
			f = strings.TrimSpace(m[1])
		} else {
			line := strings.TrimSpace(raw)
			if m := reMergeTreeConflict.FindStringSubmatch(line); len(m) == 2 {
				f = strings.TrimSpace(m[1])
			} else if m := reMergeTreeModifyDelete.FindStringSubmatch(line); len(m) == 2 {
				f = strings.TrimSpace(m[1])
			}
		}
		if f != "" {
			if !seen[f] {
				seen[f] = true
				files = append(files, f)
				low := strings.ToLower(filepath.Base(f))
				if strings.Contains(low, "changelog") {
					hasChangelog = true
					hasSpecial = true
				} else if low == "version" {
					hasVersion = true
					hasSpecial = true
				} else if low == "components.lock" {
					hasComponentsLock = true
					hasSpecial = true
				} else if strings.Contains(low, "lock") || strings.HasSuffix(low, ".sum") || low == "go.mod" {
					hasLock = true
					hasSpecial = true
				}
			}
		}
	}
	if len(files) == 0 && strings.Contains(output, "CONFLICT") {
		files = append(files, "(working-tree-free conflict detected)")
	}
	if len(files) == 0 {
		return nil
	}

	// Madde 4: Auto-Resolve "union" yalnız CHANGELOG.md için.
	// VERSION ve components.lock için otomatik çözüm önerme; insan onayı iste.
	strategy := "manual"
	if hasVersion || hasComponentsLock {
		strategy = "manual"
	} else if hasChangelog && !hasLock && len(files) == 1 {
		strategy = "union-changelog"
	} else if hasLock {
		strategy = "lock-tidy"
	}

	return &model.ConflictDetail{
		HasConflict:       true,
		Files:             files,
		IsChangelogOrLock: hasSpecial,
		Strategy:          strategy,
		PreviewUnified:    buildConflictPreview(files, output, strategy),
	}
}

// buildConflictPreview shows actual git merge-tree conflict details without placeholder strings (Madde 3).
func buildConflictPreview(files []string, rawOutput, strategy string) string {
	var hunks []string
	for _, raw := range strings.Split(rawOutput, "\n") {
		line := strings.TrimRight(raw, "\r\n")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "CONFLICT") || strings.HasPrefix(trimmed, "<<<<<<<") ||
			strings.HasPrefix(trimmed, "=======") || strings.HasPrefix(trimmed, ">>>>>>>") ||
			strings.HasPrefix(trimmed, "Auto-merging") {
			hunks = append(hunks, line)
		}
	}

	var b strings.Builder
	if len(hunks) > 0 {
		b.WriteString(strings.Join(hunks, "\n"))
	} else {
		b.WriteString(fmt.Sprintf("git merge-tree çakışan dosyalar (%d):\n", len(files)))
		for _, f := range files {
			b.WriteString(fmt.Sprintf("- %s (3-yollu çakışma)\n", f))
		}
	}

	switch strategy {
	case "union-changelog":
		b.WriteString("\n\n[Auto-Resolve Stratejisi: Union Merge]\nCHANGELOG girdileri alt alta güvenle birleştirilebilir.")
	case "lock-tidy":
		b.WriteString("\n\n[Auto-Resolve Stratejisi: Lock/Tidy]\nBağımlılık veya kilit bloğu birleştirilir ve bütünlük özeti yenilenir.")
	case "manual":
		b.WriteString("\n\n[Strateji: İnsan Onayı & Manuel / AI Çözüm]\nKaynak kod, VERSION veya components.lock çakışması; insan onayı gereklidir.")
	}
	return b.String()
}

// CollectLiveRepo inspects an actual local git repository (read-only) and optionally
// enriches open branches using `gh` CLI when available.
func CollectLiveRepo(repoID, repoName, repoPath string, repos []model.RepoOption) (model.CockpitSnapshot, error) {
	// Yavaş ağ işleri (git fetch, gh sorguları) arka planda çalışır ve burada yalnızca kısa süre
	// beklenir; bu bütçe yerel git komutları içindir.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if _, _, err := runCmd(ctx, repoPath, "git", "rev-parse", "--is-inside-work-tree"); err != nil {
		return model.CockpitSnapshot{}, fmt.Errorf("%s geçerli bir git deposu değil: %w", repoPath, err)
	}

	defaultBranch := detectDefaultBranch(ctx, repoPath)
	remoteName := ""
	if out, _, err := runCmd(ctx, repoPath, "git", "remote"); err == nil {
		lines := strings.Fields(out)
		if len(lines) > 0 {
			preferred := pushRemoteFor(ctx, repoPath, defaultBranch)
			hasPreferred, hasOrigin := false, false
			for _, r := range lines {
				if r == preferred {
					hasPreferred = true
				}
				if r == "origin" {
					hasOrigin = true
				}
			}
			switch {
			case hasPreferred:
				remoteName = preferred
			case hasOrigin:
				remoteName = "origin"
			default:
				remoteName = lines[0]
			}
		}
	}

	dirtyCount := 0
	var dirtyFiles []string
	if out, _, err := runCmd(ctx, repoPath, "git", "status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
		dirtyFiles = parsePorcelainFiles(out)
		dirtyCount = len(dirtyFiles)
	}

	ahead, behind := 0, 0
	baseRef := defaultBranch
	if remoteName != "" {
		remoteRef := remoteName + "/" + defaultBranch
		if _, _, err := runCmd(ctx, repoPath, "git", "show-ref", "--verify", "--quiet", "refs/remotes/"+remoteRef); err == nil {
			baseRef = remoteRef
		}
		if out, _, err := runCmd(ctx, repoPath, "git", "rev-list", "--left-right", "--count", remoteRef+"..."+defaultBranch); err == nil {
			fields := strings.Fields(out)
			if len(fields) == 2 {
				behind, _ = strconv.Atoi(fields[0])
				ahead, _ = strconv.Atoi(fields[1])
			}
		}
	}

	currentUser := ""
	if out, _, err := runCmd(ctx, repoPath, "git", "config", "user.name"); err == nil {
		currentUser = strings.TrimSpace(out)
	}

	baseTipSHA := ""
	if out, _, err := runCmd(ctx, repoPath, "git", "rev-parse", "--short", baseRef); err == nil {
		baseTipSHA = strings.TrimSpace(out)
	}

	curBranchName := ""
	if out, _, err := runCmd(ctx, repoPath, "git", "branch", "--show-current"); err == nil {
		curBranchName = strings.TrimSpace(out)
	}

	headSHA := ""
	if out, _, err := runCmd(ctx, repoPath, "git", "rev-parse", "HEAD"); err == nil {
		headSHA = strings.TrimSpace(out)
	}

	spineRef := defaultBranch
	if behind > 0 && baseRef != defaultBranch {
		spineRef = baseRef
	}
	nodes, shaToIdx := collectSpineNodes(ctx, repoPath, spineRef, headSHA)
	if len(nodes) == 0 {
		nodes = []model.CommitNode{{
			SHA:          "0000000",
			ShortSHA:     "0000000",
			Subject:      "initial repository state",
			Author:       "git",
			RelativeTime: "now",
			SpineIndex:   0,
			IsHEAD:       true,
		}}
		shaToIdx["0000000"] = 0
	}

	mergedArches := extractMergedArchesFromSpine(ctx, repoPath, spineRef, nodes, shaToIdx)
	ghPRs := map[string]model.PRStatus{}
	mergedPRs := map[string]model.PRStatus{}
	protectionState := "unknown"
	protectionSummary := "Yerel depo (koruma yok)"
	var reqChecks []string
	var rulesetStrict bool
	if remoteName != "" {
		// Madde 6: Uzak dal listesini git fetch --prune ile güncel tut. Fetch arka planda çalışır;
		// büyük depolarda snapshot'ı bloklamaz, durumu SyncSteps'te görünür.
		fetchRemoteCached(ctx, repoPath, remoteName)

		var ghMergedArches []model.BranchArc
		ghPRs, mergedPRs, ghMergedArches, protectionState, protectionSummary = fetchGHMetadataCached(ctx, repoPath, remoteName, defaultBranch, nodes, shaToIdx, mergedArches)
		mergedArches = append(mergedArches, ghMergedArches...)
		enrichMergedArches(mergedArches, mergedPRs)
		reqChecks, rulesetStrict = requiredChecksFor(repoPath)
	}
	baseCands := baseCandidates(ctx, repoPath, defaultBranch)
	envRails := discoverEnvironmentRails(defaultBranch, baseCands)
	allOpenPRs := ghPRs
	otherRailHeads := otherRailPRHeads(allOpenPRs, defaultBranch, envRails)
	ghPRs = filterOpenPRsForActiveRail(ghPRs, defaultBranch, envRails)
	tracks, crossRailLinks := collectMultiRails(ctx, repoPath, remoteName, defaultBranch, baseCands, nodes, allOpenPRs)

	branches, localHits := collectLocalBranches(ctx, repoPath, defaultBranch, baseRef, baseTipSHA, curBranchName, currentUser, nodes, shaToIdx, dirtyCount, dirtyFiles, ghPRs, mergedPRs, mergedArches)
	if ahead > 0 && len(nodes) > 0 && remoteName != "" {
		if spineArc, ok := buildSpineUnpushedArc(ctx, repoPath, remoteName, defaultBranch, currentUser, ahead, nodes, shaToIdx); ok {
			branches = append(branches, spineArc)
		}
	}
	remoteBranches, remoteHits := collectRemoteOnlyBranches(ctx, repoPath, remoteName, defaultBranch, baseRef, baseTipSHA, nodes, shaToIdx, branches, ghPRs, mergedPRs, mergedArches)
	if len(otherRailHeads) > 0 {
		filteredRemote := make([]model.BranchArc, 0, len(remoteBranches))
		for _, rb := range remoteBranches {
			if otherRailHeads[rb.Name] {
				continue
			}
			filteredRemote = append(filteredRemote, rb)
		}
		remoteBranches = filteredRemote
	}
	cacheHits := localHits + remoteHits
	branches = append(branches, remoteBranches...)
	branches = append(mergedArches, branches...)

	for i := range branches {
		if branches[i].SuggestedCmd == "" {
			branches[i].SuggestedCmd = BuildSuggestedCommand(branches[i], defaultBranch)
		}
	}

	// Hiç dalı olmayan taze bir depoda nil dilim JSON'da null olurdu; arayüz dizi bekler.
	if branches == nil {
		branches = []model.BranchArc{}
	}

	markLongLived(branches, defaultBranch)
	annotateWorktrees(ctx, repoPath, branches)
	markPrunable(branches)
	ComputeCrossPRCollisions(branches)
	AssignLanes(branches)
	diags := BuildDiagnostics(branches)
	stashes := stashEntries(ctx, repoPath)
	diags = append(diags, stashDiagnostics(stashes)...)
	if mc := mainCIFor(repoPath); mc != nil && mc.State == "FAILURE" {
		diags = append([]model.DiagnosticItem{mainCIFailureDiag(mc, defaultBranch)}, diags...)
	}
	if rd := releaseStatusDiag(latestReleaseFor(repoPath)); rd != nil {
		diags = append([]model.DiagnosticItem{*rd}, diags...)
	}

	versionTag := ""
	for i := len(nodes) - 1; i >= 0; i-- {
		if nodes[i].Tag != "" {
			versionTag = nodes[i].Tag
			break
		}
	}

	cfg := LoadGuardConfig(repoPath)
	syncSteps := syncStepsFor(repoPath)
	diags = append(diags, envPrereqDiagnostics(ctx, syncSteps)...)

	ql := savedQueueLimits(repoPath)
	return model.CockpitSnapshot{
		Repo: model.RepoMeta{
			ID:                  repoID,
			Name:                repoName,
			Path:                repoPath,
			Stashes:             stashes,
			CurrentBranch:       curBranchName,
			DefaultBranch:       defaultBranch,
			BaseBranchPinned:    pinnedBaseBranch(ctx, repoPath) != "",
			BaseCandidates:      baseCands,
			Tracks:              tracks,
			CrossRailLinks:      crossRailLinks,
			RemoteName:          remoteName,
			Ahead:               ahead,
			Behind:              behind,
			DirtyCount:          dirtyCount,
			Mode:                "live",
			VersionTag:          versionTag,
			CurrentUser:         currentUser,
			BranchProtected:     protectionState == "active",
			StrictUpToDate:      protectionIsStrict(protectionSummary) || rulesetStrict,
			RequiredChecks:      reqChecks,
			OpenPRsTruncated:    openPRsTruncatedFor(repoPath),
			QueueFetchLimit:     ql.FetchLimit,
			QueueBatchSize:      ql.BatchSize,
			TotalRemoteBranches: countOpenRemoteBranches(ctx, repoPath, remoteName, defaultBranch),
			ProtectionState:     protectionState,
			ProtectionSummary:   protectionSummary,
			MainCI:              mainCIFor(repoPath),
			LatestRelease:       latestReleaseFor(repoPath),
			SyncSteps:           syncSteps,
			AppVersion:          AppVersion,
			SourceBuild:         IsSourceBuild(),
			BuildRev:            BuildRevision(),
			CacheHits:           cacheHits,
			SecretPatterns:      cfg.SecretPatterns,
			NoGitAddAll:         cfg.NoGitAddAll,
		},
		Repos:       repos,
		Nodes:       nodes,
		Branches:    branches,
		Diagnostics: diags,
		GeneratedAt: time.Now(),
	}, nil
}

// detectDefaultBranch omurga (varsayılan) dalını bulur. Öncelik: (0) elle seçim, (0b) uzağın bildirdiği varsayılan (ls-remote,
// taze), (1) yerel kayıtlı uzak varsayılan dal (`refs/remotes/origin/HEAD`; ESKİ olabilir; git-flow'da `main` ile `develop` birlikte varken gerçek olan budur), (2) yerelde
// bulunan main/master/develop, (3) geçerli dal. Eskiden yalnızca (2) vardı: `develop` varsayılanlı ama yerelde
// `main` da bulunan bir depoda yanlış dal omurga seçiliyordu.
func detectDefaultBranch(ctx context.Context, repoPath string) string {
	if pinned := pinnedBaseBranch(ctx, repoPath); pinned != "" {
		return pinned
	}
	// Uzağın GERÇEK varsayılanı (arka planda `git ls-remote --symref` ile okunur): yerel origin/HEAD eski kalabilir.
	if rd := remoteDefaultBranch(repoPath); rd != "" {
		if _, _, err := runCmd(ctx, repoPath, "git", "show-ref", "--verify", "--quiet", "refs/heads/"+rd); err == nil {
			return rd
		}
	}
	if out, _, err := runCmd(ctx, repoPath, "git", "symbolic-ref", "--short", "-q", "refs/remotes/origin/HEAD"); err == nil {
		if name := strings.TrimPrefix(strings.TrimSpace(out), "origin/"); name != "" && name != "HEAD" {
			if _, _, err := runCmd(ctx, repoPath, "git", "show-ref", "--verify", "--quiet", "refs/heads/"+name); err == nil {
				return name
			}
		}
	}
	for _, cand := range []string{"main", "master", "develop"} {
		if _, _, err := runCmd(ctx, repoPath, "git", "show-ref", "--verify", "--quiet", "refs/heads/"+cand); err == nil {
			return cand
		}
	}
	if out, _, err := runCmd(ctx, repoPath, "git", "branch", "--show-current"); err == nil {
		if b := strings.TrimSpace(out); b != "" {
			return b
		}
	}
	return "main"
}

func collectSpineNodes(ctx context.Context, repoPath, defaultBranch, headSHA string) ([]model.CommitNode, map[string]int) {
	out, _, err := runCmd(ctx, repoPath, "git", "log", defaultBranch, "-n", "12", "--first-parent", "--format=%H%x1f%h%x1f%s%x1f%an%x1f%cr%x1f%P%x1f%D")
	if err != nil {
		return nil, map[string]int{}
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var rawNodes []model.CommitNode
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\x1f")
		if len(parts) < 7 {
			continue
		}
		parents := strings.Fields(parts[5])
		tag := ""
		for _, deco := range strings.Split(parts[6], ",") {
			deco = strings.TrimSpace(deco)
			if strings.HasPrefix(deco, "tag: ") {
				tag = strings.TrimPrefix(deco, "tag: ")
				break
			}
		}
		rawNodes = append(rawNodes, model.CommitNode{
			SHA:          parts[0],
			ShortSHA:     parts[1],
			Subject:      parts[2],
			Author:       parts[3],
			RelativeTime: parts[4],
			IsMerge:      len(parents) > 1,
			Tag:          tag,
			IsHEAD:       parts[0] == headSHA,
		})
	}
	// Reverse to chronological left-to-right order (0 = oldest, N-1 = newest)
	n := len(rawNodes)
	nodes := make([]model.CommitNode, n)
	shaToIdx := make(map[string]int, n)
	for i := 0; i < n; i++ {
		node := rawNodes[n-1-i]
		node.SpineIndex = i
		nodes[i] = node
		shaToIdx[node.SHA] = i
		shaToIdx[node.ShortSHA] = i
	}
	return nodes, shaToIdx
}

// buildSpineUnpushedArc creates a lower-hemisphere virtual arc for local commits on the default branch
// that have not yet been pushed to remote/<defaultBranch> (ahead > 0).
func buildSpineUnpushedArc(ctx context.Context, repoPath, remoteName, defaultBranch, currentUser string, ahead int, nodes []model.CommitNode, shaToIdx map[string]int) (model.BranchArc, bool) {
	if ahead <= 0 || len(nodes) == 0 || remoteName == "" {
		return model.BranchArc{}, false
	}
	remoteRef := remoteName + "/" + defaultBranch
	endIdx := len(nodes) - 1
	startIdx := endIdx - ahead
	if startIdx < 0 {
		startIdx = 0
	}
	baseShort := nodes[startIdx].ShortSHA
	if out, _, err := runCmd(ctx, repoPath, "git", "rev-parse", "--short", remoteRef); err == nil {
		short := strings.TrimSpace(out)
		if short != "" {
			baseShort = short
			if idx, ok := shaToIdx[short]; ok {
				startIdx = idx
			}
		}
	}
	if startIdx >= endIdx && endIdx > 0 {
		startIdx = endIdx - 1
	}

	rng := remoteRef + ".." + defaultBranch
	var commits []model.CommitNode
	if out, _, err := runCmd(ctx, repoPath, "git", "log", rng, "-n", "20", "--format=%H%x1f%h%x1f%s%x1f%an%x1f%cr"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			p := strings.Split(line, "\x1f")
			if len(p) < 5 {
				continue
			}
			commits = append(commits, model.CommitNode{
				SHA:          strings.TrimSpace(p[0]),
				ShortSHA:     strings.TrimSpace(p[1]),
				Subject:      strings.TrimSpace(p[2]),
				Author:       strings.TrimSpace(p[3]),
				RelativeTime: strings.TrimSpace(p[4]),
			})
		}
	}
	var files []string
	if out, _, err := runCmd(ctx, repoPath, "git", "diff", "--name-only", rng); err == nil {
		for _, f := range strings.Split(strings.TrimSpace(out), "\n") {
			if t := strings.TrimSpace(f); t != "" {
				files = append(files, t)
			}
		}
	}
	msg := nodes[endIdx].Subject
	if len(commits) > 0 {
		msg = commits[0].Subject
	}
	return model.BranchArc{
		ID:              "local-spine-unpushed",
		Name:            defaultBranch + " (yerel)",
		Hemisphere:      "lower",
		State:           "open",
		StartSpineIndex: startIdx,
		EndSpineIndex:   endIdx,
		BaseSHA:         baseShort,
		HasRemote:       false,
		HasLocal:        true,
		LocalSHA:        nodes[endIdx].ShortSHA,
		Author:          currentUser,
		AheadMain:       ahead,
		RemoteAhead:     ahead,
		LastCommitMsg:   msg,
		ChangedFiles:    files,
		UnpushedList:    commits,
		SuggestedCmd:    fmt.Sprintf("git push %s %s", remoteName, defaultBranch),
	}, true
}

func extractMergedArchesFromSpine(ctx context.Context, repoPath, defaultBranch string, nodes []model.CommitNode, shaToIdx map[string]int) []model.BranchArc {
	var arches []model.BranchArc
	for _, node := range nodes {
		if !node.IsMerge {
			continue
		}
		prNum := 0
		name := ""
		if m := reMergePRSubject.FindStringSubmatch(node.Subject); len(m) == 3 {
			prNum, _ = strconv.Atoi(m[1])
			name = m[2]
		} else if m := reMergeBranchSubj.FindStringSubmatch(node.Subject); len(m) == 2 {
			name = m[1]
		} else {
			name = "merged-" + node.ShortSHA
		}

		startIdx := node.SpineIndex - 2
		if startIdx < 0 {
			startIdx = 0
		}
		baseSHA := nodes[startIdx].ShortSHA
		if out, _, err := runCmd(ctx, repoPath, "git", "rev-list", "--parents", "-n", "1", node.SHA); err == nil {
			fields := strings.Fields(out)
			if len(fields) >= 3 {
				if mb, _, err := runCmd(ctx, repoPath, "git", "merge-base", fields[1], fields[2]); err == nil {
					mb = strings.TrimSpace(mb)
					if idx, ok := shaToIdx[mb]; ok && idx < node.SpineIndex {
						startIdx = idx
						baseSHA = nodes[idx].ShortSHA
					}
				}
			}
		}

		var pr *model.PRStatus
		if prNum > 0 {
			pr = &model.PRStatus{
				Number:      prNum,
				Title:       node.Subject,
				Author:      node.Author,
				ReviewState: "MERGED",
				// CI bilerek boş: eskiden her merge commit'inden türetilen PR'a sabit "SUCCESS / 1m 42s" yazılıyordu.
			}
		}

		arches = append(arches, model.BranchArc{
			ID:              "merged-" + node.ShortSHA,
			Name:            name,
			Hemisphere:      "upper",
			State:           "merged",
			StartSpineIndex: startIdx,
			EndSpineIndex:   node.SpineIndex,
			BaseSHA:         baseSHA,
			MergeSHA:        node.ShortSHA,
			HasRemote:       false,
			RemoteRef:       "",
			OriginGone:      false,
			PR:              pr,
			HasLocal:        false,
			LastCommitMsg:   node.Subject,
		})
	}
	return arches
}

// enrichMergedArches: birleşmiş dalın PR bilgisini (gerçek başlık, açıklama, yazar, bağlantı) GitHub verisinden doldurur.
// Merge commit'inden türetilen yaylar yalnızca commit konusunu (`Merge pull request #83 from ...`) biliyordu ve
// `gh pr list --state merged` verisi, aynı merge noktasına zaten bir yay olduğu için yok sayılıyordu: bu yüzden
// birleşmiş PR'ların açıklaması hep "boş" görünüyordu. Eşleşme PR numarasıyla yapılır.
func enrichMergedArches(arches []model.BranchArc, mergedPRs map[string]model.PRStatus) {
	if len(mergedPRs) == 0 {
		return
	}
	byNumber := make(map[int]model.PRStatus, len(mergedPRs))
	for _, p := range mergedPRs {
		if p.Number > 0 {
			byNumber[p.Number] = p
		}
	}
	for i := range arches {
		a := &arches[i]
		if a.State != "merged" || a.PR == nil || a.PR.Number <= 0 {
			continue
		}
		gh, ok := byNumber[a.PR.Number]
		if !ok {
			continue
		}
		pr := *a.PR
		if gh.Title != "" {
			pr.Title = gh.Title
		}
		pr.Body = gh.Body
		if gh.Author != "" {
			pr.Author = gh.Author
		}
		if gh.URL != "" {
			pr.URL = gh.URL
		}
		a.PR = &pr
	}
}

// BuildSuggestedCommand produces a ready-to-copy git/gh CLI chain for the branch's current state.
func BuildSuggestedCommand(b model.BranchArc, defBranch string) string {
	if defBranch == "" {
		defBranch = "main"
	}
	if b.ID == "local-wip-working-tree" || strings.HasPrefix(b.ID, "local-wip-") {
		return "git status -s && git add -A && git commit -m \"wip: save local changes\""
	}
	if !b.HasLocal && b.HasRemote {
		if b.State == "merged" || b.OriginGone {
			return fmt.Sprintf("git push origin --delete %s && git fetch --prune origin", b.Name)
		}
		if b.PR != nil && b.PR.Number > 0 {
			return fmt.Sprintf("gh pr close %d --delete-branch", b.PR.Number)
		}
		return fmt.Sprintf("git push origin --delete %s", b.Name)
	}
	if b.State == "merged" || b.OriginGone || b.State == "gone" {
		if !b.HasLocal && !b.HasRemote && !b.IsHEAD { // aktif dal (HEAD) her zaman yerelde vardır
			// Ne yerel ne uzak kopya kalmış: temizlenecek bir şey yok, komut önerme (eskiden olmayan dalı silen
			// `git branch -D` öneriliyordu).
			return ""
		}
		if b.IsHEAD {
			if b.UncommittedCount > 0 {
				// Silme/stash ÖNERİLMEZ: kaydedilmemiş iş var. Önce commit; silme ancak ondan sonra düşünülür.
				return fmt.Sprintf("# ⚠️ Aktif dalda (%s) kaydedilmemiş %d dosya var: dalı SİLMEYİN. Önce commit edin (git add -A && git commit), işiniz dalda güvende olsun; temizlik ondan sonra.", b.Name, b.UncommittedCount)
			}
			return fmt.Sprintf("git switch %s && git branch -D %s && git fetch --prune origin", defBranch, b.Name)
		}
		return fmt.Sprintf("git branch -D %s && git fetch --prune origin", b.Name)
	}
	if b.Conflict != nil && b.Conflict.HasConflict && !b.Conflict.Resolved {
		return fmt.Sprintf("git switch %s && git merge origin/%s", b.Name, defBranch)
	}
	if b.PR != nil && b.PR.CI != nil && b.PR.CI.State == "FAILURE" {
		if len(b.PR.CI.Extracts) > 0 && b.PR.CI.Extracts[0].ReproCmd != "" {
			return fmt.Sprintf("git switch %s && %s", b.Name, b.PR.CI.Extracts[0].ReproCmd)
		}
		return fmt.Sprintf("gh pr checks %d", b.PR.Number)
	}
	if b.PR != nil && b.PR.Number > 0 {
		return fmt.Sprintf("gh pr merge %d --merge --delete-branch && git fetch --prune origin %s:%s", b.PR.Number, defBranch, defBranch)
	}
	if b.Hemisphere == "lower" {
		return fmt.Sprintf("git push -u origin %s && gh pr create --fill", b.Name)
	}
	return fmt.Sprintf("git switch %s", b.Name)
}

type evalJob struct{ ref, sha string }

// warmEvalCache: dal değerlendirmelerini paralel (en fazla 6) çalıştırıp önbelleği doldurur; sonuçlar sıralı döngüde okunur.
func warmEvalCache(ctx context.Context, repoPath, baseRef, baseTipSHA string, jobs []evalJob, nodes []model.CommitNode, shaToIdx map[string]int, lastSpine int) {
	if len(jobs) < 2 || baseTipSHA == "" {
		return
	}
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(j evalJob) {
			defer wg.Done()
			defer func() { <-sem }()
			evaluateBranchVsBase(ctx, repoPath, baseRef, baseTipSHA, j.ref, j.sha, nodes, shaToIdx, lastSpine)
		}(j)
	}
	wg.Wait()
}

// resolveStartOutsideSpine: merge-base omurga penceresindeki düğümlerden biri değilse, ana hatta girdiği en eski
// düğümü bulur (`merge-base --is-ancestor`, ikili arama: ~4 git çağrısı). idx==0 ise baz pencerenin başında ya da
// ondan eskidir: outside=true (dal "daha eski" bir noktadan ayrılmıştır). ok=false: konum belirlenemedi (varsayılan).
func resolveStartOutsideSpine(ctx context.Context, repoPath, mb string, nodes []model.CommitNode) (idx int, outside bool, ok bool) {
	if mb == "" || len(nodes) == 0 {
		return 0, false, false
	}
	isAnc := func(i int) bool {
		_, _, err := runCmd(ctx, repoPath, "git", "merge-base", "--is-ancestor", mb, nodes[i].SHA)
		return err == nil
	}
	// `--first-parent --ancestry-path` yan geçmişteki merge-base'leri kaçırır; bu yüzden düğüm düğüm (ikili arama).
	last := len(nodes) - 1
	lo, hi := 0, last
	for lo < hi {
		mid := (lo + hi) / 2
		if isAnc(mid) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	if !isAnc(lo) {
		return 0, false, false // mb omurga ucunun atası değil: konum belirlenemedi
	}
	return lo, lo == 0, true
}

func cloneConflict(c *model.ConflictDetail) *model.ConflictDetail {
	if c == nil {
		return nil
	}
	cp := *c
	if len(c.Files) > 0 {
		cp.Files = append([]string(nil), c.Files...)
	}
	return &cp
}

func evaluateBranchVsBase(ctx context.Context, repoPath, baseRef, baseTipSHA, branchRef, branchSHA string, nodes []model.CommitNode, shaToIdx map[string]int, lastSpine int) (startIdx int, baseSHA string, aheadMain, behindMain int, changed []string, conflict *model.ConflictDetail, baseOutside bool, cacheHit bool) {
	startIdx = lastSpine - 1
	if startIdx < 0 {
		startIdx = 0
	}
	baseSHA = nodes[startIdx].ShortSHA

	cacheKey := ""
	if baseTipSHA != "" && branchSHA != "" {
		cacheKey = fmt.Sprintf("%s|%s|%s|%s", filepath.Clean(repoPath), baseRef, baseTipSHA, branchSHA)
		evalCacheMu.RLock()
		cached, ok := evalCache[cacheKey]
		evalCacheMu.RUnlock()
		if ok {
			if cached.mergeBaseSHA != "" {
				if idx, exists := shaToIdx[cached.mergeBaseSHA]; exists {
					startIdx = idx
					baseSHA = nodes[idx].ShortSHA
				} else if cached.startResolved && cached.startIdx < len(nodes) {
					startIdx, baseOutside = cached.startIdx, cached.baseOutside
					baseSHA = nodes[startIdx].ShortSHA
				}
			}
			var changedCopy []string
			if len(cached.changedFiles) > 0 {
				changedCopy = append([]string(nil), cached.changedFiles...)
			}
			return startIdx, baseSHA, cached.aheadMain, cached.behindMain, changedCopy, cloneConflict(cached.conflict), baseOutside, true
		}
	}

	mb := ""
	startResolved := false
	if mbOut, _, err := runCmd(ctx, repoPath, "git", "merge-base", baseRef, branchRef); err == nil {
		mb = strings.TrimSpace(mbOut)
		if idx, ok := shaToIdx[mb]; ok {
			startIdx = idx
			baseSHA = nodes[idx].ShortSHA
		} else if idx, outside, ok := resolveStartOutsideSpine(ctx, repoPath, mb, nodes); ok {
			// Merge-base omurga penceresinde (son 12 ilk-ebeveyn commit) yok. Eskiden başlangıç sessizce omurganın
			// ucuna (lastSpine-1) konuyordu: 14 commit önce ayrılmış unutulmuş bir dal, sanki yeni ayrılmış gibi
			// çiziliyordu. Şimdi baz commit'in ana hatta girdiği en eski düğüm bulunur; pencereden de eskiyse en sola konur.
			startIdx, baseOutside = idx, outside
			baseSHA = nodes[idx].ShortSHA
			startResolved = true
		}
	}

	// complete: tüm komutlar GERÇEKTEN çalışıp sonuç verdi mi. Zaman aşımı/iptal/git hatası "çakışma yok, 0 commit ileride"
	// gibi yanlış bir sonucu üretir; SHA anahtarlı önbellek bunu sonsuza dek saklayıp kokpitin çakışmayı bir görüp bir
	// görmemesine yol açıyordu. Yalnızca eksiksiz değerlendirme önbelleğe yazılır.
	complete := true

	if cntOut, _, err := runCmd(ctx, repoPath, "git", "rev-list", "--left-right", "--count", baseRef+"..."+branchRef); err == nil {
		fields := strings.Fields(cntOut)
		if len(fields) == 2 {
			behindMain, _ = strconv.Atoi(fields[0])
			aheadMain, _ = strconv.Atoi(fields[1])
		} else {
			complete = false
		}
	} else {
		complete = false
	}

	if diffOut, _, err := runCmd(ctx, repoPath, "git", "diff", "--name-only", baseRef+"..."+branchRef); err == nil {
		for _, f := range strings.Split(strings.TrimSpace(diffOut), "\n") {
			if strings.TrimSpace(f) != "" {
				changed = append(changed, strings.TrimSpace(f))
			}
		}
	} else {
		complete = false
	}

	if aheadMain > 0 {
		mtOut, mtCode, _ := runCmd(ctx, repoPath, "git", "merge-tree", "--write-tree", baseRef, branchRef)
		// merge-tree: 0 = temiz, 1 = çakışma; başka bir kod (128, -1 öldürüldü...) bir hatadır, "çakışma yok" demek değildir.
		if mtCode != 0 && mtCode != 1 {
			complete = false
		} else {
			conflict = ParseMergeTreeOutput(mtCode, mtOut)
		}
	}
	if ctx.Err() != nil {
		complete = false
	}

	if cacheKey != "" && complete {
		evalCacheMu.Lock()
		if len(evalCache) > 2000 {
			evalCache = map[string]cachedBranchEval{}
		}
		evalCache[cacheKey] = cachedBranchEval{
			startResolved: startResolved,
			startIdx:      startIdx,
			baseOutside:   baseOutside,
			mergeBaseSHA:  mb,
			aheadMain:     aheadMain,
			behindMain:    behindMain,
			changedFiles:  append([]string(nil), changed...),
			conflict:      cloneConflict(conflict),
		}
		evalCacheMu.Unlock()
	}

	return startIdx, baseSHA, aheadMain, behindMain, changed, conflict, baseOutside, false
}

func parsePorcelainFiles(out string) []string {
	var files []string
	seen := map[string]bool{}
	for _, rawLine := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		if len(rawLine) < 4 {
			continue
		}
		pathPart := strings.TrimSpace(rawLine[3:])
		if idx := strings.Index(pathPart, " -> "); idx >= 0 {
			pathPart = pathPart[idx+4:]
		}
		pathPart = strings.Trim(pathPart, "\"")
		if pathPart != "" && !seen[pathPart] {
			seen[pathPart] = true
			files = append(files, pathPart)
		}
	}
	return files
}

func mergeUniqueFiles(a, b []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(a)+len(b))
	for _, f := range a {
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	for _, f := range b {
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// Dal başına "birleşmiş PR var mı" sorgusu ~1 sn'lik bir `gh` ağ çağrısıdır ve her anlık görüntüde her dal için
// tekrarlanıyordu (bir depoda 20 çağrı ≈ 20 sn). Birleşmiş bir PR hep birleşmiş kalır: olumlu sonuç süresiz,
// olumsuz sonuç kısa süre saklanır; böylece yeni birleşen PR en geç negTTL sonra görülür.
const ghMergedNegTTL = 2 * time.Minute

type ghMergedEntry struct {
	merged bool
	failed bool // sorgu başarısız oldu: kısa süre yeniden denenmez (bilinmiyor ≠ yok)
	at     time.Time
}

const ghMergedFailTTL = 30 * time.Second

var (
	ghMergedMu       sync.Mutex
	ghMergedCache    = map[string]ghMergedEntry{}
	ghMergedInflight = map[string]bool{}
	ghMergedSlots    = make(chan struct{}, 3) // aynı anda en fazla 3 arka plan sorgusu
)

// ghHasMergedPRNoWait: anlık görüntünün ön plan yolu. Ağ çağrısı YAPMAZ, yalnızca önbelleğe bakar; önbellekte yoksa
// sorguyu arka plana bırakır ve "bilinmiyor" (false) döner. Büyük depolarda (Prometheus: yüzlerce uzak dal) eskiden
// her uzak dal için sıralı bir `gh` sorgusu ön planda çalışıyordu ve ilk anlık görüntü 20 sn'lik üst sınıra dayanıyordu.
// Birleşmiş çıkan bir dal arka planda bulununca arka plan sürümü artar ve arayüz kendiliğinden yenilenir.
func ghHasMergedPRNoWait(repoPath, branchName string) bool {
	key := filepath.Clean(repoPath) + "|" + branchName
	ghMergedMu.Lock()
	e, ok := ghMergedCache[key]
	if ok {
		switch {
		case e.merged:
			ghMergedMu.Unlock()
			return true
		case e.failed && time.Since(e.at) < ghMergedFailTTL, !e.failed && time.Since(e.at) < ghMergedNegTTL:
			ghMergedMu.Unlock()
			return false
		}
	}
	if ghMergedInflight[key] {
		ghMergedMu.Unlock()
		return false
	}
	if _, err := exec.LookPath("gh"); err != nil {
		ghMergedMu.Unlock()
		return false
	}
	ghMergedInflight[key] = true
	ghMergedMu.Unlock()

	go func() {
		ghMergedSlots <- struct{}{}
		defer func() { <-ghMergedSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		merged := ghHasMergedPR(ctx, repoPath, branchName)
		ghMergedMu.Lock()
		delete(ghMergedInflight, key)
		ghMergedMu.Unlock()
		if merged {
			bumpBGVersion(repoPath)
		}
	}()
	return false
}

func ghHasMergedPR(ctx context.Context, repoPath, branchName string) bool {
	key := filepath.Clean(repoPath) + "|" + branchName
	ghMergedMu.Lock()
	e, ok := ghMergedCache[key]
	ghMergedMu.Unlock()
	if ok && !e.failed && (e.merged || time.Since(e.at) < ghMergedNegTTL) {
		return e.merged
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return false
	}
	qCtx, qCancel := context.WithTimeout(ctx, 10*time.Second)
	defer qCancel()
	ghOut, _, err := runGH(qCtx, repoPath, "", "pr", "list", "--state", "merged", "--head", branchName, "--limit", "1", "--json", "number")
	if err != nil {
		// "Bilinmiyor" ile "yok" aynı şey değildir: hata, "birleşmemiş" diye saklanmaz; yalnızca kısa süre yeniden denenmez.
		ghMergedMu.Lock()
		if prev, ok := ghMergedCache[key]; !ok || !prev.merged {
			ghMergedCache[key] = ghMergedEntry{failed: true, at: time.Now()}
		}
		ghMergedMu.Unlock()
		return false
	}
	trimmed := strings.TrimSpace(ghOut)
	merged := trimmed != "" && trimmed != "[]"
	ghMergedMu.Lock()
	ghMergedCache[key] = ghMergedEntry{merged: merged, at: time.Now()}
	ghMergedMu.Unlock()
	return merged
}

// isSquashMerged checks if a branch was merged into main via squash merge (Madde 1).
func isSquashMerged(ctx context.Context, repoPath, branchName, defaultBranch, baseRef string) bool {
	// 1. git cherry: Eğer daldaki commit'ler ana hatta zaten varsa (- ile işaretlenir)
	if cherryOut, _, err := runCmd(ctx, repoPath, "git", "cherry", baseRef, branchName); err == nil && strings.TrimSpace(cherryOut) != "" {
		lines := strings.Split(strings.TrimSpace(cherryOut), "\n")
		hasOnlyMerged := true
		for _, l := range lines {
			if strings.HasPrefix(strings.TrimSpace(l), "+") {
				hasOnlyMerged = false
				break
			}
		}
		if hasOnlyMerged && len(lines) > 0 {
			return true
		}
	}

	// 2. gh pr list --state merged --head <branchName> (dal başına bir ağ çağrısı: sonuç önbelleğe alınır)
	if ghHasMergedPRNoWait(repoPath, branchName) {
		return true
	}

	// 3. main logunda açık git merge izi (alt dize eşleşmesi yok: "fix" / "ui" gibi kısa dal adları yanlış eşleşmesin).
	if logOut, _, err := runCmd(ctx, repoPath, "git", "log", "-n", "35", "--oneline", baseRef); err == nil {
		if logContainsBranchMerge(logOut, branchName) {
			return true
		}
	}

	return false
}

// logContainsBranchMerge checks whether any commit subject explicitly names branchName in a Git merge message,
// rejecting loose substring matches against short/common branch names like "fix", "ui", "ci", or "api".
func logContainsBranchMerge(logOut, branchName string) bool {
	lowBranch := strings.ToLower(strings.TrimSpace(branchName))
	if lowBranch == "" {
		return false
	}
	exactQuoted := []string{
		"merge branch '" + lowBranch + "'",
		`merge branch "` + lowBranch + `"`,
	}
	for _, rawLine := range strings.Split(logOut, "\n") {
		line := strings.ToLower(strings.TrimSpace(rawLine))
		if line == "" {
			continue
		}
		for _, pat := range exactQuoted {
			if strings.Contains(line, pat) {
				return true
			}
		}
		for _, pfx := range []string{"merge remote-tracking branch '", `merge remote-tracking branch "`} {
			if idx := strings.Index(line, pfx); idx >= 0 {
				quote := pfx[len(pfx)-1:]
				rest := line[idx+len(pfx):]
				if end := strings.Index(rest, quote); end > 0 {
					ref := rest[:end]
					if slash := strings.IndexByte(ref, '/'); slash >= 0 {
						ref = ref[slash+1:]
					}
					if ref == lowBranch {
						return true
					}
				}
			}
		}
		if idx := strings.Index(line, "merge pull request #"); idx >= 0 {
			rest := line[idx:]
			if fromIdx := strings.Index(rest, " from "); fromIdx >= 0 {
				fromPart := rest[fromIdx+len(" from "):]
				if sp := strings.IndexAny(fromPart, " \t"); sp >= 0 {
					fromPart = fromPart[:sp]
				}
				if fromPart == lowBranch {
					return true
				}
				if slash := strings.IndexByte(fromPart, '/'); slash >= 0 && fromPart[slash+1:] == lowBranch {
					return true
				}
			}
		}
	}
	return false
}

// isFreshLocalBranch: dal hiç "yaşanmamış" mı? Upstream'i yok ve reflog'unda yalnızca oluşturma kaydı ("branch: Created from")
// var. Reflog okunamazsa (kapalı/süresi dolmuş) false döner: kanıt yoksa eski davranış (kalıntı sayılabilir) korunur.
// tracksDefaultBranch: upstream (kısa ad, örn. "origin/main") varsayılan dalın kendisi mi.
func tracksDefaultBranch(upstream, defaultBranch string) bool {
	if upstream == "" || defaultBranch == "" {
		return false
	}
	i := strings.Index(upstream, "/")
	return i > 0 && upstream[i+1:] == defaultBranch
}

func isFreshLocalBranch(ctx context.Context, repoPath, name, upstream string) bool {
	if upstream != "" {
		return false
	}
	out, _, err := runCmd(ctx, repoPath, "git", "reflog", "show", "--format=%gs", "refs/heads/"+name)
	if err != nil {
		return false
	}
	var entries []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			entries = append(entries, l)
		}
	}
	return len(entries) == 1 && strings.HasPrefix(entries[0], "branch: Created from")
}

func isAncestor(ctx context.Context, repoPath, branchName, baseBranch string) bool {
	if branchName == "" || baseBranch == "" || branchName == baseBranch {
		return false
	}
	if _, _, err := runCmd(ctx, repoPath, "git", "merge-base", "--is-ancestor", branchName, baseBranch); err == nil {
		return true
	}
	return false
}

func sanitizeID(name string) string {
	r := strings.NewReplacer("/", "-", ".", "-", " ", "-")
	return r.Replace(name)
}

func runCmd(ctx context.Context, dir, bin string, args ...string) (string, int, error) {
	done := beginActivity(dir, bin, args)
	cmd := exec.CommandContext(ctx, bin, args...)
	hideConsoleWindow(cmd)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}
	done(exitCode, err)
	combined := stdout.String()
	if stderr.Len() > 0 {
		if combined != "" {
			combined += "\n"
		}
		combined += stderr.String()
	}
	return combined, exitCode, err
}
