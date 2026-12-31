package gitengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitarc/internal/model"
)

func TestReleasePlanAndTagApply(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, run := newGitHubLikeRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n## [Yayımlanmamış]\n\n- **Yeni özellik:** deneme maddesi\n\n## [0.1.0] - 2026-01-01\n- ilk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "CHANGELOG.md")
	run("commit", "-m", "docs: changelog")
	run("tag", "-a", "v0.1.0", "-m", "v0.1.0")
	// Etiketli commit'ten yeni sürüm kesilemez (releaseAlreadyTaggedBlocker): etiketten sonra yeni bir değişiklik gelir.
	if err := os.WriteFile(filepath.Join(dir, "yeni.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "yeni.txt")
	run("commit", "-m", "feat: etiketten sonra yeni iş")
	run("push", "-u", "origin", "main", "--tags")

	mgr := switchLive(t, dir)
	plan, err := mgr.ReleasePlan("", "tag_release")
	if err != nil {
		t.Fatalf("ReleasePlan error: %v", err)
	}
	if !plan.Ready || plan.Version != "v0.1.1" || plan.SuggestedMinor != "v0.2.0" || plan.SuggestedMajor != "v1.0.0" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if !strings.Contains(plan.Notes, "deneme maddesi") {
		t.Fatalf("expected changelog notes, got: %q", plan.Notes)
	}

	// Wrong confirm must be rejected
	if _, err := mgr.ApplyRelease("v0.1.1", "tag_release", "", "wrong-fp", nil); err == nil {
		t.Fatal("wrong confirm must fail")
	}
	// Team mode must block release
	mgr.SetTeamMode(true)
	if pTeam, err := mgr.ReleasePlan("v0.1.1", "tag_release"); err != nil || pTeam.Ready {
		t.Fatalf("team mode should block release: %+v %v", pTeam, err)
	}
	mgr.SetTeamMode(false)

	res, err := mgr.ApplyRelease("v0.1.1", "tag_release", plan.Notes, plan.Fingerprint, nil)
	if err != nil {
		t.Fatalf("ApplyRelease(tag_release) error: %v", err)
	}
	if !res.OK || res.Tag != "v0.1.1" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if out, _, err := runCmd(context.Background(), dir, "git", "tag", "-l", "v0.1.1"); err != nil || strings.TrimSpace(out) != "v0.1.1" {
		t.Fatalf("tag v0.1.1 should exist locally: %q %v", out, err)
	}
	// Auto-archive: CHANGELOG.md should be dated on chore/changelog-v0.1.1 without touching main
	if cur := strings.TrimSpace(mustGit(t, dir, "branch", "--show-current")); cur != "main" {
		t.Fatalf("active branch must remain main, got %q", cur)
	}
	archivedCL := mustGit(t, dir, "show", "chore/changelog-v0.1.1:CHANGELOG.md")
	if !strings.Contains(archivedCL, "## [0.1.1] - ") || !strings.Contains(archivedCL, "## [Yayımlanmamış]") {
		t.Fatalf("expected auto-archived CHANGELOG on chore/changelog-v0.1.1, got: %q", archivedCL)
	}
}

func TestReleasePRUpdatesChangelogInIsolatedWorktree(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, run := newGitHubLikeRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte("# Changelog\n\n## [Unreleased]\n\n- feat: release studio\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "CHANGELOG.md")
	run("commit", "-m", "docs: unreleased")
	run("push", "-u", "origin", "main")

	mgr := switchLive(t, dir)
	plan, err := mgr.ReleasePlan("v0.2.0", "release_pr")
	if err != nil || !plan.Ready {
		t.Fatalf("ReleasePlan(release_pr) failed: %+v %v", plan, err)
	}
	res, err := mgr.ApplyRelease("v0.2.0", "release_pr", "", plan.Fingerprint, nil)
	if err != nil {
		t.Fatalf("ApplyRelease(release_pr) failed: %v", err)
	}
	if !res.OK || res.Branch != "release/v0.2.0" {
		t.Fatalf("unexpected release_pr result: %+v", res)
	}
	// Active working tree must remain on main (Zero-Touch!)
	if cur := strings.TrimSpace(mustGit(t, dir, "branch", "--show-current")); cur != "main" {
		t.Fatalf("active branch must remain main, got %q", cur)
	}
	// CHANGELOG on release/v0.2.0 must contain dated [0.2.0] heading
	cl := mustGit(t, dir, "show", "release/v0.2.0:CHANGELOG.md")
	if !strings.Contains(cl, "## [0.2.0] - ") || !strings.Contains(cl, "## [Unreleased]") {
		t.Fatalf("CHANGELOG on release/v0.2.0 should be dated with fresh Unreleased header: %q", cl)
	}
}

func TestReleaseCustomScriptAndPathGuard(t *testing.T) {
	isoHome(t)
	dir, run := newTempRepo(t)
	scriptDir := filepath.Join(dir, "scripts")
	if err := os.MkdirAll(scriptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(scriptDir, "create-release.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\necho \"::step::Key ready ($GENERATE_KEY)\"\necho \"RELEASED:$GITARC_RELEASE_VERSION:$1:$SIGN_KEY_PATH:$EVIL_VAR\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-m", "chore: add release script")

	// Path traversal must be rejected
	if _, err := resolveRepoScript(dir, "../../etc/passwd"); err == nil {
		t.Fatal("path traversal script must be rejected")
	}

	mgr := NewManager(dir)
	// SaveReleaseConfig writes .gitarc.json visually and discovers scripts/
	savedPlan, err := mgr.SaveReleaseConfig(model.ReleaseConfig{
		Mode:   "run_script",
		Script: "./scripts/create-release.sh",
		Params: []model.ReleaseParam{
			{Key: "SIGN_KEY_PATH", Label: "Key", Type: "text", Default: "/tmp/default.key"},
			{Key: "GENERATE_KEY", Label: "Gen", Type: "boolean", Default: "true"},
		},
	})
	if err != nil {
		t.Fatalf("SaveReleaseConfig failed: %v", err)
	}
	if len(savedPlan.DiscoveredScripts) == 0 || savedPlan.DiscoveredScripts[0] != "./scripts/create-release.sh" {
		t.Fatalf("expected discovered script, got: %+v", savedPlan.DiscoveredScripts)
	}
	run("add", ".gitarc.json")
	run("commit", "-m", "chore: save gitarc config")

	plan, err := mgr.ReleasePlan("v1.0.0", "run_script")
	if err != nil || !plan.Ready {
		t.Fatalf("ReleasePlan(run_script) failed: %+v %v", plan, err)
	}
	res, err := mgr.ApplyRelease("v1.0.0", "run_script", "notes", plan.Fingerprint, map[string]string{
		"SIGN_KEY_PATH": "/tmp/custom.key",
		"GENERATE_KEY":  "false",
		"EVIL_VAR":      "must-not-pass",
	})
	if err != nil {
		t.Fatalf("ApplyRelease(run_script) failed: %v", err)
	}
	if !strings.Contains(res.Output, "RELEASED:v1.0.0:v1.0.0:/tmp/custom.key:") || strings.Contains(res.Output, "must-not-pass") {
		t.Fatalf("expected allowlisted params only, got: %q", res.Output)
	}
	if len(res.ParsedSteps) != 1 || res.ParsedSteps[0] != "Key ready (false)" {
		t.Fatalf("expected parsed ::step:: lines, got: %+v", res.ParsedSteps)
	}
}

func TestDiscoverRepoScriptsFindsRootAndSubdirReleaseScriptsFirst(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{"create-release.sh", "scripts/other.sh", "go/scripts/create-release.sh", "tools/release/make-release.sh", "unrelated.sh"} {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	got := discoverRepoScripts(dir)
	if len(got) != 4 {
		t.Fatalf("expected 4 scripts (including go/scripts/create-release.sh, excluding unrelated root script), got: %+v", got)
	}
	foundGoScript := false
	for _, s := range got[:3] {
		if s == "./go/scripts/create-release.sh" {
			foundGoScript = true
		}
	}
	if !foundGoScript {
		t.Fatalf("expected ./go/scripts/create-release.sh among top release scripts: %+v", got)
	}
}

func TestReleaseMainCIGateBlocksPublishWhileRunningOrFailing(t *testing.T) {
	for _, act := range []string{"tag_release", "run_script"} {
		if b, _ := releaseMainCIGate(act, "RUNNING", "main"); b == "" {
			t.Errorf("%s with RUNNING main CI must be blocked", act)
		}
		if b, _ := releaseMainCIGate(act, "FAILURE", "main"); b == "" {
			t.Errorf("%s with FAILURE main CI must be blocked", act)
		}
		if b, w := releaseMainCIGate(act, "SUCCESS", "main"); b != "" || w != "" {
			t.Errorf("%s with SUCCESS main CI must be allowed, got b=%q w=%q", act, b, w)
		}
	}
	// release_pr only warns, never blocks preparing a CHANGELOG PR
	if b, w := releaseMainCIGate("release_pr", "RUNNING", "main"); b != "" || w == "" {
		t.Errorf("release_pr with RUNNING should warn only, got b=%q w=%q", b, w)
	}
}

func TestIsDryRunRelease(t *testing.T) {
	params := []model.ReleaseParam{{Key: "DRY_RUN", Type: "boolean", Default: "false"}}
	if isDryRunRelease(params, nil) {
		t.Error("default false should not be dry-run")
	}
	if !isDryRunRelease(params, map[string]string{"DRY_RUN": "true"}) {
		t.Error("explicit DRY_RUN=true should be dry-run")
	}
	defTrue := []model.ReleaseParam{{Key: "DRY_RUN", Type: "boolean", Default: "true"}}
	if !isDryRunRelease(defTrue, nil) {
		t.Error("default true with nil values should be dry-run")
	}
	if isDryRunRelease(defTrue, map[string]string{"DRY_RUN": "false"}) {
		t.Error("explicit DRY_RUN=false should override default true")
	}
}

func TestApplyTagRunsToReleaseStatusAndDiag(t *testing.T) {
	rel := &model.ReleaseStatus{Tag: "v0.10.6", State: "DRAFT", URL: "https://github.com/syhgorath/gitarc/releases/tag/v0.10.6"}
	raw := `[
		{"workflowName":"Desktop Packages (macOS / Windows / Linux)","status":"completed","conclusion":"cancelled","url":"https://github.com/syhgorath/gitarc/actions/runs/50158876532","updatedAt":"2026-12-17T21:27:44Z"},
		{"workflowName":"Release Artifacts","status":"completed","conclusion":"success","url":"https://github.com/syhgorath/gitarc/actions/runs/50158876500","updatedAt":"2026-12-17T21:14:00Z"}
	]`
	applyTagRunsToReleaseStatus(rel, raw)
	if rel.CIState != "FAILURE" || rel.FailedRun != "https://github.com/syhgorath/gitarc/actions/runs/50158876532" || len(rel.Checks) != 2 {
		t.Fatalf("unexpected release status: %+v", rel)
	}
	diag := releaseStatusDiag(rel)
	if diag == nil || diag.Kind != "release_ci_failure" || diag.URL != rel.FailedRun {
		t.Fatalf("expected release_ci_failure diagnostic with rerun URL, got: %+v", diag)
	}

	// Once published and green, no radar diagnostic should be emitted
	okRel := &model.ReleaseStatus{Tag: "v0.10.6", State: "PUBLISHED", CIState: "SUCCESS"}
	if d := releaseStatusDiag(okRel); d != nil {
		t.Fatalf("published green release must not emit radar diag, got: %+v", d)
	}
}

func TestPreReleaseSuggestionOnBetaBranch(t *testing.T) {
	dir, run := newTempRepo(t)
	run("tag", "-a", "v0.10.16", "-m", "v0.10.16")
	run("checkout", "-b", "beta")

	mgr := NewManager(dir)
	plan, err := mgr.ReleasePlan("", "tag_release")
	if err != nil {
		t.Fatalf("ReleasePlan on beta failed: %v", err)
	}
	if plan.Version != "v0.10.17-beta.1" {
		t.Fatalf("expected auto-suggested pre-release v0.10.17-beta.1 on beta branch, got %q", plan.Version)
	}

	// Explicitly typing a stable tag while on beta must emit a clear warning.
	stablePlan, err := mgr.ReleasePlan("v0.10.17", "tag_release")
	if err != nil {
		t.Fatalf("ReleasePlan stable on beta failed: %v", err)
	}
	foundWarn := false
	for _, w := range stablePlan.Warnings {
		if strings.Contains(w, "Kararlı sürüm için") && strings.Contains(w, "v0.10.17-beta.1") {
			foundWarn = true
			break
		}
	}
	if !foundWarn {
		t.Fatalf("expected stable-tag-on-beta warning, got warnings: %+v", stablePlan.Warnings)
	}
}

func TestReleaseAlreadyTaggedBlockerPure(t *testing.T) {
	if got := releaseAlreadyTaggedBlocker("abc1234", nil, "v1.0.1"); got != "" {
		t.Fatalf("etiketsiz commit engellenmemeli: %q", got)
	}
	// Aynı adlı etiket "zaten mevcut" engeliyle raporlanır; burada ikinci kez sayılmaz.
	if got := releaseAlreadyTaggedBlocker("abc1234", []string{"v1.0.1"}, "v1.0.1"); got != "" {
		t.Fatalf("aynı ad çifte engel üretmemeli: %q", got)
	}
	got := releaseAlreadyTaggedBlocker("abc1234", []string{"v1.0.0", "v1.0.0-beta.2"}, "v1.0.1")
	if !strings.Contains(got, "abc1234") || !strings.Contains(got, "v1.0.0, v1.0.0-beta.2") {
		t.Fatalf("engel commit ve etiketleri söylemeli: %q", got)
	}
}

// Yanlış kesim dersi: kararlı kanalın ucu zaten bir sürüm etiketini taşıyorsa (v0.10.19, v0.10.18'in commit'inden) plan ENGELLER;
// yeni değişikliği olan beta ucu ise hazırdır ve kesilecek commit'in konusunu gösterir.
func TestReleasePlanBlocksCommitThatAlreadyCarriesATag(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, _, _ := newChannelRepo(t)
	mgr := switchLive(t, dir)

	stable, err := mgr.ReleasePlanChannel("v0.1.1", "tag_release", "main")
	if err != nil {
		t.Fatal(err)
	}
	if stable.Ready {
		t.Fatalf("v0.1.0 etiketli main ucundan yeni sürüm kesilememeli: %+v", stable)
	}
	if len(stable.TipTags) != 1 || stable.TipTags[0] != "v0.1.0" {
		t.Fatalf("tipTags = %v", stable.TipTags)
	}
	found := false
	for _, b := range stable.Blockers {
		if strings.Contains(b, "zaten v0.1.0 etiketli") {
			found = true
		}
	}
	if !found {
		t.Fatalf("etiketli commit engeli yok: %v", stable.Blockers)
	}

	beta, err := mgr.ReleasePlanChannel("v0.1.1-beta.1", "tag_release", "beta")
	if err != nil {
		t.Fatal(err)
	}
	if !beta.Ready || len(beta.TipTags) != 0 {
		t.Fatalf("yeni commit'li beta ucu hazır olmalı: ready=%v tags=%v blockers=%v", beta.Ready, beta.TipTags, beta.Blockers)
	}
	if beta.TipSubject != "feat: beta betiği" {
		t.Fatalf("tipSubject = %q", beta.TipSubject)
	}
}

func TestReleaseAlreadyCutPure(t *testing.T) {
	msg := "'v1.0.1' etiketi zaten mevcut"
	if ok, notes := releaseAlreadyCut("", []string{"v1.0.1"}, "v1.0.1"); ok || notes != nil {
		t.Fatalf("etiket yoksa 'kesildi' denmemeli: %v %v", ok, notes)
	}
	if ok, _ := releaseAlreadyCut(msg, []string{"v1.0.0"}, "v1.0.1"); ok {
		t.Fatal("etiket başka commit'teyse (ucu taşımıyorsa) gerçek bir çakışmadır, 'kesildi' denmemeli")
	}
	if ok, _ := releaseAlreadyCut(msg, nil, "v1.0.1"); ok {
		t.Fatal("uçta etiket yoksa 'kesildi' denmemeli")
	}
	ok, notes := releaseAlreadyCut(msg, []string{"v1.0.0", "v1.0.1"}, "v1.0.1")
	if !ok || len(notes) != 1 || notes[0] != msg {
		t.Fatalf("etiket uçtaysa 'kesildi' + açıklama beklenir: %v %v", ok, notes)
	}
}

// Kesimden hemen sonra plan yenilenince sürüm etiketi kesilecek commit'in üstündedir: düğme kilitli kalır (çifte kesim yok)
// ama plan bunu "kesildi" olarak işaretler; başka bir sürüm adı ise işaretlenmez.
func TestReleasePlanMarksJustCutVersionAsAlreadyCut(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, _, _ := newChannelRepo(t)
	mgr := switchLive(t, dir)

	cut, err := mgr.ReleasePlanChannel("v0.1.0", "tag_release", "main")
	if err != nil {
		t.Fatal(err)
	}
	if cut.Ready || !cut.AlreadyCut || len(cut.CutNotes) != 1 || !strings.Contains(cut.CutNotes[0], "zaten mevcut") {
		t.Fatalf("kesilmiş sürüm işaretlenmeli ve kilitli kalmalı: ready=%v alreadyCut=%v notes=%v", cut.Ready, cut.AlreadyCut, cut.CutNotes)
	}
	inBlockers := false
	for _, b := range cut.Blockers {
		if b == cut.CutNotes[0] {
			inBlockers = true
		}
	}
	if !inBlockers {
		t.Fatalf("not hâlâ engeller arasında olmalı (sunucu kilidi): %v", cut.Blockers)
	}

	other, err := mgr.ReleasePlanChannel("v0.1.1", "tag_release", "main")
	if err != nil {
		t.Fatal(err)
	}
	if other.AlreadyCut || len(other.CutNotes) != 0 {
		t.Fatalf("etiketi olmayan sürüm 'kesildi' sayılmamalı: %+v", other.CutNotes)
	}
	if other.Ready || !other.TipAlreadyTagged || other.TipTaggedNote == "" {
		t.Fatalf("başka etiketli commit ayrı işaretlenmeli ve kilitli kalmalı: ready=%v tipAlreadyTagged=%v note=%q", other.Ready, other.TipAlreadyTagged, other.TipTaggedNote)
	}
	noteInBlockers := false
	for _, b := range other.Blockers {
		if b == other.TipTaggedNote {
			noteInBlockers = true
		}
	}
	if !noteInBlockers {
		t.Fatalf("tipTaggedNote hâlâ engeller arasında olmalı (sunucu kilidi): %v", other.Blockers)
	}
}
