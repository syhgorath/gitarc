package gitengine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitarc/internal/model"
)

func TestRunQueueLoopSerialPublishFirstOneByOne(t *testing.T) {
	var order []string
	mergedFirst := false
	now := time.Now()
	items := []model.QueueRunItem{
		{Position: 1, BranchID: "b1", Branch: "feat/one", PublishFirst: true, PublishTitle: "one"},
		{Position: 2, BranchID: "b2", Branch: "feat/two", PublishFirst: true, PublishTitle: "two"},
	}
	res := runQueueLoop(context.Background(), items, queueRunDeps{
		now:      func() time.Time { return now },
		sleep:    func(context.Context, time.Duration) bool { return true },
		poll:     time.Millisecond,
		wait:     time.Second,
		head:     func(id string) string { return "sha-" + id },
		progress: func(int, int) {},
		emit:     func(model.QueueRunEvent) {},
		publish: func(it model.QueueRunItem) (string, int, string, error) {
			if it.BranchID == "b2" && !mergedFirst {
				t.Fatalf("second branch MUST NOT be published before first branch is merged")
			}
			order = append(order, "pub:"+it.BranchID)
			return it.BranchID, 100 + it.Position, "sha-" + it.BranchID, nil
		},
		plan: func(id string) (model.QueueStepPlan, error) {
			return model.QueueStepPlan{Action: "merge", Branch: id, HeadSHA: "sha-" + id, CI: "SUCCESS", Fingerprint: "fp-" + id}, nil
		},
		apply: func(id, _ string) error {
			order = append(order, "merge:"+id)
			if id == "b1" {
				mergedFirst = true
			}
			return nil
		},
	})
	if res.Status != "completed" {
		t.Fatalf("expected completed, got %+v", res)
	}
	want := "pub:b1,merge:b1,pub:b2,merge:b2"
	if got := strings.Join(order, ","); got != want {
		t.Fatalf("order=%q want %q", got, want)
	}

	// Failure publishing first branch stops immediately without touching second branch.
	secondCalled := false
	resFail := runQueueLoop(context.Background(), items, queueRunDeps{
		now:      func() time.Time { return now },
		sleep:    func(context.Context, time.Duration) bool { return true },
		poll:     time.Millisecond,
		wait:     time.Second,
		head:     func(string) string { return "" },
		progress: func(int, int) {},
		emit:     func(model.QueueRunEvent) {},
		publish: func(it model.QueueRunItem) (string, int, string, error) {
			if it.BranchID == "b2" {
				secondCalled = true
			}
			return "", 0, "", os.ErrPermission
		},
	})
	if resFail.Status != "blocked" || secondCalled {
		t.Fatalf("expected immediate blocked stop without touching b2, got %+v secondCalled=%v", resFail, secondCalled)
	}
}

