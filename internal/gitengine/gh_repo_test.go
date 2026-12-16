package gitengine

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestParseGitHubOwnerRepo(t *testing.T) {
	t.Parallel()
	good := map[string]string{
		"https://github.com/syhgorath/adress-service.git":   "syhgorath/adress-service",
		"https://github.com/syhgorath/adress-service":       "syhgorath/adress-service",
		"https://user@github.com/syhgorath/adress-service/": "syhgorath/adress-service",
		"git@github.com:syhgorath/adress-service.git":       "syhgorath/adress-service",
		"git@github.com:syhgorath/adress-service":           "syhgorath/adress-service",
		"ssh://git@github.com/syhgorath/adress-service.git": "syhgorath/adress-service",
		"ssh://git@github.com:22/syhgorath/adress-service":  "syhgorath/adress-service",
		"/tmp/test/github.com/syhgorath/adress-service.git": "syhgorath/adress-service",
	}
	for raw, want := range good {
		got, err := parseGitHubOwnerRepo(raw)
		if err != nil || got != want {
			t.Errorf("parseGitHubOwnerRepo(%q) = (%q, %v), want (%q, nil)", raw, got, err, want)
		}
	}
	bad := []string{
		"",
		"DISABLED-no-push-to-base",
		"no_push",
		"https://gitlab.com/syhgorath/adress-service.git",
		"git@gitlab.com:syhgorath/adress-service.git",
		"https://github.com/onlyowner",
	}
	for _, raw := range bad {
		if got, err := parseGitHubOwnerRepo(raw); err == nil {
			t.Errorf("parseGitHubOwnerRepo(%q) = %q, expected error", raw, got)
		}
	}
}

func TestPushAndPRUsesOriginRepoWithMultiRemoteAndAlphabeticalTrap(t *testing.T) {
	isoHome(t)
	gh := newGHStub(t)

	// Origin points to a local bare repo whose path encodes github.com/syhgorath/adress-service.git
	dir, run := newTempRepo(t)
	bare := filepath.Join(t.TempDir(), "github.com", "syhgorath", "adress-service.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "--bare", "-b", "main", bare).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v %s", err, out)
	}
	// Alphabetical trap: "base" sorts BEFORE "origin", and "upstream" has a disabled push URL.
	run("remote", "add", "base", "https://github.com/syhgorath/base.git")
	run("remote", "set-url", "--push", "base", "DISABLED-no-push-to-base")
	run("remote", "add", "origin", bare)
	run("remote", "add", "upstream", "https://github.com/syhgorath/base.git")
	run("remote", "set-url", "--push", "upstream", "DISABLED-no-push-to-base")
	run("push", "-u", "origin", "main")

	mgr := switchLive(t, dir)

	// 1. CommitWorkingTree with pushAndPR=true must pick "origin" (NOT alphabetical "base") and pass --repo syhgorath/adress-service
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# updated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.CommitWorkingTree("docs/readme-guncel", "docs: update readme", "docs: update readme", "body", true, nil); err != nil {
		t.Fatalf("CommitWorkingTree(pushAndPR=true) failed: %v", err)
	}
	if !gh.called("pr create", "--head docs/readme-guncel", "--repo syhgorath/adress-service") {
		t.Fatalf("expected gh pr create with --repo syhgorath/adress-service, got calls:\n%s", strings.Join(gh.calls(), "\n"))
	}

	// 2. PromoteBranch on a second branch must also pass --repo syhgorath/adress-service
	run("checkout", "main")
	run("checkout", "-b", "feat/second")
	if err := os.WriteFile(filepath.Join(dir, "second.txt"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "second.txt")
	run("commit", "-m", "feat: second")

	snap, err := mgr.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if snap.Repo.RemoteName != "origin" {
		t.Fatalf("snap.Repo.RemoteName must prefer origin over alphabetical 'base', got: %q", snap.Repo.RemoteName)
	}
	var secondID string
	for _, b := range snap.Branches {
		if b.Name == "feat/second" {
			secondID = b.ID
			break
		}
	}
	if secondID == "" {
		t.Fatalf("feat/second not found in snapshot")
	}
	if _, err := mgr.PromoteBranch(secondID); err != nil {
		t.Fatalf("PromoteBranch failed: %v", err)
	}
	if !gh.called("pr create", "--head feat/second", "--repo syhgorath/adress-service") {
		t.Fatalf("expected PromoteBranch gh pr create with --repo syhgorath/adress-service, got calls:\n%s", strings.Join(gh.calls(), "\n"))
	}

	// 3. No gh call may ever target syhgorath/base or omit --repo / leave :owner/:repo unexpanded
	for _, c := range gh.calls() {
		if strings.Contains(c, "syhgorath/base") {
			t.Fatalf("gh must NEVER target upstream/base repo: %s", c)
		}
		if strings.Contains(c, ":owner/:repo") || strings.Contains(c, "{owner}/{repo}") {
			t.Fatalf("gh api call left unexpanded owner/repo placeholder: %s", c)
		}
		if !strings.HasPrefix(c, "api ") && !strings.Contains(c, "--repo syhgorath/adress-service") {
			t.Fatalf("non-api gh call missing --repo syhgorath/adress-service: %s", c)
		}
	}
}

