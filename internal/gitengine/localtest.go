package gitengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gitarc/internal/model"
)

var (
	reLocalTestPresetID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}$`)

	localTestProgMu    sync.RWMutex
	localTestProgState = map[string]*model.LocalTestProgress{}
	localTestCancels   = map[string]context.CancelFunc{}
	localTestStoppedBy = map[string]bool{}
)

type gitarcLocalTestFile struct {
	LocalTest model.LocalTestConfig `json:"localTest"`
}

func sanitizeLocalTestConfig(cfg model.LocalTestConfig) model.LocalTestConfig {
	cfg.Script = strings.TrimSpace(cfg.Script)
	var presets []model.LocalTestPreset
	seen := map[string]bool{}
	for _, p := range cfg.Presets {
		id := strings.TrimSpace(p.ID)
		if !reLocalTestPresetID.MatchString(id) || seen[id] {
			continue
		}
		seen[id] = true
		lbl := strings.TrimSpace(p.Label)
		if lbl == "" {
			lbl = id
		}
		var args []string
		for _, a := range p.Args {
			if t := strings.TrimSpace(a); t != "" {
				args = append(args, t)
			}
		}
		presets = append(presets, model.LocalTestPreset{
			ID:          id,
			Label:       lbl,
			Args:        args,
			LongRunning: p.LongRunning,
		})
	}
	cfg.Presets = presets

	var params []model.ReleaseParam
	for _, p := range cfg.Params {
		k := strings.TrimSpace(p.Key)
		if !reParamKey.MatchString(k) || isForbiddenReleaseEnvKey(k) {
			continue
		}
		typ := strings.TrimSpace(p.Type)
		if typ != "boolean" {
			typ = "text"
		}
		lbl := strings.TrimSpace(p.Label)
		if lbl == "" {
			lbl = k
		}
		params = append(params, model.ReleaseParam{
			Key:     k,
			Label:   lbl,
			Type:    typ,
			Default: strings.TrimSpace(p.Default),
		})
	}
	cfg.Params = params
	return cfg
}

func defaultLocalTestPresets() []model.LocalTestPreset {
	return []model.LocalTestPreset{
		{ID: "quick", Label: "⚡ Hızlı Test", Args: []string{"quick"}},
		{ID: "full", Label: "🧪 Tam Test (CI eşleniği)", Args: []string{"full"}},
		{ID: "run", Label: "▶ Canlı Dene", Args: []string{"run"}, LongRunning: true},
	}
}

func defaultLocalTestConfig(stack string) model.LocalTestConfig {
	cfg := model.LocalTestConfig{
		Script:  "./scripts/local-test.sh",
		Presets: defaultLocalTestPresets(),
	}
	if stack == "go" {
		cfg.Params = []model.ReleaseParam{
			{Key: "RACE", Label: "Race detector (-race)", Type: "boolean", Default: "true"},
		}
	}
	return cfg
}

func loadLocalTestConfig(repoPath string) (model.LocalTestConfig, bool) {
	data, err := os.ReadFile(filepath.Join(repoPath, ".gitarc.json"))
	if err != nil {
		return model.LocalTestConfig{}, false
	}
	var parsed gitarcLocalTestFile
	if err := json.Unmarshal(data, &parsed); err != nil {
		return model.LocalTestConfig{}, false
	}
	cfg := sanitizeLocalTestConfig(parsed.LocalTest)
	hasCfg := cfg.Script != "" || len(cfg.Presets) > 0
	if hasCfg && len(cfg.Presets) == 0 {
		cfg.Presets = []model.LocalTestPreset{
			{ID: "quick", Label: "⚡ Hızlı Test", Args: []string{"quick"}},
			{ID: "full", Label: "🧪 Tam Test (CI eşleniği)", Args: []string{"full"}},
		}
	}
	return cfg, hasCfg
}

func findLocalTestPreset(cfg model.LocalTestConfig, id string) (model.LocalTestPreset, bool) {
	presets := cfg.Presets
	if len(presets) == 0 {
		presets = defaultLocalTestPresets()
	}
	want := strings.TrimSpace(id)
	if want == "" {
		return presets[0], true
	}
	for _, p := range presets {
		if p.ID == want {
			return p, true
		}
	}
	return presets[0], false
}

func localTestPresetArgs(p model.LocalTestPreset) []string {
	if len(p.Args) > 0 {
		return append([]string(nil), p.Args...)
	}
	return []string{p.ID}
}

func buildLocalTestScriptTemplate(repoName, stack string) string {
	app := sanitizeReleaseArtifactName(repoName)
	var quickCmd, fullCmd, runCmd string
	switch stack {
	case "go":
		quickCmd = `echo "::step::go vet & fast unit tests"
    go vet ./...
    go test ./...`
		fullCmd = `echo "::step::go vet & full tests"
    go vet ./...
    if [ "${RACE:-true}" = "true" ]; then
      go test -count=1 -race ./...
    else
      go test -count=1 ./...
    fi
    echo "::step::go build check"
    go build -o /dev/null .`
		runCmd = fmt.Sprintf(`echo "::step::building %s"
    TMP_BIN="$(mktemp "${TMPDIR:-/tmp}/%s-local.XXXXXX")"
    cleanup() { rm -f "$TMP_BIN"; }
    trap cleanup INT TERM EXIT
    go build -o "$TMP_BIN" .
    echo "::step::starting %s"
    "$TMP_BIN"`, app, app, app)
	case "node":
		quickCmd = `echo "::step::node fast tests"
    npm test --if-present`
		fullCmd = `echo "::step::install, test & build"
    if [ -f package-lock.json ]; then npm ci; else npm install; fi
    npm test --if-present
    npm run build --if-present`
		runCmd = `echo "::step::starting dev server"
    npm start`
	case "python":
		quickCmd = `echo "::step::pytest fast run"
    pytest -q`
		fullCmd = `echo "::step::pytest full run"
    pytest -v`
		runCmd = `echo "::step::no default run command configured — edit scripts/local-test.sh"
    exit 0`
	case "rust":
		quickCmd = `echo "::step::cargo check & unit tests"
    cargo check
    cargo test`
		fullCmd = `echo "::step::cargo test & release build"
    cargo test
    cargo build --release`
		runCmd = `echo "::step::cargo run"
    cargo run`
	default:
		quickCmd = `echo "::step::quick check (customize scripts/local-test.sh for your project)"
    git status --short`
		fullCmd = `echo "::step::full check (customize scripts/local-test.sh to mirror CI)"
    git status --short`
		runCmd = `echo "::step::customize the run preset in scripts/local-test.sh"
    exit 0`
	}

	return fmt.Sprintf(`#!/bin/sh
