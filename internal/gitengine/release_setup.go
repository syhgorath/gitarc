package gitengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gitarc/internal/model"
)

var reSetupSlug = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func sanitizeReleaseArtifactName(repoName string) string {
	s := strings.TrimSpace(repoName)
	s = strings.ToLower(reSetupSlug.ReplaceAllString(s, "-"))
	s = strings.Trim(s, "-._")
	if s == "" {
		return "app"
	}
	return s
}

func detectProjectStack(repoPath string) string {
	exists := func(name string) bool {
		info, err := os.Stat(filepath.Join(repoPath, name))
		return err == nil && !info.IsDir()
	}
	switch {
	case exists("go.mod"):
		return "go"
	case exists("Cargo.toml"):
		return "rust"
	case exists("package.json"):
		return "node"
	case exists("pyproject.toml"), exists("setup.py"), exists("requirements.txt"):
		return "python"
	case len(findGoModDirs(repoPath)) > 0:
		return "go"
	default:
		return "generic"
	}
}

func normalizeSetupStack(stack, detected string) string {
	switch strings.ToLower(strings.TrimSpace(stack)) {
	case "go", "node", "python", "rust", "generic":
		return strings.ToLower(strings.TrimSpace(stack))
	}
	if detected != "" {
		return detected
	}
	return "generic"
}

func normalizeSetupStyle(style string) string {
	if strings.EqualFold(strings.TrimSpace(style), "custom_script") {
		return "custom_script"
	}
	return "tag_workflow"
}

func stackPreCheck(stack string) string {
	switch stack {
	case "go":
		return "go vet ./... && go test -race ./..."
	case "node":
		return "npm test"
	case "python":
		return "pytest"
	case "rust":
		return "cargo test"
	default:
		return ""
	}
}

func listRepoWorkflows(repoPath string) (paths []string, hasReleaseWF bool) {
	dir := filepath.Join(repoPath, ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		low := strings.ToLower(name)
		if !strings.HasSuffix(low, ".yml") && !strings.HasSuffix(low, ".yaml") {
			continue
		}
		paths = append(paths, filepath.ToSlash(filepath.Join(".github", "workflows", name)))
		if strings.Contains(low, "release") {
			hasReleaseWF = true
		}
	}
	sort.Strings(paths)
	return paths, hasReleaseWF
}

func defaultSetupReleaseConfig(stack, style string) model.ReleaseConfig {
	pre := stackPreCheck(stack)
	if style == "custom_script" {
		return model.ReleaseConfig{
			Mode:      "run_script",
			Script:    "./scripts/create-release.sh",
			Changelog: "CHANGELOG.md",
			PreCheck:  pre,
			Params: []model.ReleaseParam{
				{
					Key:     "DRY_RUN",
					Label:   "Dry-Run (push/yayın yapmadan test et)",
					Type:    "boolean",
					Default: "true",
				},
			},
		}
	}
	return model.ReleaseConfig{
		Mode:      "tag_release",
		Changelog: "CHANGELOG.md",
		PreCheck:  pre,
	}
}

func buildReleaseChangelogTemplate() string {
	return "# Changelog\n\nAll notable changes to this project will be documented in this file.\n\nThe format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project adheres to [Semantic Versioning](https://semver.org/).\n\n## [Yayımlanmamış]\n\n- İlk sürüm hazırlığı.\n"
}

