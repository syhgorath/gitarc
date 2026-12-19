package gitengine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"gitarc/internal/model"
)

func TestDiscoverEnvironmentRailsAndPRIsolation(t *testing.T) {
	// Single-main repo must return nil (no clutter)
	if got := discoverEnvironmentRails("main", []string{"main", "feat/x"}); len(got) != 0 {
		t.Fatalf("single-rail repo should return nil, got %v", got)
	}

	// 3-rail repo orders main -> beta -> develop
	rails := discoverEnvironmentRails("beta", []string{"develop", "main", "beta", "feat/login"})
	if len(rails) != 3 || rails[0] != "main" || rails[1] != "beta" || rails[2] != "develop" {
		t.Fatalf("expected [main beta develop], got %v", rails)
	}

	allPRs := map[string]model.PRStatus{
		"feat/beta-ui":   {Number: 10, BaseRef: "beta"},
		"feat/dev-api":   {Number: 11, BaseRef: "develop"},
		"develop":        {Number: 12, BaseRef: "beta"}, // promotion PR -> bridge, not normal parabola
		"hotfix/prod-db": {Number: 13, BaseRef: "main"},
	}

	betaPRs := filterOpenPRsForActiveRail(allPRs, "beta", rails)
	if len(betaPRs) != 2 || betaPRs["feat/beta-ui"].Number != 10 || betaPRs["develop"].Number != 12 {
		t.Fatalf("beta rail must include both feature PRs and incoming promotion PRs targeting beta, got: %+v", betaPRs)
	}

	devPRs := filterOpenPRsForActiveRail(allPRs, "develop", rails)
	if len(devPRs) != 1 || devPRs["feat/dev-api"].Number != 11 {
		t.Fatalf("develop rail must only include PRs targeting develop, got: %+v", devPRs)
	}

	// Home Assistant style repo: current ranks above next; numeric/docs archive branches are excluded from environment rails.
	haRails := discoverEnvironmentRails("current", []string{"current", "next", "20239", "2025.2", "2026.10", "release-notes-spellcheck"})
	if len(haRails) != 2 || haRails[0] != "current" || haRails[1] != "next" {
		t.Fatalf("expected [current next], got %v", haRails)
	}
	haPRs := map[string]model.PRStatus{
		"bambu-lab-rack": {Number: 52001, BaseRef: "next"},
		"docs-fix":       {Number: 52002, BaseRef: "current"},
		"next":           {Number: 52003, BaseRef: "current"},
	}
	otherHeads := otherRailPRHeads(haPRs, "current", haRails)
	if !otherHeads["bambu-lab-rack"] || otherHeads["docs-fix"] || otherHeads["next"] {
		t.Fatalf("otherRailPRHeads should only flag non-rail PR heads targeting another rail, got: %+v", otherHeads)
	}
}

