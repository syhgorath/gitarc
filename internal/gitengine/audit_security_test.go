package gitengine

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gitarc/internal/model"
)

func TestSafeRepoPathBlocksTraversalAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("top-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	insideFile := filepath.Join(root, "ok.txt")
	if err := os.WriteFile(insideFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(root, "escape-link")
	_ = os.Symlink(secretFile, linkPath)

	if _, err := SafeRepoPath(root, "ok.txt"); err != nil {
		t.Fatalf("expected inside file to pass, got %v", err)
	}
	for _, bad := range []string{"../secret.txt", "../../etc/passwd", "/etc/passwd", "escape-link"} {
		if _, err := SafeRepoPath(root, bad); err == nil {
			t.Errorf("expected %q to be rejected by SafeRepoPath", bad)
		}
	}
}

func TestGetDiffCommitRejectsArgumentInjection(t *testing.T) {
	repo, _ := newTempRepo(t)
	mgr := NewManager(repo)
	targetFile := filepath.Join(t.TempDir(), "pwned.txt")

	_, err := mgr.GetDiff("--output="+targetFile, "commit")
	if err == nil {
		t.Fatalf("expected GetDiff(type=commit) to reject --output= flag")
	}
	if _, statErr := os.Stat(targetFile); statErr == nil {
		t.Fatalf("argument injection wrote file %s", targetFile)
	}
}

func TestDiscardWorkingTreeBlockedInTeamMode(t *testing.T) {
	repo, _ := newTempRepo(t)
	mgr := NewManager(repo)
	mgr.SetTeamMode(true)
	dirtyFile := filepath.Join(repo, "untracked.txt")
	if err := os.WriteFile(dirtyFile, []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := mgr.DiscardWorkingTree(); err == nil {
		t.Fatalf("expected DiscardWorkingTree to fail in team mode")
	}
	if _, err := os.Stat(dirtyFile); err != nil {
		t.Fatalf("expected untracked file to remain intact in team mode: %v", err)
	}
}

func TestApplyTagRunsToReleaseStatusPrioritizesFailureOverRunning(t *testing.T) {
	rel := &model.ReleaseStatus{Tag: "v0.10.10"}
	raw := `[
		{"workflowName":"Desktop","status":"in_progress","conclusion":"","url":"https://github.com/o/r/actions/runs/1"},
		{"workflowName":"CLI","status":"completed","conclusion":"failure","url":"https://github.com/o/r/actions/runs/2"}
	]`
	applyTagRunsToReleaseStatus(rel, raw)
	if rel.CIState != "FAILURE" {
		t.Fatalf("expected FAILURE to take precedence over RUNNING, got %q", rel.CIState)
	}
}

func TestQueueRunSimDoesNotBlockWhenHeadIsEmptyInSimulation(t *testing.T) {
	mgr := NewManager("")
	// Fix CI on br-open-422 and br-open-424 so simulation queue runs update -> merge cleanly
	if _, err := mgr.FixCI("br-open-422"); err != nil {
		t.Fatal(err)
	}
	plan, err := mgr.QueueRunPlan([]string{"br-open-422"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) == 0 || plan.Fingerprint == "" {
		t.Fatalf("expected ready sim queue plan, got %+v", plan)
	}
	if _, err := mgr.StartQueueRun([]string{"br-open-422"}, plan.Fingerprint); err != nil {
		t.Fatal(err)
	}
	// Wait briefly for simulation run to finish
	var st *model.QueueRun
	for i := 0; i < 50; i++ {
		st, err = mgr.QueueRunStatus()
		if err != nil {
			t.Fatal(err)
		}
		if st != nil && st.Status != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st == nil || st.Status == "blocked" {
		t.Fatalf("expected simulation queue run not to block on empty sim head, got %+v", st)
	}
}

func TestForbiddenReleaseEnvKeysRejected(t *testing.T) {
	repo, _ := newTempRepo(t)
	mgr := NewManager(repo)
	for _, key := range []string{"PATH", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "GIT_SSH_COMMAND"} {
		_, err := mgr.SaveReleaseConfig(model.ReleaseConfig{
			Mode: "run_script",
			Params: []model.ReleaseParam{
				{Key: key, Label: key, Type: "text"},
			},
		})
		if err == nil {
			t.Errorf("expected forbidden env key %q to be rejected", key)
		}
	}
}
