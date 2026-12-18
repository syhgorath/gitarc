package gitengine

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gitarc/internal/model"
)

// railRank orders environment rails from production (top = 0) down to development (bottom = 2).
func railRank(name string) int {
	n := strings.ToLower(strings.TrimSpace(name))
	switch n {
	case "main", "master", "production", "prod", "stable", "trunk":
		return 0
	case "beta", "staging", "stage", "rc", "next":
		return 1
	case "develop", "development", "dev", "alpha", "canary":
		return 2
	default:
		return 3
	}
}

func railTone(name string) string {
	switch railRank(name) {
	case 0:
		return "emerald"
	case 1:
		return "amber"
	case 2:
		return "purple"
	default:
		return "sky"
	}
}

// discoverEnvironmentRails picks the active rail plus any other long-lived rails (main, beta, develop, staging...).
// Returns nil if fewer than 2 environment rails exist (single-main repos stay completely clean).
func discoverEnvironmentRails(activeRail string, candidates []string) []string {
	seen := map[string]bool{}
	var rails []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		rails = append(rails, name)
	}
	add(activeRail)
	for _, c := range candidates {
		if c == activeRail || IsLongLivedBranch(c, activeRail) {
			add(c)
		}
	}
	if len(rails) < 2 {
		return nil
	}
	sort.Slice(rails, func(i, j int) bool {
		ri, rj := railRank(rails[i]), railRank(rails[j])
		if ri != rj {
			return ri < rj
		}
		return rails[i] < rails[j]
	})
	return rails
}

// filterOpenPRsForActiveRail isolates PRs by their GitHub baseRefName so PRs targeting `develop` never mix into `beta` or `main`.
func filterOpenPRsForActiveRail(allPRs map[string]model.PRStatus, activeRail string, rails []string) map[string]model.PRStatus {
	if len(allPRs) == 0 || len(rails) < 2 {
		return allPRs
	}
	railSet := map[string]bool{}
	for _, r := range rails {
		railSet[r] = true
	}
	filtered := make(map[string]model.PRStatus, len(allPRs))
	for head, pr := range allPRs {
		// If the PR explicitly targets another known environment rail, hide it from this rail's parabolas.
		if pr.BaseRef != "" && pr.BaseRef != activeRail && railSet[pr.BaseRef] {
			continue
		}
		// If the PR is a cross-rail promotion PR (e.g. develop -> beta), show it as a CrossRailLink bridge, not a normal branch parabola.
		if railSet[head] && pr.BaseRef == activeRail {
			continue
		}
		filtered[head] = pr
	}
	return filtered
}

func resolveRailRef(ctx context.Context, repoPath, remoteName, rail string) string {
	if _, _, err := runCmd(ctx, repoPath, "git", "show-ref", "--verify", "--quiet", "refs/heads/"+rail); err == nil {
		return rail
	}
	if remoteName != "" {
		rem := remoteName + "/" + rail
		if _, _, err := runCmd(ctx, repoPath, "git", "show-ref", "--verify", "--quiet", "refs/remotes/"+rem); err == nil {
			return rem
		}
	}
	return rail
}

