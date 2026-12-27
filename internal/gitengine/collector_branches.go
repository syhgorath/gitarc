package gitengine

import (
	"context"
	"fmt"
	"strings"

	"gitarc/internal/model"
)

func collectLocalBranches(ctx context.Context, repoPath, defaultBranch, baseRef, baseTipSHA, curBranchName, currentUser string, nodes []model.CommitNode, shaToIdx map[string]int, dirtyCount int, dirtyFiles []string, ghPRs, mergedPRs map[string]model.PRStatus, mergedArches []model.BranchArc) ([]model.BranchArc, int) {
	remoteCount := maxActiveBranches
	if fl := savedQueueLimits(repoPath).FetchLimit; fl > remoteCount {
		remoteCount = fl
	}
	out, _, err := runCmd(ctx, repoPath, "git", "for-each-ref",
		"--sort=-committerdate",
		fmt.Sprintf("--count=%d", remoteCount),
		"--format=%(refname:short)\x1f%(objectname:short)\x1f%(upstream:short)\x1f%(upstream:track)\x1f%(HEAD)\x1f%(contents:subject)\x1f%(authorname)",
		"refs/heads")
	if err != nil {
		return nil, 0
	}

	mergedArchByName := map[string]int{}
	for idx, a := range mergedArches {
		if a.Name != "" {
			mergedArchByName[a.Name] = idx
		}
	}

	var branches []model.BranchArc
	cacheHits := 0
	lastSpine := len(nodes) - 1
	headOnDefault := curBranchName == defaultBranch
	for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\x1f")
		if len(parts) < 7 {
			continue
		}
		name := parts[0]
		localSHA := parts[1]
		upstream := parts[2]
		track := parts[3]
		isHead := strings.TrimSpace(parts[4]) == "*"
		subject := parts[5]
		author := strings.TrimSpace(parts[6])
		if author == "" {
			author = currentUser
		}
		if name == defaultBranch {
			if isHead {
				headOnDefault = true
			}
			continue
		}

		startIdx, baseSHA, aheadMain, behindMain, changed, conflict, baseOutside, hit := evaluateBranchVsBase(
			ctx, repoPath, baseRef, baseTipSHA, name, localSHA, nodes, shaToIdx, lastSpine,
		)
		if hit {
			cacheHits++
		}

		// `git checkout -b x origin/main` dalı origin/main'i İZLEYEN yapar: bu dalın kendi uzak kopyası değildir. Eskiden "uzakta var",
		// sonra (ata + 0 ileri) "uzakta silinmiş kalıntı" sayılıyordu; üzerinde çalışılan yeni dal silinecek gibi gösteriliyordu.
		if tracksDefaultBranch(upstream, defaultBranch) {
			upstream, track = "", ""
		}
		remoteAhead, remoteBehind, originGone := parseUpstreamTrack(track)
		hasRemote := upstream != "" && !originGone
		var prPtr *model.PRStatus
		if prVal, ok := ghPRs[name]; ok {
			p := prVal
			prPtr = &p
			hasRemote = true
			if p.Author != "" {
				author = p.Author
			}
		}

		uncommitted := 0
		if isHead {
			uncommitted = dirtyCount
		}

		// Kural 1 (Madde 1 & Squash Merge Algılama):
		// Repo PR'ları squash ile birleştirmişse dalın commit'leri main'de ayrı SHA ile görünse de
		// (aheadMain > 0 olsa bile) PR 'merged' ise dalı "birleşmiş (squash)" say:
		// çakışma, Cross-PR ve uyarı hesaplarına katma; yalnız temizleme adayı göster.
		mergedPR, isGHMerged := mergedPRs[name]
		isAncest := isAncestor(ctx, repoPath, name, defaultBranch)
		// Ucuz koşullar önce: `isSquashMerged` ağ çağrısı (gh) yapabilir; sonucu değişmeyen saf bir VEYA olduğundan
		// sıra performans içindir, anlam aynıdır.
		// Taze yerel dal (AGENTS "Taze Yerel Dal Koruması"): ucu ana dalın atası ve 0 ileride olması TEK BAŞINA birleşmiş
		// kalıntı kanıtı değildir; `main`'in ucunda yeni açılmış, hiç commit'i olmayan dal da böyle görünür. Kanıt: GitHub'da
		// birleşmiş PR, uzakta silinmiş upstream ya da dalın geçmişinde oluşturmadan başka kayıt (gerçekten yaşanmış dal).
		fresh := prPtr == nil && !isGHMerged && !originGone && isAncest && aheadMain == 0 && isFreshLocalBranch(ctx, repoPath, name, upstream)
		isActuallyMerged := isGHMerged || (isAncest && aheadMain == 0 && !fresh) || (originGone && aheadMain == 0) || (originGone && isSquashMerged(ctx, repoPath, name, defaultBranch, baseRef))
		if prPtr == nil && isActuallyMerged {
			if archIdx, exists := mergedArchByName[name]; exists {
				mergedArches[archIdx].HasLocal = true
				mergedArches[archIdx].LocalSHA = localSHA
				mergedArches[archIdx].Author = author
				mergedArches[archIdx].IsHEAD = isHead
				mergedArches[archIdx].OriginGone = true
				mergedArches[archIdx].ID = "local-" + sanitizeID(name)
				mergedArches[archIdx].Conflict = nil
				mergedArches[archIdx].CrossPR = nil
				mergedArches[archIdx].UncommittedCount = uncommitted
				if uncommitted > 0 && len(dirtyFiles) > 0 {
					mergedArches[archIdx].ChangedFiles = mergeUniqueFiles(mergedArches[archIdx].ChangedFiles, dirtyFiles)
				}
				continue
			}
			var mp *model.PRStatus
			if isGHMerged {
				p := mergedPR
				mp = &p
			}
			branchChanged := changed
			if uncommitted > 0 && len(dirtyFiles) > 0 {
				branchChanged = mergeUniqueFiles(branchChanged, dirtyFiles)
			}
			branches = append(branches, model.BranchArc{
				ID:               "local-" + sanitizeID(name),
				Name:             name,
				Hemisphere:       "upper",
				State:            "merged",
				StartSpineIndex:  startIdx,
				EndSpineIndex:    lastSpine,
				HistoryOnly:      true, // merge noktası omurgada bulunamadı: uydurma parabol çizilmez
				BaseSHA:          baseSHA,
				MergeSHA:         localSHA,
				HasRemote:        hasRemote,
				RemoteRef:        upstream,
				OriginGone:       true,
				PR:               mp,
				HasLocal:         true,
				LocalSHA:         localSHA,
				Author:           author,
				IsHEAD:           isHead,
				AheadMain:        aheadMain,
				BehindMain:       behindMain,
				UncommittedCount: uncommitted,
				LastCommitMsg:    subject,
				ChangedFiles:     branchChanged,
				Conflict:         nil, // Birleşmiş dalda çakışma aranmaz (Madde 1)
			})
			continue
		}

		// Lower hemisphere rule: PR'ı olmayan yerel dallar alt raya (lower) yerleşir.
		// Yalnızca açık PR'ı olan dallar üst raya (upper) geçer (Madde 2).
		hemisphere := "lower"
		if prPtr != nil && prPtr.ReviewState != "MERGED" {
			hemisphere = "upper"
		}

		state := "open"
		if originGone {
			state = "gone"
		}

		endIdx := startIdx + 2
		if endIdx > lastSpine {
			endIdx = lastSpine
		}
		if endIdx <= startIdx {
			endIdx = startIdx + 1
		}

		canAmend := isHead && state == "open" && name != defaultBranch && aheadMain > 0
		branchChanged := changed
		draftTitle := ""
		draftBody := ""
		if isHead && uncommitted > 0 && len(dirtyFiles) > 0 {
			branchChanged = mergeUniqueFiles(branchChanged, dirtyFiles)
		}
		if hemisphere == "lower" && state == "open" {
			_, draftTitle, draftBody = buildSuggestedCommitAndPR(ctx, repoPath, name, branchChanged, baseRef, name, localSHA, isHead && uncommitted > 0)
			if subject != "" && (draftTitle == "" || uncommitted == 0) {
				draftTitle = subject
			}
		}

		branches = append(branches, model.BranchArc{
			ID:                "local-" + sanitizeID(name),
			Name:              name,
			Hemisphere:        hemisphere,
			State:             state,
			StartSpineIndex:   startIdx,
			BaseOutsideWindow: baseOutside,
			EndSpineIndex:     endIdx,
			BaseSHA:           baseSHA,
			HasRemote:         hasRemote,
			RemoteRef:         upstream,
			OriginGone:        originGone,
			PR:                prPtr,
			HasLocal:          true,
			LocalSHA:          localSHA,
			Author:            author,
			IsHEAD:            isHead,
			AheadMain:         aheadMain,
			BehindMain:        behindMain,
			RemoteAhead:       remoteAhead,
			RemoteBehind:      remoteBehind,
			UncommittedCount:  uncommitted,
			LastCommitMsg:     subject,
			ChangedFiles:      branchChanged,
			Conflict:          conflict,
			CanAmendCommit:    canAmend,
			DraftPRTitle:      draftTitle,
			DraftPRBody:       draftBody,
		})

		// If an open PR branch also has unpushed local commits or uncommitted files,
		// spawn a companion lower-hemisphere local parabola to visualize local divergence.
		if hemisphere == "upper" && state == "open" && (remoteAhead > 0 || uncommitted > 0) {
			branches = append(branches, model.BranchArc{
				ID:                "local-wip-" + sanitizeID(name),
				Name:              name + " (yerel)",
				ParentBranch:      name,
				Hemisphere:        "lower",
				State:             "open",
				StartSpineIndex:   startIdx,
				BaseOutsideWindow: baseOutside,
				EndSpineIndex:     endIdx,
				BaseSHA:           baseSHA,
				HasRemote:         false,
				HasLocal:          true,
				LocalSHA:          localSHA,
				Author:            author,
				IsHEAD:            isHead,
				AheadMain:         remoteAhead,
				BehindMain:        remoteBehind,
				RemoteAhead:       remoteAhead,
				RemoteBehind:      remoteBehind,
				UncommittedCount:  uncommitted,
				LastCommitMsg:     fmt.Sprintf("Pushlanmamış yerel çalışma (%d commit, %d dirty)", remoteAhead, uncommitted),
			})
		}
	}

	headOnMergedRemnant := false
	for _, b := range branches {
		if b.IsHEAD && (b.State == "merged" || b.OriginGone || (b.PR != nil && b.PR.ReviewState == "MERGED")) {
			headOnMergedRemnant = true
			break
		}
	}
	if !headOnMergedRemnant {
		for _, b := range mergedArches {
			if b.IsHEAD {
				headOnMergedRemnant = true
				break
			}
		}
	}

	if (headOnDefault || headOnMergedRemnant) && dirtyCount > 0 && lastSpine >= 0 {
		commitMsg, prTitle, prBody := buildSuggestedCommitAndPR(ctx, repoPath, "main", dirtyFiles, "", "", "", false)
		branches = append(branches, model.BranchArc{
			ID:               "local-wip-working-tree",
			Name:             "Çalışma Alanı (Kaydedilmemiş)",
			Hemisphere:       "lower",
			State:            "open",
			StartSpineIndex:  lastSpine,
			EndSpineIndex:    lastSpine + 1,
			BaseSHA:          nodes[lastSpine].ShortSHA,
			HasRemote:        false,
			HasLocal:         true,
			LocalSHA:         nodes[lastSpine].ShortSHA,
			Author:           currentUser,
			IsHEAD:           true,
			AheadMain:        0,
			BehindMain:       0,
			UncommittedCount: dirtyCount,
			LastCommitMsg:    commitMsg,
			ChangedFiles:     dirtyFiles,
			DraftPRTitle:     prTitle,
			DraftPRBody:      prBody,
		})
	}
	return branches, cacheHits
}

