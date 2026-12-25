package gitengine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gitarc/internal/model"
)

func TestProposeCommitAndStageSafeFilesRejectDirectoryPaths(t *testing.T) {
	dir, git := newTempRepo(t)
	mgr := switchLive(t, dir)

	subDir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, ".env"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "safe.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Symlink inside repo pointing to directory.
	_ = os.Symlink(subDir, filepath.Join(dir, "sublink"))

	// Directory with tracked file that gets deleted.
	trackedDir := filepath.Join(dir, "tdir")
	if err := os.MkdirAll(trackedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(trackedDir, "gone.txt"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "single_gone.txt"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "tdir/gone.txt", "single_gone.txt")
	git("commit", "-m", "add tracked files")
	_ = os.RemoveAll(trackedDir)
	_ = os.Remove(filepath.Join(dir, "single_gone.txt"))

	cfg := LoadGuardConfig(dir)
	ctx := context.Background()

	for _, bad := range []string{".", "./", "sub", "sub/", "sublink", "tdir", "does-not-exist.txt"} {
		if _, err := mgr.ProposeCommit("feat/dir-reject", "feat: test", []string{bad}, "", ""); err == nil {
			t.Errorf("ProposeCommit must reject %q", bad)
		}
		if _, err := StageSafeFiles(ctx, dir, []string{bad}, cfg); err == nil {
			t.Errorf("StageSafeFiles must reject %q", bad)
		}
	}

	// Deleted tracked single file must still work in both ProposeCommit and StageSafeFiles.
	if _, err := mgr.ProposeCommit("feat/single-delete", "chore: remove single_gone.txt", []string{"single_gone.txt"}, "", ""); err != nil {
		t.Fatalf("ProposeCommit must allow deleted tracked single file: %v", err)
	}
	staged, err := StageSafeFiles(ctx, dir, []string{"single_gone.txt"}, cfg)
	if err != nil || len(staged) != 1 || staged[0] != "single_gone.txt" {
		t.Fatalf("StageSafeFiles must allow deleted tracked single file, got %v err=%v", staged, err)
	}

	// Ensure .env inside sub/ was never staged.
	cachedOut, _, err := runCmd(ctx, dir, "git", "diff", "--cached", "--name-only")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cachedOut, ".env") {
		t.Fatalf("secret file must never be staged, got cached: %q", cachedOut)
	}

	// Auto-discovery (requestedFiles=nil) must also reject directory symlink when present.
	git("reset", "--mixed")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := StageSafeFiles(ctx, dir, nil, cfg); err == nil {
		t.Fatalf("StageSafeFiles(nil) must reject directory symlink sublink")
	}
	// Once sublink is removed, auto-discovery uses -uall: expands sub/, skips .env, stages safe.txt.
	_ = os.Remove(filepath.Join(dir, "sublink"))
	stagedAuto, err := StageSafeFiles(ctx, dir, nil, cfg)
	if err != nil {
		t.Fatalf("StageSafeFiles(nil) failed: %v", err)
	}
	joined := strings.Join(stagedAuto, "\n")
	if !strings.Contains(joined, "sub/safe.txt") {
		t.Fatalf("expected sub/safe.txt to be staged via -uall, got: %v", stagedAuto)
	}
	if strings.Contains(joined, ".env") {
		t.Fatalf(".env must never be staged via auto-discovery, got: %v", stagedAuto)
	}
}

