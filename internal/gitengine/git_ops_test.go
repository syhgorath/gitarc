package gitengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenTempWorktreeDetachedAndNewBranchAndCleanup(t *testing.T) {
	dir, run := newTempRepo(t)
	ctx := context.Background()

	wt1, cleanup1, err := openTempWorktree(ctx, dir, "gitarc-test-det-*", "HEAD", "")
	if err != nil {
		t.Fatalf("detached worktree: %v", err)
	}
	if _, err := os.Stat(wt1); err != nil {
		t.Fatalf("worktree dir missing: %v", err)
	}
	cleanup1()
	if _, err := os.Stat(wt1); !os.IsNotExist(err) {
		t.Fatalf("worktree dir should be removed after cleanup: %v", err)
	}

	wt2, cleanup2, err := openTempWorktree(ctx, dir, "gitarc-test-br-*", "HEAD", "feat/wt-new")
	if err != nil {
		t.Fatalf("branch worktree: %v", err)
	}
	out, _, err := runCmd(ctx, wt2, "git", "branch", "--show-current")
	if err != nil || strings.TrimSpace(out) != "feat/wt-new" {
		t.Fatalf("expected feat/wt-new in worktree, got %q (%v)", out, err)
	}
	cleanup2()
	if _, err := os.Stat(wt2); !os.IsNotExist(err) {
		t.Fatalf("branch worktree dir should be removed after cleanup: %v", err)
	}
	run("worktree", "prune")
}