// countOpenRemoteBranches: uzak depodaki toplam açık (HEAD, varsayılan ve uzun ömürlü hariç) dal sayısını döner.
// 32'lik anlık görüntü penceresinden bağımsız olarak gerçek toplam sayıyı (20/32/232 gibi) göstermek için kullanılır.
func countOpenRemoteBranches(ctx context.Context, repoPath, remoteName, defaultBranch string) int {
	if remoteName == "" {
		return 0
	}
	out, _, err := runCmd(ctx, repoPath, "git", "for-each-ref", "--format=%(refname:short)", "refs/remotes/"+remoteName)
	if err != nil {
		return 0
	}
	prefix := remoteName + "/"
	n := 0
	for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		name := strings.TrimPrefix(line, prefix)
		if name == "" || name == "HEAD" || name == defaultBranch || IsLongLivedBranch(name, defaultBranch) {
			continue
		}
		n++
	}
	return n
}

func collectRemoteOnlyBranches(ctx context.Context, repoPath, remoteName, defaultBranch, baseRef, baseTipSHA string, nodes []model.CommitNode, shaToIdx map[string]int, localBranches []model.BranchArc, ghPRs, mergedPRs map[string]model.PRStatus, mergedArches []model.BranchArc) ([]model.BranchArc, int) {
	if remoteName == "" {
		return nil, 0
	}

	localByName := map[string]bool{
		defaultBranch: true,
	}
	for _, b := range localBranches {
		localByName[b.Name] = true
	}

	mergedArchByName := map[string]int{}
	for idx, a := range mergedArches {
		if a.Name != "" {
			mergedArchByName[a.Name] = idx
		}
		if a.HasLocal && a.Name != "" {
			localByName[a.Name] = true
		}
	}

	remoteCount := maxActiveBranches
	if fl := savedQueueLimits(repoPath).FetchLimit; fl > remoteCount {
		remoteCount = fl
	}
	out, _, err := runCmd(ctx, repoPath, "git", "for-each-ref",
		"--sort=-committerdate",
		fmt.Sprintf("--count=%d", remoteCount),
		"--format=%(refname:short)\x1f%(objectname:short)\x1f%(contents:subject)\x1f%(authorname)",
		"refs/remotes/"+remoteName)

	var branches []model.BranchArc
	cacheHits := 0
	lastSpine := len(nodes) - 1
	seenRemote := map[string]bool{}
	prefix := remoteName + "/"

	// Dal başına değerlendirme (merge-base, rev-list, diff, merge-tree...) birbirinden bağımsız git çağrılarıdır; sıralı
	// çalıştırmak büyük depoda (Prometheus: ~40 uzak dal) ilk anlık görüntüyü ~4 sn uzatıyordu. Önce paralel (en fazla 6)
	// ısıtılır; aşağıdaki sıralı döngüdeki aynı çağrılar değerlendirme önbelleğinden gelir.
	warmed := map[string]bool{}
	if err == nil {
		var jobs []evalJob
		for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
			parts := strings.Split(line, "\x1f")
			if len(parts) < 4 || !strings.HasPrefix(parts[0], prefix) {
				continue
			}
			name := strings.TrimPrefix(parts[0], prefix)
			if name == "" || name == "HEAD" || name == defaultBranch || localByName[name] {
				continue
			}
			jobs = append(jobs, evalJob{ref: parts[0], sha: parts[1]})
			warmed[parts[0]] = true
		}
		warmEvalCache(ctx, repoPath, baseRef, baseTipSHA, jobs, nodes, shaToIdx, lastSpine)
	}

	if err == nil {
		for _, line := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parts := strings.Split(line, "\x1f")
			if len(parts) < 4 {
				continue
			}
			remoteRef := parts[0]
			remoteSHA := parts[1]
			subject := parts[2]
			author := strings.TrimSpace(parts[3])
			if !strings.HasPrefix(remoteRef, prefix) {
				continue
			}
			name := strings.TrimPrefix(remoteRef, prefix)
			if name == "" || name == "HEAD" || name == defaultBranch {
				continue
			}
			seenRemote[name] = true

			if archIdx, ok := mergedArchByName[name]; ok {
				mergedArches[archIdx].HasRemote = true
				mergedArches[archIdx].RemoteRef = remoteRef
				mergedArches[archIdx].OriginGone = true
			}

			if localByName[name] {
				continue
			}

			startIdx, baseSHA, aheadMain, behindMain, changed, conflict, baseOutside, hit := evaluateBranchVsBase(
				ctx, repoPath, baseRef, baseTipSHA, remoteRef, remoteSHA, nodes, shaToIdx, lastSpine,
			)
			if hit && !warmed[remoteRef] { // ısıtma turunun önbelleği "isabet" sayılmaz
				cacheHits++
			}

			var prPtr *model.PRStatus
			if prVal, ok := ghPRs[name]; ok {
				p := prVal
				prPtr = &p
				if p.Author != "" {
					author = p.Author
				}
			}
			mergedPR, isGHMerged := mergedPRs[name]
			// Yalnızca sonucu değiştirebiliyorsa hesapla (aşağıdaki koşul `isGHMerged || isSquash || aheadMain == 0`):
			// her uzak dal için bir `gh` ağ çağrısı yapmak anlık görüntüyü saniyelerce yavaşlatıyordu.
			isSquash := false
			if prPtr == nil && !isGHMerged && aheadMain != 0 {
				isSquash = isSquashMerged(ctx, repoPath, name, defaultBranch, baseRef)
			}

			// Kural A: Merge edilmiş uzak kalıntı dal (Madde 1 & 6)
			if (prPtr == nil && (isGHMerged || isSquash || aheadMain == 0)) || (prPtr != nil && prPtr.ReviewState == "MERGED") {
				if _, exists := mergedArchByName[name]; exists {
					continue
				}
				var mp *model.PRStatus
				if isGHMerged {
					p := mergedPR
					mp = &p
				} else if prPtr != nil && prPtr.ReviewState == "MERGED" {
					mp = prPtr
				}
				branches = append(branches, model.BranchArc{
					ID:              "remote-" + sanitizeID(name),
					Name:            name,
					Hemisphere:      "upper",
					State:           "merged",
					StartSpineIndex: startIdx,
					EndSpineIndex:   lastSpine,
					HistoryOnly:     true, // merge noktası omurgada bulunamadı: uydurma parabol çizilmez
					BaseSHA:         baseSHA,
					MergeSHA:        remoteSHA,
					HasRemote:       true,
					RemoteRef:       remoteRef,
					OriginGone:      true,
					PR:              mp,
					HasLocal:        false,
					LocalSHA:        remoteSHA,
					Author:          author,
					AheadMain:       aheadMain,
					BehindMain:      behindMain,
					LastCommitMsg:   subject,
					Conflict:        nil, // Birleşmiş dalda çakışma aranmaz
				})
				continue
			}

			// Kural B: Açık remote-only dal veya açık PR
			endIdx := startIdx + 2
			if endIdx > lastSpine {
				endIdx = lastSpine
			}
			if endIdx <= startIdx {
				endIdx = startIdx + 1
			}

			branches = append(branches, model.BranchArc{
				ID:                "remote-" + sanitizeID(name),
				Name:              name,
				Hemisphere:        "upper",
				State:             "open",
				StartSpineIndex:   startIdx,
				BaseOutsideWindow: baseOutside,
				EndSpineIndex:     endIdx,
				BaseSHA:           baseSHA,
				HasRemote:         true,
				RemoteRef:         remoteRef,
				PR:                prPtr,
				HasLocal:          false,
				LocalSHA:          remoteSHA,
				Author:            author,
				AheadMain:         aheadMain,
				BehindMain:        behindMain,
				LastCommitMsg:     subject,
				ChangedFiles:      changed,
				Conflict:          conflict,
			})
		}
	}

	// Henüz local fetch edilmemiş açık GitHub PR'larını da üst yarımküreye ekle
	for name, prVal := range ghPRs {
		if localByName[name] || seenRemote[name] || name == "" || name == defaultBranch {
			continue
		}
		p := prVal
		startIdx := lastSpine - 1
		if startIdx < 0 {
			startIdx = 0
		}
		endIdx := lastSpine + 1
		if endIdx <= startIdx {
			endIdx = startIdx + 1
		}
		branches = append(branches, model.BranchArc{
			ID:              "remote-" + sanitizeID(name),
			Name:            name,
			Hemisphere:      "upper",
			State:           "open",
			StartSpineIndex: startIdx,
			EndSpineIndex:   endIdx,
			BaseSHA:         nodes[startIdx].ShortSHA,
			HasRemote:       true,
			RemoteRef:       remoteName + "/" + name,
			HasLocal:        false,
			Author:          p.Author,
			PR:              &p,
			AheadMain:       1,
			LastCommitMsg:   p.Title,
		})
	}

	return branches, cacheHits
}