# GitArc Local Test Studio uyumlu yerel test betiği (.gitarc.json -> localTest).
# Ortam değişkenleri:
#   GITARC_TEST_PRESET    quick | full | run
#   GITARC_TEST_BRANCH    seçili dal (boşsa aktif çalışma alanı)
#   GITARC_TEST_SHA       çalıştırılan commit SHA'sı
#   GITARC_TEST_WORKTREE  izole worktree içinde koşuyorsa true
set -eu

PRESET="${GITARC_TEST_PRESET:-${1:-quick}}"
echo "::step::Local test preset: ${PRESET}"

case "$PRESET" in
  quick)
    %s
    ;;
  full)
    %s
    ;;
  run)
    %s
    ;;
  *)
    echo "error: unknown preset '${PRESET}' (expected: quick | full | run)" >&2
    exit 1
    ;;
esac

echo "::step::Local test (${PRESET}) finished"
`, quickCmd, fullCmd, runCmd)
}

func buildLocalTestSetupConfigFile(repoPath, stack string, hasConfigFile, hasConfig bool) model.ReleaseSetupFile {
	if hasConfig {
		return model.ReleaseSetupFile{
			Path:    ".gitarc.json",
			Action:  "keep",
			Summary: "Mevcut localTest ayarı korunuyor.",
		}
	}
	doc := map[string]any{}
	if hasConfigFile {
		if raw, err := os.ReadFile(filepath.Join(repoPath, ".gitarc.json")); err == nil {
			_ = json.Unmarshal(raw, &doc)
		}
	}
	doc["localTest"] = defaultLocalTestConfig(stack)
	encoded, _ := json.MarshalIndent(doc, "", "  ")
	action := "create"
	summary := "GitArc Local Test yapılandırması oluşturulur."
	if hasConfigFile {
		action = "update"
		summary = "Mevcut .gitarc.json (release/güvenlik ayarları) korunur; yalnızca localTest bölümü eklenir."
	}
	return model.ReleaseSetupFile{
		Path:    ".gitarc.json",
		Action:  action,
		Summary: summary,
		Content: string(encoded) + "\n",
	}
}

func buildLocalTestSetupFiles(repoPath, repoName, stack string, hasConfigFile, hasConfig, hasScript bool) []model.ReleaseSetupFile {
	files := []model.ReleaseSetupFile{
		buildLocalTestSetupConfigFile(repoPath, stack, hasConfigFile, hasConfig),
	}
	const scriptRel = "scripts/local-test.sh"
	if hasScript {
		files = append(files, model.ReleaseSetupFile{
			Path:    scriptRel,
			Action:  "keep",
			Summary: "Mevcut scripts/local-test.sh korunuyor.",
		})
	} else {
		files = append(files, model.ReleaseSetupFile{
			Path:       scriptRel,
			Action:     "create",
			Summary:    fmt.Sprintf("%s için quick / full / run kipli ve ::step:: destekli yerel test betiği oluşturulur (chmod +x).", stack),
			Content:    buildLocalTestScriptTemplate(repoName, stack),
			Executable: true,
		})
	}
	return files
}

func buildLocalTestAIPrompt(p model.LocalTestPlan, existingWFs []string) string {
	var b strings.Builder
	b.WriteString("Bu depoyu GitArc Local Test Stüdyosu ile uyumlu hale getir.\n\n")
	b.WriteString("## Depo Özeti\n")
	fmt.Fprintf(&b, "- Depo: %s\n", p.RepoName)
	fmt.Fprintf(&b, "- Varsayılan dal: %s\n", p.DefaultBranch)
	fmt.Fprintf(&b, "- Algılanan / seçilen teknoloji: %s / %s\n", p.DetectedStack, p.Stack)
	fmt.Fprintf(&b, "- `.gitarc.json` localTest ayarı: %s\n", boolYesNo(p.HasConfig))
	fmt.Fprintf(&b, "- `scripts/local-test.sh`: %s\n", boolYesNo(p.HasScript))
	if len(existingWFs) > 0 {
		fmt.Fprintf(&b, "- Mevcut workflow'lar (özellikle CI adımlarını `full` kipinde yansıt): %s\n", strings.Join(existingWFs, ", "))
	}
	if len(p.DiscoveredScripts) > 0 {
		fmt.Fprintf(&b, "- Bulunan betikler: %s\n", strings.Join(p.DiscoveredScripts, ", "))
	}

	b.WriteString("\n## GitArc Local Test Sözleşmesi\n")
	b.WriteString("1. `.gitarc.json` içine yalnızca `localTest` nesnesi ekle; mevcut `release`, `secretPatterns`, `contentPatterns`, `noGitAddAll` anahtarlarını koru.\n")
	b.WriteString("2. Betik konumu kuralı: yeni betik oluşturacaksan mutlaka `scripts/local-test.sh` altına koy (`chmod +x`). Depoda zaten bir test/deneme betiği varsa yerini değiştirmeden `.gitarc.json` içindeki `localTest.script` alanıyla bağla.\n")
	b.WriteString("3. `localTest.presets`: en az `quick` (hızlı lint/birim test) ve `full` (CI eşleniği) tanımla; gerekiyorsa `longRunning: true` ile `run` (canlı dene) ekle.\n")
	b.WriteString("4. GitArc betiğe şunları verir:\n")
	b.WriteString("   - `$1` ve `GITARC_TEST_PRESET`: seçili kip (`quick` | `full` | `run`)\n")
	b.WriteString("   - `GITARC_TEST_BRANCH`: seçili dal (boşsa aktif çalışma alanı)\n")
	b.WriteString("   - `GITARC_TEST_SHA`: çalıştırılan commit SHA'sı\n")
	b.WriteString("   - `GITARC_TEST_WORKTREE`: izole worktree içinde koşuyorsa `true`\n")
	b.WriteString("   - Yalnızca `localTest.params` içinde beyan edilen güvenli anahtarlar (`^[A-Z][A-Z0-9_]{0,40}$`; `PATH`, `GH_TOKEN`, `GITHUB_TOKEN`, `AWS_*`, `GIT_*`, `SSH_*`, `LD_*`, `NODE_OPTIONS` yasak)\n")
	b.WriteString("5. Betik stdout'a `::step::Adım açıklaması` yazdıkça GitArc arayüzünde canlı ilerleme adımı olarak görünür.\n")
	b.WriteString("6. `longRunning` kipinde `trap 'cleanup' INT TERM EXIT` kullanarak alt süreçleri ve geçici dosyaları temiz kapat.\n\n")
	b.WriteString("## Güvenlik & Çalışma Kuralları\n")
	b.WriteString("- Token, parola veya özel anahtarları asla repoya yazma.\n")
	b.WriteString("- Var olan betikleri körlemesine ezme.\n")
	b.WriteString("- İşi bitirince oluşturduğun/güncellediğin dosyaları ve test sonucunu özetle; kullanıcı istemeden commit/push yapma.\n")
	return b.String()
}

func localTestFingerprint(script, preset, branch, headSHA string) string {
	sum := sha256.Sum256([]byte(script + "|" + preset + "|" + branch + "|" + headSHA))
	return hex.EncodeToString(sum[:8])
}

// LocalTestPlan returns a read-only plan for running local tests or setting up scripts/local-test.sh.
func (m *Manager) LocalTestPlan(stack, preset, branch string) (model.LocalTestPlan, error) {
	if m.NoProject() {
		return model.LocalTestPlan{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if live, ok := m.activeLiveRepo(); ok {
		return m.localTestPlanLive(live, stack, preset, branch)
	}
	return m.localTestPlanSim(stack, preset, branch)
}

func availableLocalTestBranches(snap model.CockpitSnapshot) []string {
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		n := strings.TrimSpace(name)
		if n == "" || seen[n] || strings.Contains(n, " ") {
			return
		}
		if validateBranchName(n) != nil {
			return
		}
		seen[n] = true
		out = append(out, n)
	}
	add(snap.Repo.DefaultBranch)
	add(snap.Repo.CurrentBranch)
	for _, b := range snap.Branches {
		if b.ID == "local-wip-working-tree" || b.ID == "local-spine-unpushed" || b.HistoryOnly {
			continue
		}
		if b.HasLocal && b.State == "open" {
			add(b.Name)
		}
	}
	sort.Strings(out)
	return out
}

func (m *Manager) localTestPlanLive(live *repoEntry, stack, preset, branch string) (model.LocalTestPlan, error) {
	snap, err := m.Snapshot()
	if err != nil {
		return model.LocalTestPlan{}, err
	}
	repoName := snap.Repo.Name
	if repoName == "" {
		repoName = filepath.Base(live.path)
	}
	defBranch := snap.Repo.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}
	headSHA := ""
	if out, _, err := runCmd(context.Background(), live.path, "git", "rev-parse", "--short=7", "HEAD"); err == nil {
		headSHA = strings.TrimSpace(out)
	}

	detected := detectProjectStack(live.path)
	normStack := normalizeSetupStack(stack, detected)
	cfg, hasConfig := loadLocalTestConfig(live.path)
	_, cfgFileErr := os.Stat(filepath.Join(live.path, ".gitarc.json"))
	hasConfigFile := cfgFileErr == nil
	scriptCheckPath := cfg.Script
	if scriptCheckPath == "" {
		scriptCheckPath = "./scripts/local-test.sh"
	}
	_, scriptErr := resolveRepoScript(live.path, scriptCheckPath)
	hasScript := scriptErr == nil

	if !hasConfig && len(cfg.Presets) == 0 {
		cfg.Presets = defaultLocalTestPresets()
	}
	selPreset, _ := findLocalTestPreset(cfg, preset)
	selBranch := strings.TrimSpace(branch)

	existingWFs, _ := listRepoWorkflows(live.path)
	discovered := discoverRepoScripts(live.path)
	setupFiles := buildLocalTestSetupFiles(live.path, repoName, normStack, hasConfigFile, hasConfig, hasScript)

	plan := model.LocalTestPlan{
		Mode:              "live",
		RepoName:          repoName,
		DefaultBranch:     defBranch,
		CurrentBranch:     snap.Repo.CurrentBranch,
		HeadSHA:           headSHA,
		DetectedStack:     detected,
		Stack:             normStack,
		HasConfig:         hasConfig,
		HasScript:         hasScript,
		Config:            cfg,
		DiscoveredScripts: discovered,
		AvailableBranches: availableLocalTestBranches(snap),
		SelectedPreset:    selPreset.ID,
		SelectedBranch:    selBranch,
		SetupFiles:        setupFiles,
	}
	plan.AIPrompt = buildLocalTestAIPrompt(plan, existingWFs)

	if selBranch != "" {
		if err := validateBranchName(selBranch); err != nil {
			plan.Blockers = append(plan.Blockers, fmt.Sprintf("geçersiz dal adı: %v", err))
		}
	}
	if m.IsTeamMode() {
		plan.Blockers = append(plan.Blockers, "Team Server modunda yerel test betiği çalıştırılamaz ve depo dosyaları değiştirilemez")
	}
	if cfg.Script == "" {
		plan.Blockers = append(plan.Blockers, ".gitarc.json içinde localTest.script tanımlı değil (aşağıdan tek tıkla kurun veya mevcut betiği bağlayın)")
	} else if !hasScript {
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("localTest.script bulunamadı veya geçersiz: %q", cfg.Script))
	} else {
		args := localTestPresetArgs(selPreset)
		plan.CommandPreview = strings.TrimSpace(cfg.Script + " " + strings.Join(args, " "))
		if selBranch != "" {
			plan.CommandPreview += fmt.Sprintf("  (izole worktree: %s)", selBranch)
		}
	}

	plan.CanRun = len(plan.Blockers) == 0 && cfg.Script != "" && hasScript
	if plan.CanRun {
		plan.Fingerprint = localTestFingerprint(cfg.Script, selPreset.ID, selBranch, headSHA)
	}
	plan.SetupReady = !m.IsTeamMode() && releaseSetupWritableCount(setupFiles) > 0
	if plan.SetupReady {
		plan.SetupFingerprint = releaseSetupFingerprint(normStack, "local_test", setupFiles)
	}
	return plan, nil
}

func (m *Manager) localTestPlanSim(stack, preset, branch string) (model.LocalTestPlan, error) {
	snap, err := m.Snapshot()
	if err != nil {
		return model.LocalTestPlan{}, err
	}
	detected := "go"
	normStack := normalizeSetupStack(stack, detected)
	repoName := snap.Repo.Name
	if repoName == "" {
		repoName = "demo-repo"
	}
	defBranch := snap.Repo.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}
	headSHA := "9f10b77"
	if len(snap.Nodes) > 0 {
		headSHA = snap.Nodes[len(snap.Nodes)-1].ShortSHA
	}
	cfg := defaultLocalTestConfig(normStack)
	selPreset, _ := findLocalTestPreset(cfg, preset)
	selBranch := strings.TrimSpace(branch)
	setupFiles := buildLocalTestSetupFiles("", repoName, normStack, false, false, false)

	plan := model.LocalTestPlan{
		Mode:              "simulation",
		RepoName:          repoName,
		DefaultBranch:     defBranch,
		CurrentBranch:     defBranch,
		HeadSHA:           headSHA,
		DetectedStack:     detected,
		Stack:             normStack,
		HasConfig:         false,
		HasScript:         false,
		Config:            cfg,
		DiscoveredScripts: []string{"./scripts/local-test.sh"},
		AvailableBranches: availableLocalTestBranches(snap),
		SelectedPreset:    selPreset.ID,
		SelectedBranch:    selBranch,
		CommandPreview:    strings.TrimSpace(cfg.Script + " " + strings.Join(localTestPresetArgs(selPreset), " ")),
		SetupFiles:        setupFiles,
	}
	plan.AIPrompt = buildLocalTestAIPrompt(plan, []string{".github/workflows/ci.yml"})
	plan.CanRun = !m.IsTeamMode()
	if m.IsTeamMode() {
		plan.Blockers = append(plan.Blockers, "Team Server modunda yerel test betiği çalıştırılamaz")
	}
	if plan.CanRun {
		plan.Fingerprint = localTestFingerprint(cfg.Script, selPreset.ID, selBranch, headSHA)
	}
	plan.SetupReady = !m.IsTeamMode() && releaseSetupWritableCount(setupFiles) > 0
	if plan.SetupReady {
		plan.SetupFingerprint = releaseSetupFingerprint(normStack, "local_test", setupFiles)
	}
	return plan, nil
}

// SaveLocalTestConfig updates only the `localTest` key in `.gitarc.json`, preserving all other keys.
func (m *Manager) SaveLocalTestConfig(cfg model.LocalTestConfig) (model.LocalTestPlan, error) {
	if m.NoProject() {
		return model.LocalTestPlan{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if m.IsTeamMode() {
		return model.LocalTestPlan{}, fmt.Errorf("Team Server modunda .gitarc.json değiştirilemez")
	}
	live, isLive := m.activeLiveRepo()
	if !isLive {
		return m.localTestPlanSim("", "", "")
	}
	clean := sanitizeLocalTestConfig(cfg)
	if clean.Script == "" {
		return model.LocalTestPlan{}, fmt.Errorf("localTest.script boş olamaz")
	}
	if _, err := resolveRepoScript(live.path, clean.Script); err != nil {
		return model.LocalTestPlan{}, err
	}
	if len(clean.Presets) == 0 {
		clean.Presets = defaultLocalTestPresets()
	}

	cfgPath := filepath.Join(live.path, ".gitarc.json")
	doc := map[string]any{}
	if raw, err := os.ReadFile(cfgPath); err == nil {
		_ = json.Unmarshal(raw, &doc)
	}
	doc["localTest"] = clean
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return model.LocalTestPlan{}, err
	}
	if err := os.WriteFile(cfgPath, append(encoded, '\n'), 0o644); err != nil {
		return model.LocalTestPlan{}, fmt.Errorf(".gitarc.json yazılamadı: %w", err)
	}
	m.recordLog("ok", "Local Test Ayarı", clean.Script, ".gitarc.json localTest güncellendi", "")
	return m.localTestPlanLive(live, "", "", "")
}

// ApplyLocalTestSetup writes missing localTest setup files without overwriting existing "keep" files.
func (m *Manager) ApplyLocalTestSetup(stack, confirm string) (model.LocalTestSetupResult, error) {
	if m.NoProject() {
		return model.LocalTestSetupResult{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if m.IsTeamMode() {
		return model.LocalTestSetupResult{}, fmt.Errorf("Team Server modunda localTest kurulum dosyaları yazılamaz")
	}
	live, isLive := m.activeLiveRepo()
	if !isLive {
		plan, err := m.localTestPlanSim(stack, "", "")
		if err != nil {
			return model.LocalTestSetupResult{}, err
		}
		if strings.TrimSpace(confirm) == "" || strings.TrimSpace(confirm) != plan.SetupFingerprint {
			return model.LocalTestSetupResult{}, fmt.Errorf("kurulum planı değişti veya onaylanmadı; yeniden önizleyin")
		}
		var written []string
		for _, f := range plan.SetupFiles {
			if f.Action == "create" || f.Action == "update" {
				written = append(written, f.Path)
			}
		}
		snap, _ := m.Snapshot()
		return model.LocalTestSetupResult{
			OK:           true,
			WrittenFiles: written,
			Message:      fmt.Sprintf("✓ Demo: %d localTest şablon dosyası simüle edildi (%s)", len(written), strings.Join(written, ", ")),
			Plan:         plan,
			Snapshot:     snap,
		}, nil
	}

	plan, err := m.localTestPlanLive(live, stack, "", "")
	if err != nil {
		return model.LocalTestSetupResult{}, err
	}
	if !plan.SetupReady {
		return model.LocalTestSetupResult{}, fmt.Errorf("tüm localTest şablon dosyaları zaten mevcut; üzerine yazılmadı")
	}
	if strings.TrimSpace(confirm) == "" || strings.TrimSpace(confirm) != plan.SetupFingerprint {
		return model.LocalTestSetupResult{}, fmt.Errorf("kurulum planı değişti veya onaylanmadı; yeniden önizleyin")
	}

	var written, skipped []string
	for _, f := range plan.SetupFiles {
		if f.Action != "create" && f.Action != "update" {
			skipped = append(skipped, f.Path)
			continue
		}
		dest, err := SafeRepoPath(live.path, f.Path)
		if err != nil {
			return model.LocalTestSetupResult{}, err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return model.LocalTestSetupResult{}, fmt.Errorf("%s klasörü oluşturulamadı: %w", f.Path, err)
		}
		perm := os.FileMode(0o644)
		if f.Executable {
			perm = 0o755
		}
		if err := os.WriteFile(dest, []byte(f.Content), perm); err != nil {
			return model.LocalTestSetupResult{}, fmt.Errorf("%s yazılamadı: %w", f.Path, err)
		}
		written = append(written, f.Path)
	}
	m.recordLog("ok", "Local Test Kurulumu", plan.Stack, fmt.Sprintf("%d dosya hazırlandı", len(written)), strings.Join(written, ", "))
	nextPlan, _ := m.localTestPlanLive(live, plan.Stack, "", "")
	snap, _ := m.Snapshot()
	return model.LocalTestSetupResult{
		OK:           true,
		WrittenFiles: written,
		SkippedFiles: skipped,
		Message:      fmt.Sprintf("✓ %d dosya oluşturuldu/güncellendi (%s).", len(written), strings.Join(written, ", ")),
		Plan:         nextPlan,
		Snapshot:     snap,
	}, nil
}

// LocalTestProgress returns a snapshot of the active project's local test execution progress.
func (m *Manager) LocalTestProgress() model.LocalTestProgress {
	key := m.releaseProgressKey()
	localTestProgMu.RLock()
	defer localTestProgMu.RUnlock()
	p, ok := localTestProgState[key]
	if !ok || p == nil {
		return model.LocalTestProgress{}
	}
	cp := *p
	cp.Steps = append([]model.ReleaseProgressStep(nil), p.Steps...)
	cp.LogLines = append([]string(nil), p.LogLines...)
	return cp
}

func (m *Manager) addLocalTestStepFor(key, text, state string) {
	now := time.Now().Format("15:04:05")
	localTestProgMu.Lock()
	p := localTestProgState[key]
	if p != nil {
		if state == "running" || state == "ok" {
			for i := range p.Steps {
				if p.Steps[i].State == "running" {
					p.Steps[i].State = "ok"
				}
			}
		}
		p.Steps = append(p.Steps, model.ReleaseProgressStep{
			Time:  now,
			Text:  strings.TrimSpace(text),
			State: state,
		})
	}
	localTestProgMu.Unlock()
}

func (m *Manager) appendLocalTestLogFor(key, line string) {
	trimmed := strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(trimmed) == "" {
		return
	}
	localTestProgMu.Lock()
	p := localTestProgState[key]
	if p != nil {
		p.LogLines = append(p.LogLines, trimmed)
		if len(p.LogLines) > 400 {
			p.LogLines = p.LogLines[len(p.LogLines)-400:]
		}
	}
	localTestProgMu.Unlock()

	clean := strings.TrimSpace(trimmed)
	if strings.HasPrefix(clean, "::step::") {
		if s := strings.TrimSpace(strings.TrimPrefix(clean, "::step::")); s != "" {
			m.addLocalTestStepFor(key, s, "running")
		}
		return
	}
	if strings.HasPrefix(clean, "✓ ") || strings.HasPrefix(clean, "✔ ") {
		m.addLocalTestStepFor(key, clean, "ok")
	}
}

func (m *Manager) finishLocalTestFor(key string, exitCode int, err error) {
	localTestProgMu.Lock()
	delete(localTestCancels, key)
	stopped := localTestStoppedBy[key]
	delete(localTestStoppedBy, key)
	p := localTestProgState[key]
	if p != nil {
		p.Running = false
		p.Done = true
		p.Stopped = stopped
		p.ExitCode = exitCode
		if stopped {
			for i := range p.Steps {
				if p.Steps[i].State == "running" {
					p.Steps[i].State = "ok"
				}
			}
		} else if err != nil {
			p.Error = err.Error()
			for i := range p.Steps {
				if p.Steps[i].State == "running" {
					p.Steps[i].State = "error"
				}
			}
		} else {
			for i := range p.Steps {
				if p.Steps[i].State == "running" {
					p.Steps[i].State = "ok"
				}
			}
		}
	}
	localTestProgMu.Unlock()
}

// StartLocalTest validates the plan fingerprint and starts the configured local test script asynchronously.
func (m *Manager) StartLocalTest(preset, branch, confirm string, paramValues map[string]string) (model.LocalTestProgress, error) {
	if m.NoProject() {
		return model.LocalTestProgress{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if m.IsTeamMode() {
		return model.LocalTestProgress{}, fmt.Errorf("Team Server modunda yerel test betiği çalıştırılamaz")
	}
	key := m.releaseProgressKey()
	live, isLive := m.activeLiveRepo()
	if !isLive {
		plan, err := m.localTestPlanSim("", preset, branch)
		if err != nil {
			return model.LocalTestProgress{}, err
		}
		if strings.TrimSpace(confirm) == "" || strings.TrimSpace(confirm) != plan.Fingerprint {
			return model.LocalTestProgress{}, fmt.Errorf("yerel test planı değişti veya onaylanmadı; yeniden önizleyin")
		}
		now := time.Now().Format("15:04:05")
		p := &model.LocalTestProgress{
			Running:  false,
			Preset:   plan.SelectedPreset,
			Branch:   plan.SelectedBranch,
			Script:   plan.Config.Script,
			Done:     true,
			ExitCode: 0,
			Steps: []model.ReleaseProgressStep{
				{Time: now, Text: fmt.Sprintf("[Demo] %s çalıştırıldı", plan.CommandPreview), State: "ok"},
				{Time: now, Text: "Tüm kontroller geçti", State: "ok"},
			},
			LogLines: []string{
				"$ " + plan.CommandPreview,
				"::step::[Demo] testler simüle ediliyor",
				"ok  demo/package (0.12s)",
			},
		}
		localTestProgMu.Lock()
		localTestProgState[key] = p
		localTestProgMu.Unlock()
		return m.LocalTestProgress(), nil
	}

	plan, err := m.localTestPlanLive(live, "", preset, branch)
	if err != nil {
		return model.LocalTestProgress{}, err
	}
	if !plan.CanRun {
		return model.LocalTestProgress{}, fmt.Errorf("yerel test başlatılamaz: %s", strings.Join(plan.Blockers, "; "))
	}
	if strings.TrimSpace(confirm) == "" || strings.TrimSpace(confirm) != plan.Fingerprint {
		return model.LocalTestProgress{}, fmt.Errorf("yerel test planı değişti veya onaylanmadı; yeniden önizleyin")
	}
	selPreset, _ := findLocalTestPreset(plan.Config, plan.SelectedPreset)

	localTestProgMu.Lock()
	if cur := localTestProgState[key]; cur != nil && cur.Running {
		localTestProgMu.Unlock()
		return model.LocalTestProgress{}, fmt.Errorf("bu projede bir yerel test zaten çalışıyor (%s); önce durdurun veya bitmesini bekleyin", cur.Preset)
	}
	timeout := 10 * time.Minute
	if selPreset.LongRunning {
		timeout = 30 * time.Minute
	}
	runCtx, cancel := context.WithTimeout(context.Background(), timeout)
	localTestCancels[key] = cancel
	delete(localTestStoppedBy, key)
	localTestProgState[key] = &model.LocalTestProgress{
		Running:     true,
		Preset:      selPreset.ID,
		Branch:      plan.SelectedBranch,
		Script:      plan.Config.Script,
		LongRunning: selPreset.LongRunning,
		StartedAt:   time.Now().Format("15:04:05"),
	}
	localTestProgMu.Unlock()

	repoPath := live.path
	scriptRel := plan.Config.Script
	args := localTestPresetArgs(selPreset)
	targetBranch := plan.SelectedBranch
	cfgParams := append([]model.ReleaseParam(nil), plan.Config.Params...)
	headSHA := plan.HeadSHA
	userParams := map[string]string{}
	for k, v := range paramValues {
		userParams[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}

	go func() {
		defer cancel()
		runDir := repoPath
		useWorktree := targetBranch != ""
		if useWorktree {
			m.addLocalTestStepFor(key, fmt.Sprintf("'%s' dalı için izole worktree açılıyor", targetBranch), "running")
			wtDir, cleanup, werr := openTempWorktree(runCtx, repoPath, "gitarc-localtest-*", targetBranch, "")
			if werr != nil {
				m.finishLocalTestFor(key, 1, werr)
				m.recordLogFor(key, "error", "Local Test", targetBranch, "İzole worktree açılamadı", werr.Error())
				return
			}
			defer cleanup()
			runDir = wtDir
			if out, _, err := runCmd(runCtx, runDir, "git", "rev-parse", "--short=7", "HEAD"); err == nil {
				headSHA = strings.TrimSpace(out)
			}
		}

		scriptAbs, err := resolveRepoScript(runDir, scriptRel)
		if err != nil {
			m.finishLocalTestFor(key, 1, err)
			m.recordLogFor(key, "error", "Local Test", selPreset.ID, "Test betiği bulunamadı", err.Error())
			return
		}

		cmd := exec.CommandContext(runCtx, scriptAbs, args...)
		cmd.Dir = runDir
		cmd.WaitDelay = 2 * time.Second
		env := append(os.Environ(),
			"GITARC_TEST_PRESET="+selPreset.ID,
			"GITARC_TEST_BRANCH="+targetBranch,
			"GITARC_TEST_SHA="+headSHA,
			"GITARC_TEST_WORKTREE="+strconv.FormatBool(useWorktree),
		)
		for _, p := range cfgParams {
			if isForbiddenReleaseEnvKey(p.Key) {
				continue
			}
			val := p.Default
			if v, ok := userParams[p.Key]; ok {
				val = v
			}
			env = append(env, p.Key+"="+val)
		}
		cmd.Env = env

		m.addLocalTestStepFor(key, fmt.Sprintf("%s %s çalıştırılıyor", scriptRel, strings.Join(args, " ")), "running")
		_, runErr := runCmdStreaming(runCtx, cmd, func(line string) {
			m.appendLocalTestLogFor(key, line)
		})
		exitCode := 0
		if runErr != nil {
			var ee *exec.ExitError
			if errors.As(runErr, &ee) {
				exitCode = ee.ExitCode()
			} else {
				exitCode = 1
			}
		}
		m.finishLocalTestFor(key, exitCode, runErr)
		if runErr != nil {
			localTestProgMu.RLock()
			wasStopped := localTestProgState[key] != nil && localTestProgState[key].Stopped
			localTestProgMu.RUnlock()
			if wasStopped {
				m.recordLogFor(key, "info", "Local Test", selPreset.ID, "Yerel test kullanıcı tarafından durduruldu", "")
			} else {
				m.recordLogFor(key, "error", "Local Test", selPreset.ID, fmt.Sprintf("Yerel test başarısız (exit %d)", exitCode), runErr.Error())
			}
		} else {
			m.recordLogFor(key, "ok", "Local Test", selPreset.ID, "Yerel test başarıyla tamamlandı", "")
		}
	}()

	return m.LocalTestProgress(), nil
}

// StopLocalTest cancels the running local test script for the active project.
func (m *Manager) StopLocalTest() (model.LocalTestProgress, error) {
	key := m.releaseProgressKey()
	localTestProgMu.Lock()
	p := localTestProgState[key]
	cancel := localTestCancels[key]
	if p == nil || !p.Running {
		localTestProgMu.Unlock()
		return m.LocalTestProgress(), fmt.Errorf("bu projede çalışan bir yerel test yok")
	}
	localTestStoppedBy[key] = true
	localTestProgMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return m.LocalTestProgress(), nil
}
