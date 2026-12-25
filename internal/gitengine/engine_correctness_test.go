package gitengine

import (
	"context"
	"strings"
	"testing"
	"time"

	"gitarc/internal/model"
)

func TestLogContainsBranchMergeRejectsShortSubstrings(t *testing.T) {
	logSample := strings.Join([]string{
		"abc1234 fix: typo in docs",
		"def5678 feat(ui): add button",
		"ghi9012 chore(ci): update cache",
		"jkl3456 Merge pull request #5 from acme/fix/nested",
		"mno7890 Merge branch 'other-api'",
		"pqr1234 Merge branch 'fix'",
		"stu5678 Merge pull request #9 from acme/beta",
		"vwx9012 Merge remote-tracking branch 'origin/release-1'",
	}, "\n")

	for _, no := range []string{"ui", "ci", "api", "doc", "nested"} {
		if logContainsBranchMerge(logSample, no) {
			t.Errorf("expected logContainsBranchMerge(%q) == false", no)
		}
	}
	for _, yes := range []string{"fix", "beta", "release-1"} {
		if !logContainsBranchMerge(logSample, yes) {
			t.Errorf("expected logContainsBranchMerge(%q) == true", yes)
		}
	}
}

func TestRollupCIStateDoesNotTreatAllSkippedAsSuccess(t *testing.T) {
	onlySkipped := []ghRollupCheck{
		{Status: "COMPLETED", Conclusion: "SKIPPED"},
		{Status: "COMPLETED", Conclusion: "NEUTRAL"},
	}
	if got := rollupCIState(onlySkipped); got != "UNKNOWN" {
		t.Fatalf("all SKIPPED/NEUTRAL checks must be UNKNOWN, got %q", got)
	}
	withRealSuccess := []ghRollupCheck{
		{Status: "COMPLETED", Conclusion: "SKIPPED"},
		{Status: "COMPLETED", Conclusion: "SUCCESS"},
	}
	if got := rollupCIState(withRealSuccess); got != "SUCCESS" {
		t.Fatalf("SKIPPED + real SUCCESS check must be SUCCESS, got %q", got)
	}
}

func TestRunQueueLoopDoesNotCountClosedOrDeletedAsMerged(t *testing.T) {
	makeDeps := func(reason string) (queueRunDeps, *[]model.QueueRunEvent) {
		var events []model.QueueRunEvent
		now := time.Now()
		d := queueRunDeps{
			now:      func() time.Time { return now },
			sleep:    func(context.Context, time.Duration) bool { return true },
			poll:     time.Millisecond,
			wait:     time.Second,
			head:     func(string) string { return "aaa1111" },
			plan:     func(string) (model.QueueStepPlan, error) { return model.QueueStepPlan{Action: "blocked", Reason: reason, HeadSHA: "aaa1111"}, nil },
			apply:    func(string, string) error { return nil },
			progress: func(int, int) {},
			emit:     func(ev model.QueueRunEvent) { events = append(events, ev) },
		}
		return d, &events
	}
	items := []model.QueueRunItem{{BranchID: "b1", Branch: "feat/x", PR: 10, HeadSHA: "aaa1111"}}

	for _, amb := range []string{"dal açık değil (birleşmiş ya da silinmiş)", "PR açık değil (CLOSED)"} {
		d, _ := makeDeps(amb)
		res := runQueueLoop(context.Background(), items, d)
		if res.Status != "blocked" {
			t.Fatalf("%q must stop with blocked, got %+v", amb, res)
		}
	}
	dMerged, _ := makeDeps("PR açık değil (MERGED)")
	resMerged := runQueueLoop(context.Background(), items, dMerged)
	if resMerged.Status != "completed" {
		t.Fatalf("explicit MERGED reason must skip and finish completed, got %+v", resMerged)
	}
}

func TestApplyWindowResolutionPreservesEmptyCustom(t *testing.T) {
	raw := "keep-top\n1\n2\n3\n4\n5\n6\n7\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> feat\n8\n9\n10\n11\n12\n13\n14\nkeep-bottom\n"
	got := applyWindowResolution(raw, "custom", "", true)
	if strings.Contains(got, "ours") || strings.Contains(got, "theirs") || strings.Contains(got, "<<<<<<<") {
		t.Fatalf("explicit empty custom resolution must not fall back to union, got: %q", got)
	}
	if !strings.Contains(got, "keep-top") || !strings.Contains(got, "keep-bottom") {
		t.Fatalf("lines outside the conflict window must stay intact, got: %q", got)
	}
}

func TestBGStateKeyedByDefaultBranchAndPreservesProtectionOnUnknown(t *testing.T) {
	dir := t.TempDir()
	st := bgFor(dir)
	st.mu.Lock()
	st.switchDefaultBranchLocked("main")
	st.data.protectionState = "active"
	st.data.protectionSummary = "protected"
	st.data.mainCI = &model.MainCIStatus{State: "SUCCESS", Branch: "main"}
	changed := st.switchDefaultBranchLocked("beta")
	if !changed {
		t.Fatal("expected branchChanged=true when switching main -> beta")
	}
	if st.data.mainCI != nil || st.data.protectionState != "" {
		t.Fatalf("switching default branch must isolate branch cache, got mainCI=%+v prot=%q", st.data.mainCI, st.data.protectionState)
	}
	st.switchDefaultBranchLocked("main")
	if st.data.protectionState != "active" || st.data.mainCI == nil || st.data.mainCI.Branch != "main" {
		t.Fatalf("switching back to main must restore main cache, got mainCI=%+v prot=%q", st.data.mainCI, st.data.protectionState)
	}
	st.mu.Unlock()

	InvalidateGHCache(dir)
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.byBranch != nil {
		t.Fatalf("InvalidateGHCache must clear byBranch map")
	}
}

func TestSimCheckoutMainAndCompanionPromote(t *testing.T) {
	mgr := NewManager("")
	snap, err := mgr.CheckoutBranch("main")
	if err != nil {
		t.Fatalf("CheckoutBranch(main) in sim must succeed: %v", err)
	}
	if snap.Repo.CurrentBranch != "main" {
		t.Fatalf("expected CurrentBranch=main, got %q", snap.Repo.CurrentBranch)
	}

	// Inject a companion local branch referencing an existing upper PR branch.
	mgr.mu.Lock()
	var parentName string
	for _, b := range mgr.simRepo.branches {
		if b.Hemisphere == "upper" && b.PR != nil && b.State == "open" {
			parentName = b.Name
			break
		}
	}
	if parentName == "" {
		mgr.mu.Unlock()
		t.Fatal("expected an open upper PR branch in simulation")
	}
	beforePRCount := 0
	for _, b := range mgr.simRepo.branches {
		if b.PR != nil {
			beforePRCount++
		}
	}
	mgr.simRepo.branches = append(mgr.simRepo.branches, model.BranchArc{
		ID:           "local-companion-test",
		Name:         parentName + " (yerel)",
		ParentBranch: parentName,
		Hemisphere:   "lower",
		State:        "open",
		HasLocal:     true,
	})
	mgr.mu.Unlock()

	after, err := mgr.PromoteBranch("local-companion-test")
	if err != nil {
		t.Fatalf("PromoteBranch companion failed: %v", err)
	}
	afterPRCount := 0
	for _, b := range after.Branches {
		if b.ID == "local-companion-test" {
			t.Fatal("companion card should be merged into parent and removed after promote")
		}
		if b.PR != nil {
			afterPRCount++
		}
	}
	if afterPRCount != beforePRCount {
		t.Fatalf("companion promote must not create a bogus new PR (%d -> %d)", beforePRCount, afterPRCount)
	}
}
