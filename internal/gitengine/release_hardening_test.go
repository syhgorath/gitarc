package gitengine

import (
	"context"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"gitarc/internal/model"
)

func TestReleaseProgressPinnedAcrossProjectSwitch(t *testing.T) {
	dirA, _ := newTempRepo(t)
	dirB, _ := newTempRepo(t)

	mgr := NewManager(dirA)
	idA := mgr.ActiveRepoID()
	if _, err := mgr.AddProject(dirB, "RepoB"); err != nil {
		t.Fatal(err)
	}
	idB := mgr.ActiveRepoID()
	if idA == idB {
		t.Fatalf("expected distinct repo IDs, both %q", idA)
	}
	if _, err := mgr.SwitchRepo(idA); err != nil {
		t.Fatal(err)
	}

	if err := mgr.tryBeginReleaseProgressFor(idA, "v1.2.3", "tag_release", false); err != nil {
		t.Fatal(err)
	}
	mgr.addReleaseStepFor(idA, "Adım A", "running")
	mgr.appendReleaseLogLineFor(idA, "log satırı A")

	// Simulate user switching active project to B mid-release.
	if _, err := mgr.SwitchRepo(idB); err != nil {
		t.Fatal(err)
	}
	progB := mgr.ReleaseProgress()
	if progB.Running || len(progB.Steps) != 0 || len(progB.LogLines) != 0 {
		t.Fatalf("project B must not receive project A release progress: %+v", progB)
	}

	mgr.finishReleaseProgressFor(idA, nil)
	if _, err := mgr.SwitchRepo(idA); err != nil {
		t.Fatal(err)
	}
	progA := mgr.ReleaseProgress()
	if progA.Running || !progA.Done {
		t.Fatalf("project A release must be cleanly finalized (not stuck running): %+v", progA)
	}
	if len(progA.Steps) != 1 || progA.Steps[0].State != "ok" {
		t.Fatalf("expected finalized ok step on project A, got: %+v", progA.Steps)
	}
}

func TestApplyUpdateRefusesSourceBuild(t *testing.T) {
	origAppVer := AppVersion
	origRead := readBuildInfo
	AppVersion = sourceBaselineVersion
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{
			Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "1234567890abcdef"},
			},
		}, true
	}
	t.Cleanup(func() {
		AppVersion = origAppVer
		readBuildInfo = origRead
	})

	if !IsSourceBuild() {
		t.Fatal("expected IsSourceBuild() == true under stubbed VCS info")
	}
	mgr := NewManager("")
	if _, err := mgr.ApplyUpdate("9.9.9"); err == nil || !strings.Contains(err.Error(), "kaynaktan derlenmiş") {
		t.Fatalf("ApplyUpdate must refuse source build, got: %v", err)
	}
}

func TestReleaseRollbackFailsClosedWhenDraftRecheckFails(t *testing.T) {
	w := newRollbackWorld(t, true)
	plan, err := w.mgr.ReleaseRollbackPlan("v9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Ready {
		t.Fatalf("expected ready plan, got blockers: %+v", plan.Blockers)
	}

	// On the second call inside applyRollbackLive (re-check before delete), gh release view fails.
	w.hook("release_view", "#!/bin/sh\nif [ -f \"$GH_STUB_DIR/second_view\" ]; then echo 'network down' >&2; exit 1; fi\ntouch \"$GH_STUB_DIR/second_view\"\necho '{\"isDraft\":true,\"isPrerelease\":false,\"tagName\":\"v9.9.9\"}'\n")
	w.hook("release_delete", "#!/bin/sh\ntouch \"$GH_STUB_DIR/deleted\"\n")

	if _, err := w.mgr.ReleaseRollback("v9.9.9", plan.Fingerprint); err == nil || !strings.Contains(err.Error(), "yeniden doğrulanamadı") {
		t.Fatalf("expected fail-closed error when draft re-check fails, got: %v", err)
	}
	if _, err := os.Stat(filepath.Join(w.stub.dir, "deleted")); err == nil {
		t.Fatal("gh release delete MUST NOT run when draft re-check fails")
	}
}

func TestChannelReleasePRBranchesFromTipSHA(t *testing.T) {
	dir, git := newTempRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte("## [Yayımlanmamış]\n- beta note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "CHANGELOG.md")
	git("commit", "-m", "base changelog")
	tipSHA, _, err := runCmd(context.Background(), dir, "git", "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	tipSHA = strings.TrimSpace(tipSHA)

	// Move HEAD forward with a different commit so HEAD != tipSHA.
	if err := os.WriteFile(filepath.Join(dir, "later.txt"), []byte("newer head\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "later.txt")
	git("commit", "-m", "newer head commit")

	mgr := switchLive(t, dir)
	live, ok := mgr.activeLiveRepo()
	if !ok {
		t.Fatal("expected live repo")
	}
	plan := model.ReleasePlan{
		Mode:          "live",
		DefaultBranch: "main",
		Channel:       "main",
		TipSHA:        tipSHA,
		Version:       "v0.9.0",
		Action:        "release_pr",
		Config:        model.ReleaseConfig{Changelog: "CHANGELOG.md"},
	}
	if _, err := mgr.applyReleaseLive(live, plan, "notes", nil); err != nil {
		t.Fatalf("applyReleaseLive(release_pr): %v", err)
	}
	parentSHA, _, err := runCmd(context.Background(), dir, "git", "rev-parse", "release/v0.9.0^")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(parentSHA) != tipSHA {
		t.Fatalf("release_pr must branch from plan.TipSHA (%s), got parent %s", tipSHA, strings.TrimSpace(parentSHA))
	}
}