func buildReleaseWorkflowTemplate(repoName, stack string) string {
	app := sanitizeReleaseArtifactName(repoName)
	var buildSteps string
	switch stack {
	case "go":
		buildSteps = fmt.Sprintf(`      - name: Set up Go
        uses: actions/setup-go@v5
        with:
          go-version-file: go.mod

      - name: Build multi-platform binaries
        run: |
          TAG="${GITHUB_REF_NAME}"
          VER="${TAG#v}"
          mkdir -p dist
          for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
            GOOS="${target%%/*}"
            GOARCH="${target#*/}"
            EXT=""
            if [ "$GOOS" = "windows" ]; then EXT=".exe"; fi
            CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags "-s -w" -o "dist/%s-${VER}-${GOOS}-${GOARCH}${EXT}" .
          done
          (cd dist && sha256sum * > SHA256SUMS.txt)`, app)
	case "node":
		buildSteps = fmt.Sprintf(`      - name: Set up Node.js
        uses: actions/setup-node@v4
        with:
          node-version: '22'

      - name: Install, test and package
        run: |
          if [ -f package-lock.json ]; then npm ci; else npm install; fi
          npm test --if-present
          npm run build --if-present
          mkdir -p dist
          npm pack --pack-destination dist
          (cd dist && sha256sum * > SHA256SUMS.txt)`)
	case "python":
		buildSteps = `      - name: Set up Python
        uses: actions/setup-python@v5
        with:
          python-version: '3.12'

      - name: Build distribution packages
        run: |
          python -m pip install --upgrade pip build
          python -m build --outdir dist
          (cd dist && sha256sum * > SHA256SUMS.txt)`
	case "rust":
		buildSteps = fmt.Sprintf(`      - name: Set up Rust
        uses: dtolnay/rust-toolchain@stable

      - name: Test and build release binary
        run: |
          TAG="${GITHUB_REF_NAME}"
          VER="${TAG#v}"
          cargo test --release
          cargo build --release
          mkdir -p dist
          BIN=$(find target/release -maxdepth 1 -type f -executable | head -n 1)
          if [ -n "$BIN" ]; then
            cp "$BIN" "dist/%s-${VER}-linux-amd64"
          fi
          (cd dist && sha256sum * > SHA256SUMS.txt)`, app)
	default:
		buildSteps = fmt.Sprintf(`      - name: Prepare release archive
        run: |
          TAG="${GITHUB_REF_NAME}"
          VER="${TAG#v}"
          mkdir -p dist
          git archive --format=tar.gz --prefix="%s-${VER}/" -o "dist/%s-${VER}.tar.gz" HEAD
          (cd dist && sha256sum * > SHA256SUMS.txt)`, app, app)
	}

	return fmt.Sprintf(`name: Release

on:
  push:
    tags:
      - 'v*.*.*'

permissions:
  contents: write

jobs:
  release:
    name: Build & Draft Release
    runs-on: ubuntu-latest
    steps:
      - name: Checkout
        uses: actions/checkout@v4

%s

      - name: Create Draft GitHub Release
        env:
          GH_TOKEN: ${{ secrets.GITHUB_TOKEN }}
        run: |
          TAG="${GITHUB_REF_NAME}"
          if gh release view "$TAG" >/dev/null 2>&1; then
            gh release upload "$TAG" dist/* --clobber
          elif [[ "$TAG" == *-* ]]; then
            gh release create "$TAG" dist/* --draft --prerelease --latest=false --title "$TAG" --generate-notes
          else
            gh release create "$TAG" dist/* --draft --title "$TAG" --generate-notes
          fi
`, buildSteps)
}