func TestCollectMultiRailsBuildsPassiveTracksAndCrossRailLinks(t *testing.T) {
	dir, run := newTempRepo(t)

	// Create beta and develop branches from main
	run("branch", "beta")
	run("checkout", "-b", "develop")
	if err := os.WriteFile(filepath.Join(dir, "dev.txt"), []byte("dev work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "dev.txt")
	run("commit", "-qm", "feat: dev feature")

	// Merge develop into beta with a real merge commit (--no-ff)
	run("checkout", "beta")
	run("merge", "--no-ff", "develop", "-m", "Merge develop into beta")

	allPRs := map[string]model.PRStatus{
		"beta":         {Number: 42, BaseRef: "main", Title: "Promote beta to main"},
		"feat/dev-one": {Number: 43, BaseRef: "develop", Title: "Dev PR"},
	}
	tracks, links := collectMultiRails(context.Background(), dir, "", "beta", []string{"main", "beta", "develop"}, nil, allPRs)
	if len(tracks) != 3 {
		t.Fatalf("expected 3 tracks (main, beta, develop), got %d: %+v", len(tracks), tracks)
	}
	if tracks[0].Name != "main" || tracks[0].Position != "above" {
		t.Fatalf("expected main above beta, got %+v", tracks[0])
	}
	if tracks[1].Name != "beta" || !tracks[1].Active || tracks[1].Position != "active" {
		t.Fatalf("expected beta active, got %+v", tracks[1])
	}
	if tracks[2].Name != "develop" || tracks[2].Position != "below" || tracks[2].OpenPRs != 1 {
		t.Fatalf("expected develop below with 1 open PR, got %+v", tracks[2])
	}

	var hasIncomingMerge, hasOutgoingPR bool
	for _, lk := range links {
		if lk.FromRail == "develop" && lk.ToRail == "beta" && lk.Direction == "incoming" && lk.State == "merged" {
			hasIncomingMerge = true
		}
		if lk.FromRail == "beta" && lk.ToRail == "main" && lk.Direction == "outgoing" && lk.State == "open_pr" && lk.PRNumber == 42 {
			hasOutgoingPR = true
		}
	}
	if !hasIncomingMerge || !hasOutgoingPR {
		t.Fatalf("expected incoming develop->beta merge and outgoing beta->main PR #42, got links: %+v", links)
	}
}

func TestCollectMultiRailsIgnoresSharedHistoryMerges(t *testing.T) {
	dir, run := newTempRepo(t)

	// Create a feature merge on main BEFORE beta is branched from main.
	run("checkout", "-b", "feat/old")
	if err := os.WriteFile(filepath.Join(dir, "old.txt"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "old.txt")
	run("commit", "-qm", "feat: old")
	run("checkout", "main")
	run("merge", "--no-ff", "feat/old", "-m", "Merge pull request #1 from feat/old")

	// Now branch beta from main (same shared history).
	run("branch", "beta")

	_, links := collectMultiRails(context.Background(), dir, "", "beta", []string{"main", "beta"}, nil, nil)
	if len(links) != 0 {
		t.Fatalf("freshly branched beta shares history with main and must produce 0 cross-rail bridges, got: %+v", links)
	}
}

func TestCreateChannelLiveAndValidation(t *testing.T) {
	dir, _ := newTempRepo(t)
	mgr := NewManager(dir)

	// Reject non-long-lived names
	if _, err := mgr.CreateChannel("feat/random"); err == nil {
		t.Fatalf("expected CreateChannel to reject non-long-lived branch name")
	}

	// Create beta channel cleanly without changing HEAD
	snap, err := mgr.CreateChannel("beta")
	if err != nil {
		t.Fatalf("CreateChannel(beta) failed: %v", err)
	}
	if snap.Repo.CurrentBranch != "main" {
		t.Fatalf("CreateChannel must not switch HEAD; expected main, got %q", snap.Repo.CurrentBranch)
	}
	if len(snap.Repo.Tracks) < 2 {
		t.Fatalf("expected at least 2 rail tracks (main + beta), got %+v", snap.Repo.Tracks)
	}

	// Duplicate channel must fail
	if _, err := mgr.CreateChannel("beta"); err == nil {
		t.Fatalf("expected duplicate CreateChannel(beta) to fail")
	}
}

func TestRemoteOnlyLongLivedRailDiscoveredAndSelectable(t *testing.T) {
	// Bare origin with main + beta, cloned into a second machine that only has local main + origin/beta.
	bare := t.TempDir()
	runIn := func(dir string, args ...string) {
		t.Helper()
		if out, _, err := runCmd(context.Background(), dir, "git", args...); err != nil {
			t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
		}
	}
	runIn(bare, "init", "--bare", "-b", "main")

	seed, runSeed := newTempRepo(t)
	runSeed("remote", "add", "origin", bare)
	runSeed("push", "-u", "origin", "main")
	runSeed("branch", "beta")
	runSeed("push", "-u", "origin", "beta")

	cloneDir := filepath.Join(t.TempDir(), "win-clone")
	runIn(filepath.Dir(cloneDir), "clone", bare, cloneDir)
	_ = seed

	// Clone only has local main, NOT local beta.
	if localBranchExists(context.Background(), cloneDir, "beta") {
		t.Fatalf("precondition failed: fresh clone should not have local beta")
	}

	cands := baseCandidates(context.Background(), cloneDir, "main")
	rails := discoverEnvironmentRails("main", cands)
	if len(rails) != 2 || rails[0] != "main" || rails[1] != "beta" {
		t.Fatalf("expected remote-only origin/beta to be discovered in rails, got cands=%v rails=%v", cands, rails)
	}

	mgr := NewManager(cloneDir)
	snap, err := mgr.SetBaseBranch("beta")
	if err != nil {
		t.Fatalf("SetBaseBranch(beta) on remote-only branch failed: %v", err)
	}
	if snap.Repo.DefaultBranch != "beta" {
		t.Fatalf("expected active default branch beta, got %q", snap.Repo.DefaultBranch)
	}
	if !localBranchExists(context.Background(), cloneDir, "beta") {
		t.Fatalf("expected SetBaseBranch to auto-create local tracking branch beta")
	}
}

func TestUpdateChannelPersistenceAndValidation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	mgr := NewManager("")
	if got := mgr.UpdateChannel(); got != "stable" {
		t.Fatalf("default update channel must be stable, got %q", got)
	}
	if _, err := mgr.SetUpdateChannel("nightly"); err == nil {
		t.Fatalf("expected invalid channel to be rejected")
	}
	ch, err := mgr.SetUpdateChannel("beta")
	if err != nil || ch != "beta" {
		t.Fatalf("SetUpdateChannel(beta) failed: ch=%q err=%v", ch, err)
	}
	if got := mgr.UpdateChannel(); got != "beta" {
		t.Fatalf("expected persisted channel beta, got %q", got)
	}
	ch, err = mgr.SetUpdateChannel("stable")
	if err != nil || ch != "stable" || mgr.UpdateChannel() != "stable" {
		t.Fatalf("SetUpdateChannel(stable) failed: ch=%q err=%v", ch, err)
	}
}
