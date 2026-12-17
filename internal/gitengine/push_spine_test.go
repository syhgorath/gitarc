package gitengine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPushSpineLivePushesLocalMainCommitsAndEnforcesGuards(t *testing.T) {
	dir, run := newGitHubLikeRepo(t)
	mgr := switchLive(t, dir)

	// 1. Ahead == 0 -> refused
	if _, err := mgr.PushSpine(); err == nil {
		t.Fatal("expected error when main has 0 commits ahead of origin/main")
	}

	// 2. Add 2 local commits directly on main
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run("add", name)
		run("commit", "-qm", "feat: add "+name)
	}

	// 2b. Snapshot must expose local-spine-unpushed parabolic arc with both commits listed
	preSnap, err := mgr.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	var foundArc bool
	for _, b := range preSnap.Branches {
		if b.ID == "local-spine-unpushed" {
			foundArc = true
			if b.AheadMain != 2 || len(b.UnpushedList) != 2 || b.Prunable {
				t.Fatalf("unexpected local-spine-unpushed arc: %+v", b)
			}
		}
	}
	if !foundArc {
		t.Fatal("expected local-spine-unpushed parabolic arc when main is ahead of origin/main")
	}

	// 3. Team mode blocks direct spine push
	mgr.SetTeamMode(true)
	if _, err := mgr.PushSpine(); err == nil || !strings.Contains(err.Error(), "Team Server") {
		t.Fatalf("expected Team Server block, got %v", err)
	}
	mgr.SetTeamMode(false)

	// 4. Push succeeds and resets Ahead to 0
	snap, err := mgr.PushSpine()
	if err != nil {
		t.Fatalf("PushSpine failed: %v", err)
	}
	if snap.Repo.Ahead != 0 {
		t.Fatalf("expected Ahead=0 after PushSpine, got %d", snap.Repo.Ahead)
	}
	if isoGit(t, dir, "rev-parse", "main") != isoGit(t, dir, "rev-parse", "origin/main") {
		t.Fatal("origin/main did not advance to local main")
	}
}

func TestPushSpineSimulationGuards(t *testing.T) {
	mgr := NewManager("")
	mgr.mu.Lock()
	mgr.simRepo.repo.Ahead = 2
	mgr.simRepo.repo.Behind = 0
	mgr.simRepo.repo.BranchProtected = true
	mgr.mu.Unlock()

	if _, err := mgr.PushSpine(); err == nil || !strings.Contains(err.Error(), "koruma") {
		t.Fatalf("expected protection error, got %v", err)
	}

	mgr.mu.Lock()
	mgr.simRepo.repo.BranchProtected = false
	mgr.mu.Unlock()

	snap, err := mgr.PushSpine()
	if err != nil {
		t.Fatalf("expected simulation PushSpine to succeed: %v", err)
	}
	if snap.Repo.Ahead != 0 {
		t.Fatalf("expected Ahead=0, got %d", snap.Repo.Ahead)
	}
}