func buildReleaseScriptTemplate(repoName, stack string) string {
	app := sanitizeReleaseArtifactName(repoName)
	var verifyBuild string
	switch stack {
	case "go":
		verifyBuild = fmt.Sprintf(`echo "::step::go vet & build"
go vet ./...
mkdir -p dist
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "dist/%s-${BARE_VER}" .`, app)
	case "node":
		verifyBuild = `echo "::step::test & package"
npm test --if-present
npm run build --if-present
mkdir -p dist
npm pack --pack-destination dist`
	case "python":
		verifyBuild = `echo "::step::build python packages"
mkdir -p dist
python3 -m build --outdir dist`
	case "rust":
		verifyBuild = `echo "::step::cargo test & build"
cargo test --release
cargo build --release
mkdir -p dist`
	default:
		verifyBuild = fmt.Sprintf(`echo "::step::prepare archive"
mkdir -p dist
git archive --format=tar.gz --prefix="%s-${BARE_VER}/" -o "dist/%s-${BARE_VER}.tar.gz" HEAD`, app, app)
	}

	return fmt.Sprintf(`#!/bin/sh
# GitArc Release Studio uyumlu yayın betiği (.gitarc.json).
# Ortam değişkenleri:
#   GITARC_RELEASE_VERSION     Örn: v1.0.0 veya v1.0.0-beta.1
#   GITARC_RELEASE_NOTES       CHANGELOG'dan çıkarılan sürüm notları
#   GITARC_DEFAULT_BRANCH      Ana dal (örn. main)
#   GITARC_RELEASE_CHANNEL     (Kanal modu) örn. beta
#   GITARC_RELEASE_PRERELEASE  (Kanal modu) true | false
#   DRY_RUN                    true ise yalnızca doğrula/derle; tag/push/yayın yapma
set -eu

VERSION="${GITARC_RELEASE_VERSION:-${1:-}}"
if [ -z "$VERSION" ]; then
  echo "error: release version required (e.g. v1.0.0)" >&2
  exit 1
fi
BARE_VER="${VERSION#v}"
IS_DRY="${DRY_RUN:-true}"
NOTES="${GITARC_RELEASE_NOTES:-Release ${VERSION}}"

echo "::step::Version ${VERSION} verified"

%s

if [ -d dist ]; then
  if command -v sha256sum >/dev/null 2>&1; then
    (cd dist && sha256sum * > SHA256SUMS.txt)
  elif command -v shasum >/dev/null 2>&1; then
    (cd dist && shasum -a 256 * > SHA256SUMS.txt)
  fi
fi

if [ "$IS_DRY" = "true" ]; then
  echo "::step::Dry-run complete (no tag pushed, no release created)"
  exit 0
fi

echo "::step::Tagging ${VERSION}"
git tag -a "$VERSION" -m "Release ${VERSION}"
git push origin "$VERSION"

if command -v gh >/dev/null 2>&1; then
  echo "::step::Creating draft GitHub Release"
  case "$VERSION" in
    *-*)
      gh release create "$VERSION" dist/* --draft --prerelease --latest=false --title "$VERSION" --notes "$NOTES"
      ;;
    *)
      gh release create "$VERSION" dist/* --draft --title "$VERSION" --notes "$NOTES"
      ;;
  esac
fi

echo "::step::Release ${VERSION} finished"
`, verifyBuild)
}

func buildReleaseSetupConfigFile(repoPath, stack, style string, hasExistingFile bool, existingCfg model.ReleaseConfig) model.ReleaseSetupFile {
	if existingCfg.Mode != "" || existingCfg.Script != "" {
		return model.ReleaseSetupFile{
			Path:    ".gitarc.json",
			Action:  "keep",
			Summary: fmt.Sprintf("Mevcut release ayarı korunuyor (mode=%s).", existingCfg.Mode),
		}
	}
	doc := map[string]any{}
	if hasExistingFile {
		if raw, err := os.ReadFile(filepath.Join(repoPath, ".gitarc.json")); err == nil {
			_ = json.Unmarshal(raw, &doc)
		}
	}
	doc["release"] = defaultSetupReleaseConfig(stack, style)
	encoded, _ := json.MarshalIndent(doc, "", "  ")
	content := string(encoded) + "\n"
	action := "create"
	summary := "GitArc Release Stüdyosu yapılandırması oluşturulur."
	if hasExistingFile {
		action = "update"
		summary = "Mevcut .gitarc.json korunur; yalnızca release bölümü eklenir."
	}
	return model.ReleaseSetupFile{
		Path:    ".gitarc.json",
		Action:  action,
		Summary: summary,
		Content: content,
	}
}