func TestUnifiedSecretScanParityAndTokens(t *testing.T) {
	dir, _ := newTempRepo(t)
	customRule := `{"secretPatterns":["custom_secret.cfg"]}`
	if err := os.WriteFile(filepath.Join(dir, ".gitarc.json"), []byte(customRule), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := LoadGuardConfig(dir)

	cases := []struct {
		name    string
		content string
		wantPat string
	}{
		{"custom_secret.cfg", "hello\n", "custom_secret.cfg"},
		{"id_rsa", "not a pem header\n", "id_*"},
		{"id_ed25519", "not a pem header\n", "id_*"},
		{"cert.p12", "binary\n", "*.p12"},
		{"ec.txt", "-----" + "BEGIN " + "EC PRIVATE " + "KEY-----\n", "EC PRIVATE KEY"},
		{"dsa.txt", "-----" + "BEGIN " + "DSA PRIVATE " + "KEY-----\n", "DSA PRIVATE KEY"},
		{"enc.txt", "-----" + "BEGIN " + "ENCRYPTED PRIVATE " + "KEY-----\n", "ENCRYPTED PRIVATE KEY"},
		{"ghp.txt", "tok=" + "gh" + "p_" + strings.Repeat("a", 30) + "\n", "ghp_"},
		{"ghpat.txt", "tok=" + "github_" + "pat_" + strings.Repeat("B", 25) + "\n", "github_pat_"},
		{"aws.txt", "key=" + "AK" + "IA" + "IOSFODNN7EXAMPLE" + "\n", "AKIA"},
		{"sk.txt", "key=" + "sk" + "-proj-" + strings.Repeat("x", 24) + "\n", "sk-"},
	}

	mgr := switchLive(t, dir)
	for _, tc := range cases {
		full := filepath.Join(dir, tc.name)
		if err := os.WriteFile(full, []byte(tc.content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := mgr.ProposeCommit("feat/sec-"+strings.ReplaceAll(tc.name, ".", "-"), "feat: test", []string{tc.name}, "", ""); err == nil {
			t.Errorf("ProposeCommit must reject secret case %q", tc.name)
		}
		if _, err := StageSafeFiles(context.Background(), dir, []string{tc.name}, cfg); err == nil {
			t.Errorf("StageSafeFiles must reject secret case %q", tc.name)
		}
		scan := ScanPathsForSecrets(dir, true, []string{tc.name}, cfg)
		if len(scan.Findings) == 0 {
			t.Errorf("ScanPathsForSecrets must flag %q (want %s)", tc.name, tc.wantPat)
		} else {
			matched := false
			for _, f := range scan.Findings {
				if strings.Contains(f.Pattern, tc.wantPat) {
					matched = true
				}
			}
			if !matched {
				t.Errorf("ScanPathsForSecrets(%q) findings=%+v, want pattern containing %q", tc.name, scan.Findings, tc.wantPat)
			}
		}
	}

	// Ensure guard_config.go and secret-scanner test files do not trigger their own rules.
	for _, tc := range []struct {
		src  string
		copy string
	}{
		{"guard_config.go", "guard_config_copy.go"},
		{"security_shield_test.go", "security_shield_test_copy.go"},
		{"../mcp/server_test.go", "mcp_server_test_copy.go"},
	} {
		selfData, err := os.ReadFile(tc.src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, tc.copy), selfData, 0o644); err != nil {
			t.Fatal(err)
		}
		selfScan := ScanPathsForSecrets(dir, true, []string{tc.copy}, cfg)
		if len(selfScan.Findings) != 0 {
			t.Fatalf("%s must scan clean against its own rules, got: %+v", tc.src, selfScan.Findings)
		}
	}
}

func TestSecretScanLargeFilePast512KB(t *testing.T) {
	dir, _ := newTempRepo(t)
	cfg := LoadGuardConfig(dir)
	payload := strings.Repeat("A", 600*1024) + "\n" + "tok=" + "gh" + "p_" + strings.Repeat("z", 28) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "large.txt"), []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}

	hasSec, pat, err := CheckFileContentForSecretsStrict(dir, "large.txt", cfg.ContentPatterns)
	if err != nil || !hasSec || !strings.Contains(pat, "ghp_") {
		t.Fatalf("CheckFileContentForSecretsStrict must scan past 512KB, got hasSec=%v pat=%q err=%v", hasSec, pat, err)
	}
	scan := ScanPathsForSecrets(dir, true, []string{"large.txt"}, cfg)
	if len(scan.Findings) == 0 {
		t.Fatalf("ScanPathsForSecrets must detect secret past 512KB")
	}
	if _, err := StageSafeFiles(context.Background(), dir, []string{"large.txt"}, cfg); err == nil {
		t.Fatalf("StageSafeFiles must reject secret past 512KB")
	}
}

func TestScanPathsForSecretsRejectsMissingUnreadableAndDirs(t *testing.T) {
	dir, _ := newTempRepo(t)
	cfg := LoadGuardConfig(dir)
	sub := filepath.Join(dir, "folder")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	res := ScanPathsForSecrets(dir, true, []string{"missing.txt", "folder", "."}, cfg)
	if res.Scanned != 0 {
		t.Fatalf("expected 0 cleanly scanned paths, got %d", res.Scanned)
	}
	if len(res.Findings) != 3 {
		t.Fatalf("expected 3 findings for missing/folder/., got %+v", res.Findings)
	}
	if os.Geteuid() != 0 {
		unreadable := filepath.Join(dir, "unreadable.txt")
		if err := os.WriteFile(unreadable, []byte("secret\n"), 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0o644) })
		uRes := ScanPathsForSecrets(dir, true, []string{"unreadable.txt"}, cfg)
		if uRes.Scanned != 0 || len(uRes.Findings) != 1 || uRes.Findings[0].Pattern != "unreadable-file" {
			t.Fatalf("unreadable file must not be reported clean, got scanned=%d findings=%+v", uRes.Scanned, uRes.Findings)
		}
	}
}