// collectMultiRails gathers compact passive rail tracks and cross-rail merge/promotion bridges for 2.5D rendering.
func collectMultiRails(ctx context.Context, repoPath, remoteName, activeRail string, candidates []string, activeNodes []model.CommitNode, allOpenPRs map[string]model.PRStatus) ([]model.RailTrack, []model.CrossRailLink) {
	rails := discoverEnvironmentRails(activeRail, candidates)
	if len(rails) < 2 {
		return nil, nil
	}
	activeIdx := 0
	for i, r := range rails {
		if r == activeRail {
			activeIdx = i
			break
		}
	}
	activeRef := resolveRailRef(ctx, repoPath, remoteName, activeRail)

	// Count open PRs per target rail.
	prCountByBase := map[string]int{}
	for _, pr := range allOpenPRs {
		base := pr.BaseRef
		if base == "" {
			base = activeRail
		}
		prCountByBase[base]++
	}

	tracks := make([]model.RailTrack, 0, len(rails))
	var links []model.CrossRailLink
	seenLink := map[string]bool{}
	addLink := func(l model.CrossRailLink) {
		if seenLink[l.ID] {
			return
		}
		seenLink[l.ID] = true
		links = append(links, l)
	}

	// 1. Open promotion PRs between rails (e.g. develop -> beta, beta -> main).
	railSet := map[string]bool{}
	for _, r := range rails {
		railSet[r] = true
	}
	for head, pr := range allOpenPRs {
		if !railSet[head] || !railSet[pr.BaseRef] || head == pr.BaseRef {
			continue
		}
		if pr.BaseRef == activeRail {
			addLink(model.CrossRailLink{
				ID:        fmt.Sprintf("pr-%d-%s-%s", pr.Number, head, pr.BaseRef),
				FromRail:  head,
				ToRail:    pr.BaseRef,
				Direction: "incoming",
				State:     "open_pr",
				PRNumber:  pr.Number,
				Label:     fmt.Sprintf("PR #%d · %s → %s", pr.Number, head, pr.BaseRef),
			})
		} else if head == activeRail {
			addLink(model.CrossRailLink{
				ID:        fmt.Sprintf("pr-%d-%s-%s", pr.Number, head, pr.BaseRef),
				FromRail:  head,
				ToRail:    pr.BaseRef,
				Direction: "outgoing",
				State:     "open_pr",
				PRNumber:  pr.Number,
				Label:     fmt.Sprintf("PR #%d · %s → %s", pr.Number, head, pr.BaseRef),
			})
		}
	}

	// 2. Build each track and detect recent git merge bridges between active and passive rails.
	for i, r := range rails {
		pos := "active"
		if i < activeIdx {
			pos = "above"
		} else if i > activeIdx {
			pos = "below"
		}
		track := model.RailTrack{
			Name:     r,
			Active:   r == activeRail,
			Position: pos,
			Tone:     railTone(r),
			OpenPRs:  prCountByBase[r],
		}
		if r == activeRail {
			tracks = append(tracks, track)
			continue
		}

		pRef := resolveRailRef(ctx, repoPath, remoteName, r)
		// Ahead/behind relative to active rail.
		if abOut, _, err := runCmd(ctx, repoPath, "git", "rev-list", "--left-right", "--count", activeRef+"..."+pRef); err == nil {
			parts := strings.Fields(strings.TrimSpace(abOut))
			if len(parts) == 2 {
				track.BehindBase, _ = strconv.Atoi(parts[0])
				track.AheadBase, _ = strconv.Atoi(parts[1])
			}
		}

		// Up to 8 compact nodes for the passive rail.
		if logOut, _, err := runCmd(ctx, repoPath, "git", "log", pRef, "-n", "8", "--first-parent", "--format=%H%x1f%h%x1f%s%x1f%P"); err == nil {
			var pNodes []model.CommitNode
			var pMergeSecondParents []struct{ mergeShort, parent2 string }
			for _, line := range strings.Split(strings.TrimSpace(logOut), "\n") {
				if strings.TrimSpace(line) == "" {
					continue
				}
				f := strings.Split(line, "\x1f")
				if len(f) < 4 {
					continue
				}
				pNodes = append(pNodes, model.CommitNode{
					SHA:      strings.TrimSpace(f[0]),
					ShortSHA: strings.TrimSpace(f[1]),
					Subject:  strings.TrimSpace(f[2]),
				})
				parents := strings.Fields(strings.TrimSpace(f[3]))
				if len(parents) >= 2 {
					pMergeSecondParents = append(pMergeSecondParents, struct{ mergeShort, parent2 string }{
						mergeShort: strings.TrimSpace(f[1]),
						parent2:    parents[1],
					})
				}
			}
			// Reverse to chronological left-to-right order.
			for a, b := 0, len(pNodes)-1; a < b; a, b = a+1, b-1 {
				pNodes[a], pNodes[b] = pNodes[b], pNodes[a]
			}
			for idx := range pNodes {
				pNodes[idx].SpineIndex = idx
			}
			track.Nodes = pNodes

			// Detect outgoing merges (activeRail merged into passive rail r).
			outCount := 0
			for _, pm := range pMergeSecondParents {
				if outCount >= 2 {
					break
				}
				if _, _, err := runCmd(ctx, repoPath, "git", "merge-base", "--is-ancestor", pm.parent2, activeRef); err == nil {
					shortP2 := pm.parent2
					if len(shortP2) > 7 {
						shortP2 = shortP2[:7]
					}
					addLink(model.CrossRailLink{
						ID:        fmt.Sprintf("merge-out-%s-%s-%s", activeRail, r, pm.mergeShort),
						FromRail:  activeRail,
						ToRail:    r,
						FromSHA:   shortP2,
						ToSHA:     pm.mergeShort,
						Direction: "outgoing",
						State:     "merged",
						Label:     fmt.Sprintf("%s → %s", activeRail, r),
					})
					outCount++
				}
			}
		}

		// Detect incoming merges (passive rail r merged into activeRail).
		if logOut, _, err := runCmd(ctx, repoPath, "git", "log", activeRef, "-n", "12", "--first-parent", "--merges", "--format=%h%x1f%P"); err == nil {
			inCount := 0
			for _, line := range strings.Split(strings.TrimSpace(logOut), "\n") {
				if inCount >= 2 || strings.TrimSpace(line) == "" {
					continue
				}
				f := strings.Split(line, "\x1f")
				if len(f) < 2 {
					continue
				}
				parents := strings.Fields(strings.TrimSpace(f[1]))
				if len(parents) < 2 {
					continue
				}
				p2 := parents[1]
				if _, _, err := runCmd(ctx, repoPath, "git", "merge-base", "--is-ancestor", p2, pRef); err == nil {
					shortP2 := p2
					if len(shortP2) > 7 {
						shortP2 = shortP2[:7]
					}
					addLink(model.CrossRailLink{
						ID:        fmt.Sprintf("merge-in-%s-%s-%s", r, activeRail, strings.TrimSpace(f[0])),
						FromRail:  r,
						ToRail:    activeRail,
						FromSHA:   shortP2,
						ToSHA:     strings.TrimSpace(f[0]),
						Direction: "incoming",
						State:     "merged",
						Label:     fmt.Sprintf("%s → %s", r, activeRail),
					})
					inCount++
				}
			}
		}

		tracks = append(tracks, track)
	}

	return tracks, links
}