func buildReleaseSetupFiles(repoPath, repoName, stack, style string, hasConfigFile, hasChangelog, hasReleaseWF, hasReleaseScript bool, existingCfg model.ReleaseConfig) []model.ReleaseSetupFile {
	var files []model.ReleaseSetupFile
	files = append(files, buildReleaseSetupConfigFile(repoPath, stack, style, hasConfigFile, existingCfg))

	if hasChangelog {
		files = append(files, model.ReleaseSetupFile{
			Path:    "CHANGELOG.md",
			Action:  "keep",
			Summary: "Mevcut CHANGELOG.md korunuyor.",
		})
	} else {
		files = append(files, model.ReleaseSetupFile{
			Path:    "CHANGELOG.md",
			Action:  "create",
			Summary: "Keep a Changelog biçiminde ## [Yayımlanmamış] başlığı oluşturulur.",
			Content: buildReleaseChangelogTemplate(),
		})
	}

	if style == "custom_script" {
		const scriptRel = "scripts/create-release.sh"
		if hasReleaseScript {
			files = append(files, model.ReleaseSetupFile{
				Path:    scriptRel,
				Action:  "keep",
				Summary: "Mevcut scripts/create-release.sh korunuyor.",
			})
		} else {
			files = append(files, model.ReleaseSetupFile{
				Path:       scriptRel,
				Action:     "create",
				Summary:    fmt.Sprintf("%s için ::step:: ve DRY_RUN destekli yayın betiği oluşturulur (chmod +x).", stack),
				Content:    buildReleaseScriptTemplate(repoName, stack),
				Executable: true,
			})
		}
	} else {
		const wfRel = ".github/workflows/release.yml"
		if hasReleaseWF {
			files = append(files, model.ReleaseSetupFile{
				Path:    wfRel,
				Action:  "keep",
				Summary: "Depoda zaten bir release workflow dosyası var; üzerine yazılmaz.",
			})
		} else {
			files = append(files, model.ReleaseSetupFile{
				Path:    wfRel,
				Action:  "create",
				Summary: fmt.Sprintf("%s için v*.*.* etiketinde taslak GitHub Release oluşturan workflow.", stack),
				Content: buildReleaseWorkflowTemplate(repoName, stack),
			})
		}
	}
	return files
}

