package gitengine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitLocalTestDone(t *testing.T, mgr *Manager, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		p := mgr.LocalTestProgress()
		if p.Done && !p.Running {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("local test did not finish within %v; last=%+v", timeout, mgr.LocalTestProgress())
}

func TestLocalTestSetupPlanAndApplyPreservesExistingConfig(t *testing.T) {
	dir, _ := newTempRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	origCfg := `{"noGitAddAll":true,"secretPatterns":["secret.dat"],"release":{"mode":"tag_release","changelog":"CHANGELOG.md"}}`
	if err := os.WriteFile(filepath.Join(dir, ".gitarc.json"), []byte(origCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := switchLive(t, dir)

	plan, err := mgr.LocalTestPlan("", "", "")
	if err != nil {
		t.Fatalf("LocalTestPlan: %v", err)
	}
	if plan.DetectedStack != "go" || plan.HasConfig || plan.HasScript || plan.CanRun || !plan.SetupReady {
		t.Fatalf("unexpected initial plan: stack=%s hasCfg=%v hasScript=%v canRun=%v setupReady=%v",
			plan.DetectedStack, plan.HasConfig, plan.HasScript, plan.CanRun, plan.SetupReady)
	}
	res, err := mgr.ApplyLocalTestSetup("", plan.SetupFingerprint)
	if err != nil || !res.OK {
		t.Fatalf("ApplyLocalTestSetup: res=%+v err=%v", res, err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, ".gitarc.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["noGitAddAll"] != true {
		t.Fatalf("noGitAddAll lost: %s", string(raw))
	}
	if _, ok := doc["release"].(map[string]any); !ok {
		t.Fatalf("release config lost: %s", string(raw))
	}
	if _, ok := doc["localTest"].(map[string]any); !ok {
		t.Fatalf("localTest config missing: %s", string(raw))
	}

	st, err := os.Stat(filepath.Join(dir, "scripts", "local-test.sh"))
	if err != nil || st.Mode()&0o111 == 0 {
		t.Fatalf("scripts/local-test.sh must be executable: st=%v err=%v", st, err)
	}

	plan2, err := mgr.LocalTestPlan("", "quick", "")
	if err != nil {
		t.Fatal(err)
	}
	if !plan2.HasConfig || !plan2.HasScript || !plan2.CanRun || plan2.SetupReady {
		t.Fatalf("unexpected post-setup plan: hasCfg=%v hasScript=%v canRun=%v setupReady=%v",
			plan2.HasConfig, plan2.HasScript, plan2.CanRun, plan2.SetupReady)
	}
}

func TestLocalTestStartProgressAndStopLive(t *testing.T) {
	dir, _ := newTempRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
set -eu
PRESET="${GITARC_TEST_PRESET:-${1:-quick}}"
echo "::step::Preset ${PRESET} started"
if [ "$PRESET" = "long" ]; then
  echo "::step::Long task running"
  trap 'exit 0' TERM INT
  while true; do sleep 0.1; done
fi
echo "param_echo=${CUSTOM_FLAG:-unset}"
echo "ok: done"
`
	if err := os.WriteFile(filepath.Join(dir, "scripts", "local-test.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `{"localTest":{"script":"./scripts/local-test.sh","presets":[{"id":"quick","label":"Quick"},{"id":"long","label":"Long","longRunning":true}],"params":[{"key":"CUSTOM_FLAG","label":"Flag","type":"text","default":"def"}]}}`
	if err := os.WriteFile(filepath.Join(dir, ".gitarc.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := switchLive(t, dir)

	plan, err := mgr.LocalTestPlan("", "quick", "")
	if err != nil || !plan.CanRun {
		t.Fatalf("plan error: %v blockers=%v", err, plan.Blockers)
	}
	if _, err := mgr.StartLocalTest("quick", "", plan.Fingerprint, map[string]string{"CUSTOM_FLAG": "hello"}); err != nil {
		t.Fatalf("StartLocalTest(quick): %v", err)
	}
	waitLocalTestDone(t, mgr, 10*time.Second)
	prog := mgr.LocalTestProgress()
	if prog.Error != "" || prog.ExitCode != 0 {
		t.Fatalf("expected clean exit, got err=%q exit=%d logs=%v", prog.Error, prog.ExitCode, prog.LogLines)
	}
	joined := strings.Join(prog.LogLines, "\n")
	if !strings.Contains(joined, "param_echo=hello") || len(prog.Steps) == 0 {
		t.Fatalf("unexpected progress output: steps=%+v logs=%s", prog.Steps, joined)
	}

	// Long-running preset stopped cleanly via StopLocalTest.
	longPlan, err := mgr.LocalTestPlan("", "long", "")
	if err != nil || !longPlan.CanRun {
		t.Fatalf("long plan error: %v", err)
	}
	if _, err := mgr.StartLocalTest("long", "", longPlan.Fingerprint, nil); err != nil {
		t.Fatalf("StartLocalTest(long): %v", err)
	}
	// Wait briefly until script emits running step.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		p := mgr.LocalTestProgress()
		if strings.Contains(strings.Join(p.LogLines, "\n"), "Long task running") {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if _, err := mgr.StopLocalTest(); err != nil {
		t.Fatalf("StopLocalTest: %v", err)
	}
	waitLocalTestDone(t, mgr, 5*time.Second)
	stopped := mgr.LocalTestProgress()
	if !stopped.Stopped || stopped.Running {
		t.Fatalf("expected stopped=true running=false, got %+v", stopped)
	}
}

func TestLocalTestIsolatedWorktreeRun(t *testing.T) {
	dir, git := newTempRepo(t)
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
echo "wt=${GITARC_TEST_WORKTREE}"
echo "branch=${GITARC_TEST_BRANCH}"
if [ -f branch-only.txt ]; then echo "found=yes"; else echo "found=no"; fi
`
	if err := os.WriteFile(filepath.Join(dir, "scripts", "local-test.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := `{"localTest":{"script":"./scripts/local-test.sh","presets":[{"id":"quick","label":"Quick"}]}}`
	if err := os.WriteFile(filepath.Join(dir, ".gitarc.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "scripts/local-test.sh", ".gitarc.json")
	git("commit", "-m", "add local test")

	git("checkout", "-b", "feat/isolated")
	if err := os.WriteFile(filepath.Join(dir, "branch-only.txt"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "branch-only.txt")
	git("commit", "-m", "branch file")

	git("checkout", "main")
	// Leave dirty file on main to prove isolated worktree run does not touch working tree.
	if err := os.WriteFile(filepath.Join(dir, "dirty.txt"), []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := switchLive(t, dir)
	plan, err := mgr.LocalTestPlan("", "quick", "feat/isolated")
	if err != nil || !plan.CanRun {
		t.Fatalf("plan error: %v blockers=%v", err, plan.Blockers)
	}
	if _, err := mgr.StartLocalTest("quick", "feat/isolated", plan.Fingerprint, nil); err != nil {
		t.Fatalf("StartLocalTest: %v", err)
	}
	waitLocalTestDone(t, mgr, 10*time.Second)
	logs := strings.Join(mgr.LocalTestProgress().LogLines, "\n")
	for _, want := range []string{"wt=true", "branch=feat/isolated", "found=yes"} {
		if !strings.Contains(logs, want) {
			t.Errorf("expected %q in isolated worktree logs:\n%s", want, logs)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "dirty.txt")); err != nil || string(data) != "keep me\n" {
		t.Fatalf("dirty working tree file was touched: %q err=%v", string(data), err)
	}
}

func TestLocalTestGuardsAndSecretClean(t *testing.T) {
	dir, _ := newTempRepo(t)
	mgr := switchLive(t, dir)

	plan, err := mgr.LocalTestPlan("go", "quick", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ApplyLocalTestSetup("go", "bad-fp"); err == nil {
		t.Fatal("must reject mismatched setup fingerprint")
	}

	// Ensure AI prompt and template files scan clean against DefaultGuardConfig.
	_ = os.WriteFile(filepath.Join(dir, "lt_prompt.txt"), []byte(plan.AIPrompt), 0o644)
	if res := ScanPathsForSecrets(dir, true, []string{"lt_prompt.txt"}, DefaultGuardConfig); len(res.Findings) > 0 {
		t.Fatalf("AI prompt triggered secret scanner: %+v", res.Findings)
	}
	for _, f := range plan.SetupFiles {
		if f.Content == "" {
			continue
		}
		tmp := "lt_tpl_" + strings.ReplaceAll(f.Path, "/", "_")
		_ = os.WriteFile(filepath.Join(dir, tmp), []byte(f.Content), 0o644)
		if res := ScanPathsForSecrets(dir, true, []string{tmp}, DefaultGuardConfig); len(res.Findings) > 0 {
			t.Fatalf("template %s triggered secret scanner: %+v", f.Path, res.Findings)
		}
	}

	// Team mode blocks running and setup writes.
	mgr.SetTeamMode(true)
	t.Cleanup(func() { mgr.SetTeamMode(false) })
	tPlan, err := mgr.LocalTestPlan("go", "quick", "")
	if err != nil {
		t.Fatal(err)
	}
	if tPlan.CanRun || tPlan.SetupReady {
		t.Fatalf("team mode must block both run and setup: canRun=%v setupReady=%v", tPlan.CanRun, tPlan.SetupReady)
	}
	if _, err := mgr.ApplyLocalTestSetup("go", plan.SetupFingerprint); err == nil {
		t.Fatal("team mode must block ApplyLocalTestSetup")
	}
	if _, err := mgr.StartLocalTest("quick", "", "fp", nil); err == nil {
		t.Fatal("team mode must block StartLocalTest")
	}

	// No-project state rejects plan, setup, and start.
	oldWD, _ := os.Getwd()
	empty := t.TempDir()
	if err := os.Chdir(empty); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	noProj := NewManager(empty)
	if _, err := noProj.LocalTestPlan("", "", ""); err == nil {
		t.Fatal("NoProject must reject LocalTestPlan")
	}
	if _, err := noProj.ApplyLocalTestSetup("", "x"); err == nil {
		t.Fatal("NoProject must reject ApplyLocalTestSetup")
	}
	if _, err := noProj.StartLocalTest("", "", "x", nil); err == nil {
		t.Fatal("NoProject must reject StartLocalTest")
	}
}

func TestLocalTestSimMode(t *testing.T) {
	mgr := NewManager("")
	plan, err := mgr.LocalTestPlan("node", "full", "")
	if err != nil || plan.Mode != "simulation" || !plan.CanRun || !plan.SetupReady {
		t.Fatalf("unexpected sim plan: %+v err=%v", plan, err)
	}
	prog, err := mgr.StartLocalTest("full", "", plan.Fingerprint, nil)
	if err != nil || !prog.Done || prog.ExitCode != 0 {
		t.Fatalf("unexpected sim start: %+v err=%v", prog, err)
	}
}