func TestDisabledPushURLIsRefusedCleanly(t *testing.T) {
	isoHome(t)
	gh := newGHStub(t)
	dir, run := newGitHubLikeRepo(t)
	run("remote", "add", "upstream", "https://github.com/syhgorath/base.git")
	run("remote", "set-url", "--push", "upstream", "DISABLED-no-push-to-base")
	run("checkout", "-b", "feat/blocked-push")
	run("config", "branch.feat/blocked-push.pushRemote", "upstream")
	if err := os.WriteFile(filepath.Join(dir, "x.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "x.txt")
	run("commit", "-m", "feat: x")

	mgr := switchLive(t, dir)
	snap, _ := mgr.Snapshot()
	var id string
	for _, b := range snap.Branches {
		if b.Name == "feat/blocked-push" {
			id = b.ID
			break
		}
	}
	_, err := mgr.PromoteBranch(id)
	if err == nil || !strings.Contains(err.Error(), "devre dışı") {
		t.Fatalf("expected disabled push URL error, got: %v", err)
	}
	if gh.called("pr create") {
		t.Fatalf("gh pr create must NOT run when push URL is disabled: %v", gh.calls())
	}
}

// Guard test: ensures NO non-test Go file under internal/ invokes `gh` directly outside gh_repo.go.
func TestNoDirectGHCallsOutsideRunGH(t *testing.T) {
	t.Parallel()
	reDirectGH := regexp.MustCompile(`\b(?:runCmd|runCmdStdin|exec\.Command|exec\.CommandContext)\s*\([^)]*"gh"`)
	internalRoot := filepath.Join("..")
	var violations []string
	err := filepath.WalkDir(internalRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if filepath.Base(path) == "gh_repo.go" {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		lines := strings.Split(string(raw), "\n")
		for i, line := range lines {
			if reDirectGH.MatchString(line) {
				violations = append(violations, filepath.ToSlash(path)+":"+itoa(i+1)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Fatalf("direct `gh` calls found outside runGH (gh_repo.go):\n%s", strings.Join(violations, "\n"))
	}
}

func TestPRBaseArgsForUsesSpecifiedRemote(t *testing.T) {
	dir, run := newGitHubLikeRepo(t)
	run("remote", "add", "alt", strings.TrimSpace(mustGit(t, dir, "remote", "get-url", "origin")))
	run("fetch", "alt")
	got := prBaseArgsFor(context.Background(), dir, "alt", "main")
	if len(got) != 2 || got[0] != "--base" || got[1] != "main" {
		t.Fatalf("expected [--base main] for alt remote, got: %v", got)
	}
	if none := prBaseArgsFor(context.Background(), dir, "nonexistent", "main"); none != nil {
		t.Fatalf("expected nil for missing remote, got: %v", none)
	}
}