func buildReleaseSetupAIPrompt(p model.ReleaseSetupPlan) string {
	var b strings.Builder
	b.WriteString("Bu depoyu GitArc Release Stüdyosu ile uyumlu hale getir.\n\n")
	b.WriteString("## Depo Özeti\n")
	fmt.Fprintf(&b, "- Depo: %s\n", p.RepoName)
	fmt.Fprintf(&b, "- Varsayılan dal: %s\n", p.DefaultBranch)
	fmt.Fprintf(&b, "- Algılanan / seçilen teknoloji: %s / %s\n", p.DetectedStack, p.Stack)
	fmt.Fprintf(&b, "- Hedef kurulum tipi: %s\n", p.Style)
	if p.LatestTag != "" {
		fmt.Fprintf(&b, "- Son sürüm etiketi: %s\n", p.LatestTag)
	} else {
		b.WriteString("- Son sürüm etiketi: henüz yok\n")
	}
	fmt.Fprintf(&b, "- `.gitarc.json` release ayarı: %s\n", boolYesNo(p.HasConfig))
	fmt.Fprintf(&b, "- `CHANGELOG.md`: %s\n", boolYesNo(p.HasChangelog))
	fmt.Fprintf(&b, "- Release workflow (`.github/workflows/*release*.yml`): %s\n", boolYesNo(p.HasReleaseWorkflow))
	fmt.Fprintf(&b, "- `scripts/create-release.sh`: %s\n", boolYesNo(p.HasReleaseScript))
	if len(p.ExistingWorkflows) > 0 {
		fmt.Fprintf(&b, "- Mevcut workflow'lar: %s\n", strings.Join(p.ExistingWorkflows, ", "))
	}
	if len(p.DiscoveredScripts) > 0 {
		fmt.Fprintf(&b, "- Bulunan betikler: %s\n", strings.Join(p.DiscoveredScripts, ", "))
	}

	b.WriteString("\n## GitArc Release Sözleşmesi\n")
	b.WriteString("1. `tag_release` (önerilen): `.github/workflows/release.yml` dosyası `on.push.tags: ['v*.*.*']` ile tetiklensin, `permissions: { contents: write }` kullansın, paketleri derleyip `SHA256SUMS.txt` üretsin ve `gh release create --draft` açsın. Etiket `-` içeriyorsa (`v1.2.3-beta.1` gibi) `--prerelease --latest=false` ver.\n")
	b.WriteString("2. `run_script` (özel yerel derleme/imzalama gerekiyorsa): `.gitarc.json` içinde `release.mode: \"run_script\"`, `release.script`, `release.changelog`, `release.preCheck` ve isteğe bağlı `release.params` tanımla. Yeni betik oluşturacaksan mutlaka `scripts/create-release.sh` altına koy; depoda zaten bir release betiği varsa yerini değiştirmeden `.gitarc.json` içindeki `release.script` ile bağla. Mevcut `.gitarc.json` içindeki diğer anahtarları (`secretPatterns`, `contentPatterns`, `noGitAddAll`) koru.\n")
	b.WriteString("3. GitArc özel betiğe şunları verir:\n")
	b.WriteString("   - `$1` ve `GITARC_RELEASE_VERSION`: sürüm etiketi (`vX.Y.Z` veya `vX.Y.Z-beta.1`)\n")
	b.WriteString("   - `GITARC_RELEASE_NOTES`: `CHANGELOG.md` içindeki `## [Yayımlanmamış]` / `## [Unreleased]` notları\n")
	b.WriteString("   - `GITARC_DEFAULT_BRANCH`: varsayılan dal\n")
	b.WriteString("   - Kanal modunda: `GITARC_RELEASE_CHANNEL`, `GITARC_RELEASE_PRERELEASE`\n")
	b.WriteString("   - Yalnızca `release.params` içinde beyan edilen güvenli anahtarlar (`^[A-Z][A-Z0-9_]{0,40}$`; `PATH`, `GH_TOKEN`, `GITHUB_TOKEN`, `AWS_*`, `GIT_*`, `SSH_*`, `LD_*`, `NODE_OPTIONS` yasak)\n")
	b.WriteString("4. Betik stdout'a `::step::Adım açıklaması` yazdıkça GitArc arayüzünde canlı ilerleme adımı olarak görünür.\n")
	b.WriteString("5. `DRY_RUN` boolean parametresi varsa `true` iken yalnızca doğrula/derle; tag atma, pushlama ve GitHub Release açma.\n\n")
	b.WriteString("## Güvenlik & Çalışma Kuralları\n")
	b.WriteString("- İmza anahtarlarını ve token'ları asla repoya yazma (`~/.config/<proje>/` altında `0600`).\n")
	b.WriteString("- Var olan workflow veya `CHANGELOG.md` dosyalarını körlemesine ezme.\n")
	b.WriteString("- İşi bitirince oluşturduğun/güncellediğin dosyaları ve nasıl test ettiğini özetle; kullanıcı istemeden commit/push yapma.\n")
	return b.String()
}

func boolYesNo(v bool) string {
	if v {
		return "var"
	}
	return "eksik"
}