func TestAdvanceLocalBranchSafeLinkedWorktreeCleanAndDirty(t *testing.T) {
	ctx := context.Background()
	dir, run := newTempRepo(t)
	run("branch", "feat/linked")
	wtDir := filepath.Join(t.TempDir(), "wt-linked")
	run("worktree", "add", wtDir, "feat/linked")
	t.Cleanup(func() {
		_, _, _ = runCmd(context.Background(), dir, "git", "worktree", "remove", "--force", wtDir)
	})

	// main üzerinde yeni bir commit üret; feat/linked için ileri-sarmalı hedef SHA olsun.
	if err := os.WriteFile(filepath.Join(dir, "advance.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "advance.txt")
	run("commit", "-m", "feat: advance main")
	newSHA, err := revParse(ctx, dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	// 1. -team modunda bağlı worktree'ye dokunulmaz.
	teamRes, err := advanceLocalBranchSafe(ctx, dir, "feat/linked", newSHA, true)
	if err != nil || teamRes.Updated || !strings.Contains(teamRes.Note, "Team Server") {
		t.Fatalf("expected team mode skip, got %+v err=%v", teamRes, err)
	}

	// 2. Bağlı worktree kirliyken dokunulmaz.
	dirtyFile := filepath.Join(wtDir, "local-wip.txt")
	if err := os.WriteFile(dirtyFile, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirtyRes, err := advanceLocalBranchSafe(ctx, dir, "feat/linked", newSHA, false)
	if err != nil || dirtyRes.Updated || !strings.Contains(dirtyRes.Note, "kirli") {
		t.Fatalf("expected dirty linked worktree skip, got %+v err=%v", dirtyRes, err)
	}
	if _, err := os.Stat(dirtyFile); err != nil {
		t.Fatalf("dirty file in linked worktree must stay untouched: %v", err)
	}

	// 3. Bağlı worktree temizlenince `git branch -f` hatası vermeden --ff-only ile ilerler.
	_ = os.Remove(dirtyFile)
	cleanRes, err := advanceLocalBranchSafe(ctx, dir, "feat/linked", newSHA, false)
	if err != nil || !cleanRes.Updated {
		t.Fatalf("expected clean linked worktree ff-only advance, got %+v err=%v", cleanRes, err)
	}
	gotSHA, err := revParse(ctx, dir, "refs/heads/feat/linked")
	if err != nil || gotSHA != newSHA {
		t.Fatalf("expected feat/linked at %s, got %s (%v)", newSHA, gotSHA, err)
	}
}

func TestPrepareBranchForSerialPublishWithLinkedWorktree(t *testing.T) {
	isoHome(t)
	ctx := context.Background()
	dir, run := newGitHubLikeRepo(t)
	addFeatureBranch(t, dir, run, "chore/ci-haftalik-zamanlama")
	run("push", "-u", "origin", "chore/ci-haftalik-zamanlama")

	// main ilerler.
	if err := os.WriteFile(filepath.Join(dir, "main-only.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "main-only.txt")
	run("commit", "-m", "chore: advance main")
	run("push", "origin", "main")

	// Dal ayrı bir linked worktree klasöründe açık (canlıdaki sshpocket-ci-haftalik senaryosu).
	wtDir := filepath.Join(t.TempDir(), "sshpocket-ci-haftalik")
	run("worktree", "add", wtDir, "chore/ci-haftalik-zamanlama")
	t.Cleanup(func() {
		_, _, _ = runCmd(context.Background(), dir, "git", "worktree", "remove", "--force", wtDir)
	})

	mgr := NewManager(dir)
	// Temiz linked worktree: `cannot force update` hatası OLMADAN ilerler.
	if err := mgr.prepareBranchForSerialPublish(ctx, dir, "origin", "chore/ci-haftalik-zamanlama"); err != nil {
		t.Fatalf("clean linked worktree failed: %v", err)
	}
	if cntOut, _, err := runCmd(ctx, dir, "git", "rev-list", "--count", "chore/ci-haftalik-zamanlama..origin/main"); err != nil || strings.TrimSpace(cntOut) != "0" {
		t.Fatalf("expected chore/ci-haftalik-zamanlama up to date with origin/main, count=%q err=%v", cntOut, err)
	}

	// main bir kez daha ilerler; bu kez linked worktree kirli → worktree'ye dokunmadan uzağa pushlar.
	if err := os.WriteFile(filepath.Join(dir, "main-only-2.txt"), []byte("main2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "main-only-2.txt")
	run("commit", "-m", "chore: advance main 2")
	run("push", "origin", "main")
	if err := os.WriteFile(filepath.Join(wtDir, "untracked.txt"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mgr.prepareBranchForSerialPublish(ctx, dir, "origin", "chore/ci-haftalik-zamanlama"); err != nil {
		t.Fatalf("dirty linked worktree should push from isolated worktree without error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wtDir, "untracked.txt")); err != nil {
		t.Fatalf("dirty linked worktree file must stay untouched: %v", err)
	}
}

func TestCreateGitHubPRUsesRunGHAndIgnoreExists(t *testing.T) {
	gh := newGHStub(t)
	dir, _ := newGitHubLikeRepo(t)
	ctx := context.Background()

	gh.set("pr_create", "https://github.com/acme/demo/pull/77\n", 0)
	url, err := createGitHubPR(ctx, dir, createPRParams{
		Remote:     "origin",
		HeadBranch: "feat/x",
		BaseBranch: "main",
		Title:      "feat: x",
		Body:       "body",
	})
	if err != nil || url != "https://github.com/acme/demo/pull/77" {
		t.Fatalf("unexpected result: url=%q err=%v", url, err)
	}
	if !gh.called("pr create", "--head feat/x", "--repo acme/demo") {
		t.Fatalf("expected runGH pr create call, calls=%v", gh.calls())
	}

	gh.set("pr_create", "a pull request for branch \"feat/x\" already exists", 1)
	if _, err := createGitHubPR(ctx, dir, createPRParams{
		Remote:        "origin",
		HeadBranch:    "feat/x",
		BaseBranch:    "main",
		Title:         "feat: x",
		Body:          "body",
		IgnoreExists:  true,
		FriendlyError: true,
	}); err != nil {
		t.Fatalf("IgnoreExists should suppress already exists error, got: %v", err)
	}
}

func TestClassifyCheckStatusMatrix(t *testing.T) {
	cases := []struct {
		status, state, conc string
		wantNorm, wantConc  string
	}{
		{"COMPLETED", "", "SUCCESS", "SUCCESS", "SUCCESS"},
		{"", "SUCCESS", "", "SUCCESS", "SUCCESS"},
		{"COMPLETED", "", "FAILURE", "FAILURE", "FAILURE"},
		{"COMPLETED", "", "TIMED_OUT", "FAILURE", "TIMED_OUT"},
		{"", "ERROR", "", "FAILURE", "ERROR"},
		{"COMPLETED", "", "CANCELLED", "CANCELLED", "CANCELLED"},
		{"IN_PROGRESS", "", "", "PENDING", ""},
		{"QUEUED", "", "", "PENDING", ""},
		{"", "PENDING", "", "PENDING", "PENDING"},
		{"COMPLETED", "", "SKIPPED", "SKIPPED", "SKIPPED"},
		{"COMPLETED", "", "NEUTRAL", "SKIPPED", "NEUTRAL"},
		{"COMPLETED", "", "", "UNKNOWN", ""},
		{"", "", "WEIRD", "UNKNOWN", "WEIRD"},
	}
	for _, c := range cases {
		norm, conc := classifyCheckStatus(c.status, c.state, c.conc)
		if norm != c.wantNorm || conc != c.wantConc {
			t.Errorf("classifyCheckStatus(%q,%q,%q) = (%q,%q), want (%q,%q)", c.status, c.state, c.conc, norm, conc, c.wantNorm, c.wantConc)
		}
	}
}
