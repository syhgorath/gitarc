package gitengine

import (
	"fmt"
	"strings"
	"testing"
)

func TestQueueLimitsPerProjectIsolationAndValidation(t *testing.T) {
	dirA, _ := newTempRepo(t)
	dirB, _ := newTempRepo(t)
	mgr := NewManager(dirA)
	if _, err := mgr.AddProject(dirB, "repo-b"); err != nil {
		t.Fatal(err)
	}

	// Switch back to repo A and set 50 / 30.
	snap0, err := mgr.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	var idA, idB string
	for _, r := range snap0.Repos {
		if sameRepoPath(r.Path, dirA) {
			idA = r.ID
		}
		if sameRepoPath(r.Path, dirB) {
			idB = r.ID
		}
	}
	if idA == "" || idB == "" {
		t.Fatalf("missing repo IDs: A=%q B=%q", idA, idB)
	}
	if _, err := mgr.SwitchRepo(idA); err != nil {
		t.Fatal(err)
	}

	snapA, err := mgr.SetQueueLimits(50, 30)
	if err != nil {
		t.Fatalf("SetQueueLimits(50,30): %v", err)
	}
	if snapA.Repo.QueueFetchLimit != 50 || snapA.Repo.QueueBatchSize != 30 {
		t.Fatalf("expected 50/30 on repo A, got %d/%d", snapA.Repo.QueueFetchLimit, snapA.Repo.QueueBatchSize)
	}

	// Clamping batchSize > fetchLimit.
	clamped, err := mgr.SetQueueLimits(30, 100)
	if err != nil {
		t.Fatalf("SetQueueLimits clamp: %v", err)
	}
	if clamped.Repo.QueueFetchLimit != 30 || clamped.Repo.QueueBatchSize != 30 {
		t.Fatalf("expected 30/30 clamped, got %d/%d", clamped.Repo.QueueFetchLimit, clamped.Repo.QueueBatchSize)
	}

	// Invalid values rejected.
	if _, err := mgr.SetQueueLimits(25, 20); err == nil {
		t.Fatal("must reject invalid fetchLimit=25")
	}
	if _, err := mgr.SetQueueLimits(50, 15); err == nil {
		t.Fatal("must reject invalid batchSize=15")
	}

	// Repo B must remain isolated at default 20 / 20.
	snapB, err := mgr.SwitchRepo(idB)
	if err != nil {
		t.Fatal(err)
	}
	if snapB.Repo.QueueFetchLimit != 20 || snapB.Repo.QueueBatchSize != 20 {
		t.Fatalf("expected default 20/20 on repo B, got %d/%d", snapB.Repo.QueueFetchLimit, snapB.Repo.QueueBatchSize)
	}

	// Sim mode parity.
	sim := NewManager("sim")
	sSnap, err := sim.SetQueueLimits(100, 50)
	if err != nil {
		t.Fatalf("sim SetQueueLimits: %v", err)
	}
	if sSnap.Repo.QueueFetchLimit != 100 || sSnap.Repo.QueueBatchSize != 50 {
		t.Fatalf("expected sim 100/50, got %d/%d", sSnap.Repo.QueueFetchLimit, sSnap.Repo.QueueBatchSize)
	}
}

func TestQueueFetchLimitPassedToGH(t *testing.T) {
	dir, _ := newGitHubLikeRepo(t)
	gh := newGHStub(t)
	gh.set("pr_list_open", "[]", 0)
	gh.set("pr_list_merged", "[]", 0)
	gh.set("api_protection_get", `{}`, 1)
	gh.set("api_rulesets", `[]`, 0)

	mgr := NewManager(dir)
	if _, err := mgr.SetQueueLimits(50, 20); err != nil {
		t.Fatal(err)
	}
	InvalidateGHCache(dir)
	if _, err := fetchGHPRs(t.Context(), dir); err != nil {
		t.Fatalf("fetchGHPRs: %v", err)
	}
	if !gh.called("pr list", "--state open", fmt.Sprintf("--limit %d", 50)) {
		t.Fatalf("expected gh pr list --limit 50; calls:\n%s", strings.Join(gh.calls(), "\n"))
	}
}