func releaseSetupFingerprint(stack, style string, files []model.ReleaseSetupFile) string {
	h := sha256.New()
	h.Write([]byte(stack + "|" + style + "\n"))
	for _, f := range files {
		h.Write([]byte(f.Path + "|" + f.Action + "|" + f.Content + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

func releaseSetupWritableCount(files []model.ReleaseSetupFile) int {
	n := 0
	for _, f := range files {
		if f.Action == "create" || f.Action == "update" {
			n++
		}
	}
	return n
}

// ReleaseSetupPlan inspects the active repository and produces a read-only setup plan
// (stack-appropriate template files + repo-aware AI prompt) for GitArc Release Studio.
func (m *Manager) ReleaseSetupPlan(stack, style string) (model.ReleaseSetupPlan, error) {
	if m.NoProject() {
		return model.ReleaseSetupPlan{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if live, ok := m.activeLiveRepo(); ok {
		return m.releaseSetupPlanLive(live, stack, style)
	}
	return m.releaseSetupPlanSim(stack, style)
}

func (m *Manager) releaseSetupPlanLive(live *repoEntry, stack, style string) (model.ReleaseSetupPlan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	snap, err := m.Snapshot()
	if err != nil {
		return model.ReleaseSetupPlan{}, err
	}
	defBranch := snap.Repo.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}
	repoName := snap.Repo.Name
	if repoName == "" {
		repoName = filepath.Base(live.path)
	}
	detected := detectProjectStack(live.path)
	normStack := normalizeSetupStack(stack, detected)
	normStyle := normalizeSetupStyle(style)

	existingCfg := loadReleaseConfig(live.path)
	_, cfgStatErr := os.Stat(filepath.Join(live.path, ".gitarc.json"))
	hasConfigFile := cfgStatErr == nil
	hasConfig := existingCfg.Mode != "" || existingCfg.Script != ""
	changelogName := existingCfg.Changelog
	if changelogName == "" {
		changelogName = "CHANGELOG.md"
	}
	_, clErr := os.Stat(filepath.Join(live.path, filepath.FromSlash(changelogName)))
	hasChangelog := clErr == nil
	existingWFs, hasReleaseWF := listRepoWorkflows(live.path)
	_, scriptErr := os.Stat(filepath.Join(live.path, "scripts", "create-release.sh"))
	hasReleaseScript := scriptErr == nil
	discovered := discoverRepoScripts(live.path)

	latestTag := ""
	if out, _, err := runCmd(ctx, live.path, "git", "describe", "--tags", "--abbrev=0"); err == nil {
		latestTag = strings.TrimSpace(out)
	}

	files := buildReleaseSetupFiles(live.path, repoName, normStack, normStyle, hasConfigFile, hasChangelog, hasReleaseWF, hasReleaseScript, existingCfg)
	plan := model.ReleaseSetupPlan{
		Mode:               "live",
		RepoName:           repoName,
		DefaultBranch:      defBranch,
		DetectedStack:      detected,
		Stack:              normStack,
		Style:              normStyle,
		HasConfig:          hasConfig,
		HasChangelog:       hasChangelog,
		HasReleaseWorkflow: hasReleaseWF,
		HasReleaseScript:   hasReleaseScript,
		ExistingWorkflows:  existingWFs,
		DiscoveredScripts:  discovered,
		LatestTag:          latestTag,
		Files:              files,
	}
	plan.AIPrompt = buildReleaseSetupAIPrompt(plan)

	if m.IsTeamMode() {
		plan.Blockers = append(plan.Blockers, "Team Server modunda depo dosyaları değiştirilemez")
	}
	plan.Ready = len(plan.Blockers) == 0 && releaseSetupWritableCount(files) > 0
	if plan.Ready {
		plan.Fingerprint = releaseSetupFingerprint(normStack, normStyle, files)
	}
	return plan, nil
}

func (m *Manager) releaseSetupPlanSim(stack, style string) (model.ReleaseSetupPlan, error) {
	snap, err := m.Snapshot()
	if err != nil {
		return model.ReleaseSetupPlan{}, err
	}
	detected := "go"
	normStack := normalizeSetupStack(stack, detected)
	normStyle := normalizeSetupStyle(style)
	repoName := snap.Repo.Name
	if repoName == "" {
		repoName = "demo-repo"
	}
	defBranch := snap.Repo.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}
	files := buildReleaseSetupFiles("", repoName, normStack, normStyle, false, false, false, false, model.ReleaseConfig{})
	plan := model.ReleaseSetupPlan{
		Mode:              "simulation",
		RepoName:          repoName,
		DefaultBranch:     defBranch,
		DetectedStack:     detected,
		Stack:             normStack,
		Style:             normStyle,
		DiscoveredScripts: []string{"./scripts/create-release.sh"},
		LatestTag:         "v" + AppVersion,
		Files:             files,
	}
	plan.AIPrompt = buildReleaseSetupAIPrompt(plan)
	plan.Ready = releaseSetupWritableCount(files) > 0
	if plan.Ready {
		plan.Fingerprint = releaseSetupFingerprint(normStack, normStyle, files)
	}
	return plan, nil
}

// ApplyReleaseSetup writes the previewed template files (never overwriting "keep" files)
// after verifying the read-only plan fingerprint.
func (m *Manager) ApplyReleaseSetup(stack, style, confirm string) (model.ReleaseSetupResult, error) {
	if m.NoProject() {
		return model.ReleaseSetupResult{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if m.IsTeamMode() {
		return model.ReleaseSetupResult{}, fmt.Errorf("Team Server modunda release kurulum dosyaları yazılamaz")
	}
	live, isLive := m.activeLiveRepo()
	if !isLive {
		plan, err := m.releaseSetupPlanSim(stack, style)
		if err != nil {
			return model.ReleaseSetupResult{}, err
		}
		if !plan.Ready {
			return model.ReleaseSetupResult{}, fmt.Errorf("oluşturulacak yeni şablon dosyası yok")
		}
		if strings.TrimSpace(confirm) == "" || strings.TrimSpace(confirm) != plan.Fingerprint {
			return model.ReleaseSetupResult{}, fmt.Errorf("kurulum planı değişti veya onaylanmadı; yeniden önizleyin")
		}
		var written []string
		for _, f := range plan.Files {
			if f.Action == "create" || f.Action == "update" {
				written = append(written, f.Path)
			}
		}
		relPlan, _ := m.releasePlanSim("", "", "")
		snap, _ := m.Snapshot()
		return model.ReleaseSetupResult{
			OK:           true,
			WrittenFiles: written,
			Message:      fmt.Sprintf("✓ Demo: %d şablon dosyası simüle edildi (%s)", len(written), strings.Join(written, ", ")),
			Plan:         relPlan,
			Snapshot:     snap,
		}, nil
	}

	plan, err := m.releaseSetupPlanLive(live, stack, style)
	if err != nil {
		return model.ReleaseSetupResult{}, err
	}
	if len(plan.Blockers) > 0 {
		return model.ReleaseSetupResult{}, fmt.Errorf("release kurulumu uygulanamaz: %s", strings.Join(plan.Blockers, "; "))
	}
	if !plan.Ready {
		return model.ReleaseSetupResult{}, fmt.Errorf("tüm şablon dosyaları zaten mevcut; üzerine yazılmadı")
	}
	if strings.TrimSpace(confirm) == "" || strings.TrimSpace(confirm) != plan.Fingerprint {
		return model.ReleaseSetupResult{}, fmt.Errorf("kurulum planı değişti veya onaylanmadı; yeniden önizleyin")
	}

	var written, skipped []string
	for _, f := range plan.Files {
		if f.Action != "create" && f.Action != "update" {
			skipped = append(skipped, f.Path)
			continue
		}
		dest, err := SafeRepoPath(live.path, f.Path)
		if err != nil {
			return model.ReleaseSetupResult{}, err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return model.ReleaseSetupResult{}, fmt.Errorf("%s klasörü oluşturulamadı: %w", f.Path, err)
		}
		perm := os.FileMode(0o644)
		if f.Executable {
			perm = 0o755
		}
		if err := os.WriteFile(dest, []byte(f.Content), perm); err != nil {
			return model.ReleaseSetupResult{}, fmt.Errorf("%s yazılamadı: %w", f.Path, err)
		}
		written = append(written, f.Path)
	}

	m.recordLog("ok", "Release Kurulumu", plan.Stack+"/"+plan.Style, fmt.Sprintf("%d şablon dosyası hazırlandı", len(written)), strings.Join(written, ", "))
	relPlan, _ := m.releasePlanLive(live, "", "", "")
	snap, _ := m.Snapshot()
	return model.ReleaseSetupResult{
		OK:           true,
		WrittenFiles: written,
		SkippedFiles: skipped,
		Message:      fmt.Sprintf("✓ %d dosya oluşturuldu/güncellendi (%s). İnceleyip GitArc üzerinden commit atabilirsiniz.", len(written), strings.Join(written, ", ")),
		Plan:         relPlan,
		Snapshot:     snap,
	}, nil
}