func TestRunQueueLoopCancelledRetriesOnceThenBlocks(t *testing.T) {
	now := time.Now()
	items := []model.QueueRunItem{{Position: 1, BranchID: "b1", Branch: "feat/x", PR: 11, HeadSHA: "aaa"}}

	// 1st CANCELLED retries once and succeeds when CI turns green.
	retries := 0
	plans := 0
	var gotRunIDs []string
	resOK := runQueueLoop(context.Background(), items, queueRunDeps{
		now:      func() time.Time { return now },
		sleep:    func(context.Context, time.Duration) bool { return true },
		poll:     time.Millisecond,
		wait:     time.Second,
		head:     func(string) string { return "aaa" },
		progress: func(int, int) {},
		emit:     func(model.QueueRunEvent) {},
		rerunCancelled: func(_ string, runIDs []string) error {
			retries++
			gotRunIDs = append([]string(nil), runIDs...)
			return nil
		},
		plan: func(string) (model.QueueStepPlan, error) {
			plans++
			if plans == 1 {
				return model.QueueStepPlan{Action: "blocked", CI: "CANCELLED", CancelledRunIDs: []string{"51297895062"}, Reason: "CI iptal edildi", HeadSHA: "aaa"}, nil
			}
			return model.QueueStepPlan{Action: "merge", CI: "SUCCESS", HeadSHA: "aaa", Fingerprint: "fp"}, nil
		},
		apply: func(string, string) error { return nil },
	})
	if resOK.Status != "completed" || retries != 1 || len(gotRunIDs) != 1 || gotRunIDs[0] != "51297895062" {
		t.Fatalf("expected 1 retry with run ID 51297895062 then completed, got %+v retries=%d ids=%v", resOK, retries, gotRunIDs)
	}

	// Persistent CANCELLED retries at most once then stops blocked.
	retries = 0
	resStop := runQueueLoop(context.Background(), items, queueRunDeps{
		now:      func() time.Time { return now },
		sleep:    func(context.Context, time.Duration) bool { return true },
		poll:     time.Millisecond,
		wait:     time.Second,
		head:     func(string) string { return "aaa" },
		progress: func(int, int) {},
		emit:     func(model.QueueRunEvent) {},
		rerunCancelled: func(string, []string) error {
			retries++
			return nil
		},
		plan: func(string) (model.QueueStepPlan, error) {
			return model.QueueStepPlan{Action: "blocked", CI: "CANCELLED", Reason: "CI iptal edildi", HeadSHA: "aaa"}, nil
		},
	})
	if resStop.Status != "blocked" || retries != 1 {
		t.Fatalf("persistent CANCELLED must retry once then block, got %+v retries=%d", resStop, retries)
	}

	// Rerun error must be surfaced in stop reason, never swallowed.
	resErr := runQueueLoop(context.Background(), items, queueRunDeps{
		now:      func() time.Time { return now },
		sleep:    func(context.Context, time.Duration) bool { return true },
		poll:     time.Millisecond,
		wait:     time.Second,
		head:     func(string) string { return "aaa" },
		progress: func(int, int) {},
		emit:     func(model.QueueRunEvent) {},
		rerunCancelled: func(string, []string) error {
			return os.ErrPermission
		},
		plan: func(string) (model.QueueStepPlan, error) {
			return model.QueueStepPlan{Action: "blocked", CI: "CANCELLED", Reason: "CI iptal edildi", HeadSHA: "aaa"}, nil
		},
	})
	if resErr.Status != "blocked" || !strings.Contains(resErr.Reason, "otomatik yeniden deneme başarısız") {
		t.Fatalf("rerun error must be surfaced in stop reason, got %+v", resErr)
	}

	// Real FAILURE must NEVER auto-retry.
	retries = 0
	resFail := runQueueLoop(context.Background(), items, queueRunDeps{
		now:      func() time.Time { return now },
		sleep:    func(context.Context, time.Duration) bool { return true },
		poll:     time.Millisecond,
		wait:     time.Second,
		head:     func(string) string { return "aaa" },
		progress: func(int, int) {},
		emit:     func(model.QueueRunEvent) {},
		rerunCancelled: func(string, []string) error {
			retries++
			return nil
		},
		plan: func(string) (model.QueueStepPlan, error) {
			return model.QueueStepPlan{Action: "blocked", CI: "FAILURE", Reason: "CI başarısız", HeadSHA: "aaa"}, nil
		},
	})
	if resFail.Status != "blocked" || retries != 0 {
		t.Fatalf("real FAILURE must never auto-retry, got %+v retries=%d", resFail, retries)
	}
}