// simEnterpriseTracks provides a 3-layer 2.5D demo (main / beta / develop) for the Enterprise simulation workspace.
func simEnterpriseTracks(repo model.RepoMeta, nodes []model.CommitNode) ([]model.RailTrack, []model.CrossRailLink) {
	if repo.ID != "sim-enterprise" || len(nodes) < 4 {
		return nil, nil
	}
	tracks := []model.RailTrack{
		{
			Name: "main", Position: "above", Tone: "emerald", BehindBase: 2, OpenPRs: 1,
			Nodes: []model.CommitNode{
				{ShortSHA: "m101a2b", Subject: "release: v3.2.0", SpineIndex: 0},
				{ShortSHA: "m204c3d", Subject: "hotfix: tls cipher", SpineIndex: 1},
				{ShortSHA: "m309e4f", Subject: "Merge beta -> main", SpineIndex: 2},
				{ShortSHA: "m412f5a", Subject: "release: v3.3.0", SpineIndex: 3},
			},
		},
		{Name: repo.DefaultBranch, Active: true, Position: "active", Tone: "amber", OpenPRs: 3},
		{
			Name: "develop", Position: "below", Tone: "purple", AheadBase: 4, OpenPRs: 5,
			Nodes: []model.CommitNode{
				{ShortSHA: "d108a11", Subject: "feat: oauth pkce", SpineIndex: 0},
				{ShortSHA: "d219b22", Subject: "feat: audit stream", SpineIndex: 1},
				{ShortSHA: "d327c33", Subject: "fix: worker pool", SpineIndex: 2},
				{ShortSHA: "d441d44", Subject: "feat: rate limiter", SpineIndex: 3},
			},
		},
	}
	links := []model.CrossRailLink{
		{
			ID: "sim-in-dev", FromRail: "develop", ToRail: repo.DefaultBranch,
			FromSHA: "d219b22", ToSHA: nodes[len(nodes)/2].ShortSHA,
			Direction: "incoming", State: "merged", Label: "develop → " + repo.DefaultBranch,
		},
		{
			ID: "sim-out-main", FromRail: repo.DefaultBranch, ToRail: "main",
			FromSHA: nodes[len(nodes)-2].ShortSHA, ToSHA: "m412f5a",
			Direction: "outgoing", State: "open_pr", PRNumber: 512, Label: "PR #512 · " + repo.DefaultBranch + " → main",
		},
	}
	return tracks, links
}
