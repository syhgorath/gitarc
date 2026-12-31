package gitengine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetectProjectStack(t *testing.T) {
	cases := []struct {
		file string
		want string
	}{
		{"go.mod", "go"},
		{"Cargo.toml", "rust"},
		{"package.json", "node"},
		{"pyproject.toml", "python"},
		{"setup.py", "python"},
		{"requirements.txt", "python"},
		{"README.md", "generic"},
	}
	for _, tc := range cases {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, tc.file), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := detectProjectStack(dir); got != tc.want {
			t.Errorf("detectProjectStack(%s) = %q, want %q", tc.file, got, tc.want)
		}
	}

	// Subdirectory go/go.mod (e.g. KeyLab layout) must also detect as "go".
	subDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(subDir, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "go", "go.mod"), []byte("module example.com/sub\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := detectProjectStack(subDir); got != "go" {
		t.Errorf("detectProjectStack(go/go.mod) = %q, want %q", got, "go")
	}
}

func TestReleaseSetupPlanAndApplyTagWorkflow(t *testing.T) {
	dir, _ := newTempRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/demo\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	origCL := "# Custom Changelog\n\n## [Unreleased]\n- Keep me\n"
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(origCL), 0o644); err != nil {
		t.Fatal(err)
	}
	origCfg := `{"noGitAddAll":true,"secretPatterns":["custom.secret"]}`
	if err := os.WriteFile(filepath.Join(dir, ".gitarc.json"), []byte(origCfg), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := switchLive(t, dir)
	plan, err := mgr.ReleaseSetupPlan("", "tag_workflow")
	if err != nil {
		t.Fatalf("ReleaseSetupPlan: %v", err)
	}
	if plan.DetectedStack != "go" || plan.Stack != "go" || plan.Style != "tag_workflow" {
		t.Fatalf("unexpected stack/style: %+v", plan)
	}
	if !plan.Ready || plan.Fingerprint == "" {
		t.Fatalf("expected ready plan with fingerprint, got ready=%v fp=%q blockers=%v", plan.Ready, plan.Fingerprint, plan.Blockers)
	}
	if !plan.HasChangelog || plan.HasConfig || plan.HasReleaseWorkflow {
		t.Fatalf("unexpected detection flags: changelog=%v cfg=%v wf=%v", plan.HasChangelog, plan.HasConfig, plan.HasReleaseWorkflow)
	}

	res, err := mgr.ApplyReleaseSetup("", "tag_workflow", plan.Fingerprint)
	if err != nil {
		t.Fatalf("ApplyReleaseSetup: %v", err)
	}
	if !res.OK {
		t.Fatalf("expected ok=true, got %+v", res)
	}

	// Existing CHANGELOG.md must never be overwritten.
	gotCL, err := os.ReadFile(filepath.Join(dir, "CHANGELOG.md"))
	if err != nil || string(gotCL) != origCL {
		t.Fatalf("CHANGELOG.md was modified: got=%q err=%v", string(gotCL), err)
	}

	// Existing .gitarc.json keys must be preserved while release section is added.
	rawCfg, err := os.ReadFile(filepath.Join(dir, ".gitarc.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(rawCfg, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["noGitAddAll"] != true {
		t.Fatalf("noGitAddAll lost: %s", string(rawCfg))
	}
	pats, _ := doc["secretPatterns"].([]any)
	if len(pats) != 1 || pats[0] != "custom.secret" {
		t.Fatalf("secretPatterns lost: %s", string(rawCfg))
	}
	if _, ok := doc["release"].(map[string]any); !ok {
		t.Fatalf("release section missing: %s", string(rawCfg))
	}

	// Release workflow must exist and include draft + prerelease guard.
	wfBytes, err := os.ReadFile(filepath.Join(dir, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	wf := string(wfBytes)
	for _, must := range []string{"v*.*.*", "--draft", "--prerelease --latest=false", "SHA256SUMS.txt"} {
		if !strings.Contains(wf, must) {
			t.Errorf("workflow missing %q", must)
		}
	}

	// Second plan must report everything kept and ready=false.
	plan2, err := mgr.ReleaseSetupPlan("", "tag_workflow")
	if err != nil {
		t.Fatal(err)
	}
	if plan2.Ready {
		t.Fatalf("second plan must not be ready when all files exist: %+v", plan2.Files)
	}
	for _, f := range plan2.Files {
		if f.Action != "keep" {
			t.Errorf("expected keep for %s, got %s", f.Path, f.Action)
		}
	}
}

func TestReleaseSetupPlanAndApplyCustomScript(t *testing.T) {
	dir, _ := newTempRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"demo"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := switchLive(t, dir)
	plan, err := mgr.ReleaseSetupPlan("", "custom_script")
	if err != nil {
		t.Fatal(err)
	}
	if plan.DetectedStack != "node" || plan.Style != "custom_script" || !plan.Ready {
		t.Fatalf("unexpected plan: stack=%s style=%s ready=%v", plan.DetectedStack, plan.Style, plan.Ready)
	}
	if _, err := mgr.ApplyReleaseSetup("", "custom_script", plan.Fingerprint); err != nil {
		t.Fatalf("ApplyReleaseSetup: %v", err)
	}
	scriptPath := filepath.Join(dir, "scripts", "create-release.sh")
	st, err := os.Stat(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode()&0o111 == 0 {
		t.Fatalf("expected executable script mode, got %v", st.Mode())
	}
	cfg := loadReleaseConfig(dir)
	if cfg.Mode != "run_script" || cfg.Script != "./scripts/create-release.sh" {
		t.Fatalf("unexpected release config: %+v", cfg)
	}
	hasDry := false
	for _, p := range cfg.Params {
		if p.Key == "DRY_RUN" && p.Type == "boolean" && p.Default == "true" {
			hasDry = true
		}
	}
	if !hasDry {
		t.Fatalf("expected DRY_RUN boolean default=true param, got %+v", cfg.Params)
	}
}

func TestReleaseSetupGuardsAndSecretClean(t *testing.T) {
	dir, _ := newTempRepo(t)
	mgr := switchLive(t, dir)

	plan, err := mgr.ReleaseSetupPlan("go", "custom_script")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ApplyReleaseSetup("go", "custom_script", "wrong-fp"); err == nil {
		t.Fatal("must reject mismatched fingerprint")
	}

	// Verify AI prompt and generated files pass GitArc's secret scanner cleanly.
	promptFile := filepath.Join(dir, "ai_prompt.txt")
	if err := os.WriteFile(promptFile, []byte(plan.AIPrompt), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := ScanPathsForSecrets(dir, true, []string{"ai_prompt.txt"}, DefaultGuardConfig); len(res.Findings) > 0 {
		t.Fatalf("AI prompt triggered secret scanner: %+v", res.Findings)
	}
	for _, f := range plan.Files {
		if f.Content == "" {
			continue
		}
		tmpName := "tpl_" + strings.ReplaceAll(f.Path, "/", "_")
		if err := os.WriteFile(filepath.Join(dir, tmpName), []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
		if res := ScanPathsForSecrets(dir, true, []string{tmpName}, DefaultGuardConfig); len(res.Findings) > 0 {
			t.Fatalf("template %s triggered secret scanner: %+v", f.Path, res.Findings)
		}
	}

	// Team mode blocks writes while still returning the read-only AI prompt.
	mgr.SetTeamMode(true)
	t.Cleanup(func() { mgr.SetTeamMode(false) })
	tPlan, err := mgr.ReleaseSetupPlan("go", "tag_workflow")
	if err != nil {
		t.Fatal(err)
	}
	if tPlan.Ready || len(tPlan.Blockers) == 0 || !strings.Contains(tPlan.AIPrompt, "GITARC_RELEASE_VERSION") {
		t.Fatalf("unexpected team mode plan: ready=%v blockers=%v", tPlan.Ready, tPlan.Blockers)
	}
	if _, err := mgr.ApplyReleaseSetup("go", "tag_workflow", plan.Fingerprint); err == nil {
		t.Fatal("team mode must block ApplyReleaseSetup")
	}

	// No-project state must reject both plan and apply.
	oldWD, _ := os.Getwd()
	empty := t.TempDir()
	if err := os.Chdir(empty); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(oldWD) })
	noProj := NewManager(empty)
	if !noProj.NoProject() {
		t.Fatalf("expected NoProject()=true in empty dir, got false")
	}
	if _, err := noProj.ReleaseSetupPlan("", ""); err == nil {
		t.Fatal("NoProject must reject ReleaseSetupPlan")
	}
	if _, err := noProj.ApplyReleaseSetup("", "", "x"); err == nil {
		t.Fatal("NoProject must reject ApplyReleaseSetup")
	}
}

func TestReleaseSetupSimMode(t *testing.T) {
	mgr := NewManager("")
	plan, err := mgr.ReleaseSetupPlan("rust", "custom_script")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Mode != "simulation" || plan.Stack != "rust" || plan.Style != "custom_script" || !plan.Ready || plan.Fingerprint == "" {
		t.Fatalf("unexpected sim plan: %+v", plan)
	}
	res, err := mgr.ApplyReleaseSetup("rust", "custom_script", plan.Fingerprint)
	if err != nil || !res.OK || len(res.WrittenFiles) != 3 {
		t.Fatalf("unexpected sim apply: res=%+v err=%v", res, err)
	}
}