func TestCancelledRunIDsExtractedFromRollupDetailsURL(t *testing.T) {
	checks := []ghRollupCheck{
		{Status: "COMPLETED", Conclusion: "SUCCESS", Name: "go (macos-latest)", WorkflowName: "ci", DetailsURL: "https://github.com/syhgorath/keylab/actions/runs/51297895062/job/158702298747"},
		{Status: "COMPLETED", Conclusion: "CANCELLED", Name: "esdeger", WorkflowName: "ci", DetailsURL: "https://github.com/syhgorath/keylab/actions/runs/51297895062/job/158702219837"},
		{Status: "COMPLETED", Conclusion: "CANCELLED", Name: "dup-job", WorkflowName: "ci", DetailsURL: "https://github.com/syhgorath/keylab/actions/runs/51297895062/job/999999999999"},
	}
	ids := cancelledRunIDs(checks)
	if len(ids) != 1 || ids[0] != "51297895062" {
		t.Fatalf("expected [51297895062], got %v", ids)
	}
	plan := decideQueueStep(model.QueueStepPlan{Mode: "live", Branch: "chore/temizlik-15", PR: 380}, queueStepInput{
		PRState:         "OPEN",
		CI:              rollupCIState(checks),
		CancelledChecks: cancelledCheckNames(checks),
		CancelledRunIDs: ids,
		Update:          model.BranchUpdatePlan{Status: "up_to_date", HeadSHA: "abc", BaseSHA: "def"},
	})
	if plan.Action != "blocked" || plan.CI != "CANCELLED" || len(plan.CancelledRunIDs) != 1 || plan.CancelledRunIDs[0] != "51297895062" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestPublishRunSerialModeSimulation(t *testing.T) {
	origPoll, origWait := queueRunPoll, queueRunWait
	queueRunPoll, queueRunWait = 5*time.Millisecond, 5*time.Second
	t.Cleanup(func() { queueRunPoll, queueRunWait = origPoll, origWait })

	mgr := NewManager("")
	plan, err := mgr.PublishPlan(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Publishable || len(plan.Items) == 0 {
		t.Fatalf("expected publishable local branch in simulation, got %+v", plan)
	}
	singlePlan, err := mgr.PublishPlan([]string{plan.Items[0].BranchID})
	if err != nil {
		t.Fatal(err)
	}
	res, err := mgr.PublishRunWithMode([]string{singlePlan.Items[0].BranchID}, singlePlan.Fingerprint, "serial")
	if err != nil {
		t.Fatalf("PublishRunWithMode(serial): %v", err)
	}
	if !res.Completed || !res.QueueStarted {
		t.Fatalf("expected serial pipeline to start, got %+v", res)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st, err := mgr.QueueRunStatus()
		if err != nil {
			t.Fatal(err)
		}
		if st != nil && st.Status != "running" {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("serial queue run did not finish in time")
}

func TestPrepareBranchForSerialPublishZeroTouchAndConflictStop(t *testing.T) {
	dir, git := newTempRepo(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "-b", "main", remote).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v\n%s", err, out)
	}
	git("remote", "add", "origin", remote)
	git("push", "-u", "origin", "main")

	// Clean branch feat/clean
	git("checkout", "-b", "feat/clean")
	if err := os.WriteFile(filepath.Join(dir, "clean.txt"), []byte("clean\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "clean.txt")
	git("commit", "-m", "clean change")

	// Conflicting branch feat/conflict
	git("checkout", "main")
	git("checkout", "-b", "feat/conflict")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("branch version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "README.md")
	git("commit", "-m", "conflict change")

	// Advance main on both README.md and an unrelated file.
	git("checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("main version\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main_extra.txt"), []byte("extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "README.md", "main_extra.txt")
	git("commit", "-m", "advance main")
	git("push", "origin", "main")

	// Leave a dirty file in active working tree to verify zero-touch.
	dirtyPath := filepath.Join(dir, "dirty.tmp")
	if err := os.WriteFile(dirtyPath, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := switchLive(t, dir)
	ctx := context.Background()

	if err := mgr.prepareBranchForSerialPublish(ctx, dir, "origin", "feat/clean"); err != nil {
		t.Fatalf("clean branch must merge origin/main cleanly in isolated worktree: %v", err)
	}
	// Verify dirty file untouched.
	gotDirty, err := os.ReadFile(dirtyPath)
	if err != nil || string(gotDirty) != "keep me\n" {
		t.Fatalf("working tree dirty file was touched: %q err=%v", string(gotDirty), err)
	}
	// Verify feat/clean now contains main_extra.txt (updated locally before PR open).
	if _, _, err := runCmd(ctx, dir, "git", "cat-file", "-e", "feat/clean:main_extra.txt"); err != nil {
		t.Fatalf("feat/clean should include main_extra.txt after serial pre-update: %v", err)
	}

	// Conflicting branch must fail cleanly with actionable Turkish error.
	if err := mgr.prepareBranchForSerialPublish(ctx, dir, "origin", "feat/conflict"); err == nil || !strings.Contains(err.Error(), "çakışıyor") {
		t.Fatalf("expected conflict error without opening PR, got: %v", err)
	}
}

func TestBuildLiveQueueStepPlanUsesKnownPRWhenSnapshotPRNil(t *testing.T) {
	isoHome(t)
	stub := newGHStub(t)
	dir, git := newGitHubLikeRepo(t)
	git("checkout", "-b", "chore/temizlik-18")
	if err := os.WriteFile(filepath.Join(dir, "x.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "x.txt")
	git("commit", "-m", "chore: x")
	git("push", "-u", "origin", "chore/temizlik-18")
	headSHA, _, _ := runCmd(context.Background(), dir, "git", "rev-parse", "HEAD")
	headSHA = strings.TrimSpace(headSHA)

	stub.set("pr_view", `{"state":"OPEN","isDraft":false,"headRefOid":"`+headSHA+`","reviewDecision":"","mergeable":"MERGEABLE","statusCheckRollup":[{"status":"COMPLETED","conclusion":"SUCCESS","name":"go","workflowName":"ci"}]}`, 0)

	b := model.BranchArc{ID: "local-chore-temizlik-18", Name: "chore/temizlik-18", State: "open", HasLocal: true, HasRemote: true, PR: nil}
	plan := buildLiveQueueStepPlanWithPR(context.Background(), dir, "main", "origin", b, 383)
	if plan.PR != 383 || plan.Action != "merge" {
		t.Fatalf("expected knownPR=383 to query gh pr view and plan merge, got %+v", plan)
	}
}

func TestBuildLiveQueueStepPlanWaitsOnTransientPRLookupFailure(t *testing.T) {
	isoHome(t)
	stub := newGHStub(t)
	dir, git := newGitHubLikeRepo(t)
	git("checkout", "-b", "chore/temizlik-99")
	if err := os.WriteFile(filepath.Join(dir, "y.txt"), []byte("y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "y.txt")
	git("commit", "-m", "chore: y")
	git("push", "-u", "origin", "chore/temizlik-99")

	b := model.BranchArc{ID: "local-chore-temizlik-99", Name: "chore/temizlik-99", State: "open", HasLocal: true, HasRemote: true, PR: nil}

	// Transient gh failure must wait, never falsely claim "bu dalın açık bir PR'ı yok".
	stub.set("pr_list_open", "network timeout", 1)
	planWait := buildLiveQueueStepPlanWithPR(context.Background(), dir, "main", "origin", b, 0)
	if planWait.Action != "wait" {
		t.Fatalf("transient gh failure must return wait, got %+v", planWait)
	}

	// Explicit empty result from GitHub legitimately blocks with no open PR.
	_ = os.Remove(filepath.Join(stub.dir, "pr_list_open.exit"))
	stub.set("pr_list_open", "[]", 0)
	planBlocked := buildLiveQueueStepPlanWithPR(context.Background(), dir, "main", "origin", b, 0)
	if planBlocked.Action != "blocked" || !strings.Contains(planBlocked.Reason, "açık bir PR'ı yok") {
		t.Fatalf("explicit empty PR list must block, got %+v", planBlocked)
	}
}