func TestReleaseChangelogPathTraversalAndEnvKeys(t *testing.T) {
	for _, k := range []string{"PYTHONPATH", "NODE_OPTIONS", "GH_TOKEN", "GITHUB_TOKEN", "AWS_SECRET_ACCESS_KEY", "NPM_TOKEN"} {
		if !isForbiddenReleaseEnvKey(k) {
			t.Errorf("isForbiddenReleaseEnvKey(%q) must be true", k)
		}
	}

	dir, _ := newTempRepo(t)
	outside := filepath.Join(filepath.Dir(dir), "outside-changelog.md")
	if err := os.WriteFile(outside, []byte("## [Yayımlanmamış]\n- leaked line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })

	mgr := switchLive(t, dir)
	cfg := model.ReleaseConfig{Changelog: "../outside-changelog.md"}
	if _, err := mgr.SaveReleaseConfig(cfg); err == nil {
		t.Fatal("SaveReleaseConfig must reject traversal changelog path")
	}

	// Even if a cloned repo already carries a malicious .gitarc.json, releasePlanLive & autoArchiveChangelogPR must block it.
	if err := os.WriteFile(filepath.Join(dir, ".gitarc.json"), []byte(`{"release":{"changelog":"../outside-changelog.md"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := mgr.ReleasePlan("patch", "tag_push")
	if err != nil {
		t.Fatalf("ReleasePlan error: %v", err)
	}
	if strings.Contains(plan.Notes, "leaked line") {
		t.Fatalf("releasePlanLive must never read outside changelog: %q", plan.Notes)
	}
	hasBlocker := false
	for _, b := range plan.Blockers {
		if strings.Contains(b, "changelog") {
			hasBlocker = true
		}
	}
	if !hasBlocker {
		t.Fatalf("expected changelog blocker in ReleasePlan, got: %+v", plan.Blockers)
	}
	if step, logLine := autoArchiveChangelogPR(context.Background(), dir, "origin", false, false, plan); step != "" || logLine != "" {
		t.Fatalf("autoArchiveChangelogPR must refuse outside changelog path, got step=%q log=%q", step, logLine)
	}
}

func TestTeamModeBlocksLocalMergeHeadSyncAndRollback(t *testing.T) {
	dir, git := newTempRepo(t)
	remote := filepath.Join(t.TempDir(), "github.com", "acme", "team.git")
	if err := os.MkdirAll(filepath.Dir(remote), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "init", "--bare", "-b", "main", remote)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v\n%s", err, out)
	}
	git("remote", "add", "origin", remote)
	git("push", "-u", "origin", "main")

	// Advance remote main via a separate commit so sync would fast-forward if teamMode weren't respected.
	clone := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("git", "clone", remote, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(clone, "new.txt"), []byte("remote change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-C", clone, "config", "user.name", "Other"},
		{"-C", clone, "config", "user.email", "other@example.com"},
		{"-C", clone, "add", "new.txt"},
		{"-C", clone, "commit", "-m", "remote advance"},
		{"-C", clone, "push", "origin", "main"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	headBefore, _, _ := runCmd(context.Background(), dir, "git", "rev-parse", "HEAD")
	if err := syncDefaultBranchNonDestructive(context.Background(), dir, "main", true); err != nil {
		t.Fatalf("syncDefaultBranchNonDestructive(team=true): %v", err)
	}
	headAfter, _, _ := runCmd(context.Background(), dir, "git", "rev-parse", "HEAD")
	if strings.TrimSpace(headBefore) != strings.TrimSpace(headAfter) {
		t.Fatalf("team mode sync must not move shared HEAD (%s -> %s)", headBefore, headAfter)
	}

	// Local non-PR branch merge must be blocked in team mode.
	git("checkout", "-b", "feat/local-only")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "f.txt")
	git("commit", "-m", "local commit")

	mgr := switchLive(t, dir)
	mgr.SetTeamMode(true)
	t.Cleanup(func() { mgr.SetTeamMode(false) })

	if _, err := mgr.MergeBranch("feat/local-only", "merge"); err == nil || !strings.Contains(err.Error(), "Team Server") {
		t.Fatalf("team mode must block local non-PR merge, got: %v", err)
	}
	rp, err := mgr.ReleaseRollbackPlan("v0.1.0")
	if err != nil {
		t.Fatalf("ReleaseRollbackPlan error: %v", err)
	}
	if rp.Ready || len(rp.Blockers) == 0 || !strings.Contains(rp.Blockers[0], "Team Server") {
		t.Fatalf("team mode ReleaseRollbackPlan must be blocked, got: %+v", rp)
	}
	if _, err := mgr.ReleaseRollback("v0.1.0", "fake"); err == nil || !strings.Contains(err.Error(), "Team Server") {
		t.Fatalf("team mode ReleaseRollback must fail, got: %v", err)
	}
}

func TestResolveConflictChecksPushRemote(t *testing.T) {
	dir, git := newTempRepo(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", "-b", "main", remote).CombinedOutput(); err != nil {
		t.Fatalf("init bare: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "shared.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "shared.txt")
	git("commit", "-m", "base shared")
	git("remote", "add", "origin", remote)
	git("push", "-u", "origin", "main")

	// Branch with conflict
	git("checkout", "-b", "feat/conflict-nopush")
	if err := os.WriteFile(filepath.Join(dir, "shared.txt"), []byte("branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "shared.txt")
	git("commit", "-m", "branch edit")
	git("push", "-u", "origin", "feat/conflict-nopush")

	// Advance main conflictingly
	git("checkout", "main")
	if err := os.WriteFile(filepath.Join(dir, "shared.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "shared.txt")
	git("commit", "-m", "main edit")
	git("push", "origin", "main")

	// Disable push URL
	git("remote", "set-url", "--push", "origin", "no_push")

	mgr := switchLive(t, dir)
	if _, err := mgr.ResolveBranchConflict("feat/conflict-nopush", "theirs", nil, false); err == nil {
		t.Fatalf("ResolveBranchConflict must fail when push remote is disabled")
	}
}
