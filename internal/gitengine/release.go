package gitengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gitarc/internal/model"
)

var (
	reReleaseSemVer = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)(?:-[0-9A-Za-z.-]+)?$`)
	reParamKey      = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,40}$`)
	// reReleaseSemVerCapture: çekirdek sürüm + isteğe bağlı ön-sürüm (4. grup).
	reReleaseSemVerCapture = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)(?:-([0-9A-Za-z.-]+))?$`)
)

// validateReleaseVersion strictly accepts SemVer tags like `v0.10.1` or `v1.2.0-rc.1`.
// preReleaseTagForBranch returns a pre-release suffix (e.g. "beta", "alpha", "rc") when HEAD is
// on a pre-release environment rail other than the default branch, preventing accidental stable tags.
func preReleaseTagForBranch(curBranch, defBranch string) string {
	if curBranch == "" || curBranch == defBranch {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(curBranch)) {
	case "beta", "staging", "stage", "next":
		return "beta"
	case "alpha", "canary", "develop", "development", "dev":
		return "alpha"
	case "rc":
		return "rc"
	default:
		return ""
	}
}

func validateReleaseVersion(v string) error {
	v = strings.TrimSpace(v)
	if !reReleaseSemVer.MatchString(v) {
		return fmt.Errorf("geçersiz sürüm biçimi (%q); örn: v0.10.1 veya v1.0.0-rc.1", v)
	}
	return nil
}

// bumpSemVer computes patch, minor, and major candidates from the latest tag.
func bumpSemVer(latestTag string) (patch, minor, major string) {
	m := reReleaseSemVer.FindStringSubmatch(strings.TrimSpace(latestTag))
	if len(m) < 4 {
		return "v0.1.0", "v0.1.0", "v1.0.0"
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	pat, _ := strconv.Atoi(m[3])
	return fmt.Sprintf("v%d.%d.%d", maj, min, pat+1),
		fmt.Sprintf("v%d.%d.0", maj, min+1),
		fmt.Sprintf("v%d.0.0", maj+1)
}

type gitarcProjectFile struct {
	Release model.ReleaseConfig `json:"release"`
}

// loadReleaseConfig reads optional `.gitarc.json` from the repository root.
func loadReleaseConfig(repoPath string) model.ReleaseConfig {
	data, err := os.ReadFile(filepath.Join(repoPath, ".gitarc.json"))
	if err != nil {
		return model.ReleaseConfig{}
	}
	var cfg gitarcProjectFile
	if err := json.Unmarshal(data, &cfg); err != nil {
		return model.ReleaseConfig{}
	}
	cfg.Release.Mode = strings.TrimSpace(cfg.Release.Mode)
	cfg.Release.Script = strings.TrimSpace(cfg.Release.Script)
	cfg.Release.Changelog = strings.TrimSpace(cfg.Release.Changelog)
	cfg.Release.PreCheck = strings.TrimSpace(cfg.Release.PreCheck)
	var cleanParams []model.ReleaseParam
	for _, p := range cfg.Release.Params {
		k := strings.TrimSpace(p.Key)
		if !reParamKey.MatchString(k) {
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
		cleanParams = append(cleanParams, model.ReleaseParam{
			Key:     k,
			Label:   lbl,
			Type:    typ,
			Default: strings.TrimSpace(p.Default),
		})
	}
	cfg.Release.Params = cleanParams
	return cfg.Release
}

// discoverRepoScripts scans repo root (release-named scripts) and common script dirs (scripts/, tools/, bin/, hack/, build/, .github/scripts/)
// up to 2 levels deep, sorting scripts with "release" in their name first.
func discoverRepoScripts(repoPath string) []string {
	isScriptExt := func(name string) bool {
		low := strings.ToLower(name)
		for _, ext := range []string{".sh", ".py", ".mjs", ".ps1", ".cmd", ".bat"} {
			if strings.HasSuffix(low, ext) {
				return true
			}
		}
		return false
	}
	seen := map[string]bool{}
	var releaseFirst, others []string
	add := func(rel string) {
		rel = "./" + filepath.ToSlash(strings.TrimPrefix(rel, "./"))
		if seen[rel] {
			return
		}
		seen[rel] = true
		if strings.Contains(strings.ToLower(filepath.Base(rel)), "release") {
			releaseFirst = append(releaseFirst, rel)
		} else {
			others = append(others, rel)
		}
	}
	// 1. Walk repo up to 3 levels deep for any script whose name contains "release"
	//    (handles monorepo layouts like ./create-release.sh, ./go/scripts/create-release.sh, etc.)
	skipDirs := map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "docs": true, "tests": true, "web": true}
	var walkRelease func(relDir string, lvl int)
	walkRelease = func(relDir string, lvl int) {
		if lvl > 3 {
			return
		}
		fullDir := repoPath
		if relDir != "" {
			fullDir = filepath.Join(repoPath, relDir)
		}
		entries, err := os.ReadDir(fullDir)
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			sub := name
			if relDir != "" {
				sub = filepath.Join(relDir, name)
			}
			if e.IsDir() {
				if skipDirs[name] || (strings.HasPrefix(name, ".") && name != ".github") {
					continue
				}
				walkRelease(sub, lvl+1)
				continue
			}
			if isScriptExt(name) && strings.Contains(strings.ToLower(name), "release") {
				add(sub)
			}
		}
	}
	walkRelease("", 0)
	// 2. Common script directories (up to 2 levels deep)
	scanDir := func(relDir string, depth int) {
		var walk func(d string, lvl int)
		walk = func(d string, lvl int) {
			if lvl > depth {
				return
			}
			entries, err := os.ReadDir(filepath.Join(repoPath, d))
			if err != nil {
				return
			}
			for _, e := range entries {
				name := e.Name()
				sub := filepath.Join(d, name)
				if e.IsDir() {
					if name == ".git" || name == "node_modules" || name == "vendor" || name == "dist" {
						continue
					}
					walk(sub, lvl+1)
					continue
				}
				if isScriptExt(name) {
					add(sub)
				}
			}
		}
		walk(relDir, 0)
	}
	for _, dir := range []string{"scripts", "tools", "bin", "hack", "build", filepath.Join(".github", "scripts")} {
		scanDir(dir, 1)
	}
	return append(releaseFirst, others...)
}

// parseReleaseSteps extracts structured `::step::...` or `✓ ...` progress lines from script output.
func parseReleaseSteps(output string) []string {
	var steps []string
	for _, line := range strings.Split(output, "\n") {
		trim := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trim, "::step::"):
			if s := strings.TrimSpace(strings.TrimPrefix(trim, "::step::")); s != "" {
				steps = append(steps, s)
			}
		case strings.HasPrefix(trim, "✓ "):
			steps = append(steps, strings.TrimSpace(strings.TrimPrefix(trim, "✓ ")))
		}
	}
	return steps
}

func isForbiddenReleaseEnvKey(key string) bool {
	k := strings.ToUpper(strings.TrimSpace(key))
	switch k {
	case "PATH", "HOME", "USER", "SHELL", "IFS", "ENV", "BASH_ENV", "CDPATH", "TERM",
		"GOFLAGS", "GOTOOLCHAIN", "GOCACHE", "GOPATH", "GOROOT", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY",
		"PYTHONPATH", "PYTHONSTARTUP", "NODE_OPTIONS", "RUBYOPT", "PERL5OPT",
		"GH_TOKEN", "GITHUB_TOKEN", "GH_HOST", "NPM_TOKEN",
		"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN",
		"HOMEPATH", "USERPROFILE", "APPDATA":
		return true
	}
	return strings.HasPrefix(k, "LD_") || strings.HasPrefix(k, "DYLD_") || strings.HasPrefix(k, "GIT_") || strings.HasPrefix(k, "SSH_")
}
func (m *Manager) SaveReleaseConfig(cfg model.ReleaseConfig) (model.ReleasePlan, error) {
	if m.NoProject() {
		return model.ReleasePlan{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if m.IsTeamMode() {
		return model.ReleasePlan{}, fmt.Errorf("Team Server modunda .gitarc.json değiştirilemez")
	}
	cfg.Script = strings.TrimSpace(cfg.Script)
	cfg.Changelog = strings.TrimSpace(cfg.Changelog)
	cfg.Mode = strings.TrimSpace(cfg.Mode)
	for i := range cfg.Params {
		cfg.Params[i].Key = strings.TrimSpace(cfg.Params[i].Key)
		if !reParamKey.MatchString(cfg.Params[i].Key) {
			return model.ReleasePlan{}, fmt.Errorf("geçersiz parametre anahtarı: %q (yalnızca A-Z, 0-9, _)", cfg.Params[i].Key)
		}
		if isForbiddenReleaseEnvKey(cfg.Params[i].Key) {
			return model.ReleasePlan{}, fmt.Errorf("güvenlik nedeniyle bu ortam değişkeni anahtarına izin verilmez: %q", cfg.Params[i].Key)
		}
		if cfg.Params[i].Type != "boolean" {
			cfg.Params[i].Type = "text"
		}
		if strings.TrimSpace(cfg.Params[i].Label) == "" {
			cfg.Params[i].Label = cfg.Params[i].Key
		}
	}

	if cfg.Changelog != "" {
		if strings.HasPrefix(cfg.Changelog, "/") || strings.HasPrefix(cfg.Changelog, "\\") || filepath.IsAbs(cfg.Changelog) || strings.Contains(cfg.Changelog, "..") {
			return model.ReleasePlan{}, fmt.Errorf("geçersiz release.changelog yolu: depo dışına çıkamaz")
		}
	}
	live, ok := m.activeLiveRepo()
	if !ok {
		return m.releasePlanSim("", "run_script", "")
	}
	if cfg.Changelog != "" {
		if _, err := SafeRepoPath(live.path, cfg.Changelog); err != nil {
			return model.ReleasePlan{}, fmt.Errorf("geçersiz release.changelog yolu: %w", err)
		}
	}
	if cfg.Script != "" {
		if _, err := resolveRepoScript(live.path, cfg.Script); err != nil {
			return model.ReleasePlan{}, err
		}
	}
	cfgPath := filepath.Join(live.path, ".gitarc.json")
	doc := map[string]any{}
	if raw, err := os.ReadFile(cfgPath); err == nil {
		_ = json.Unmarshal(raw, &doc)
	}
	doc["release"] = cfg
	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return model.ReleasePlan{}, err
	}
	if err := os.WriteFile(cfgPath, append(encoded, '\n'), 0o644); err != nil {
		return model.ReleasePlan{}, fmt.Errorf(".gitarc.json yazılamadı: %w", err)
	}
	m.recordLog("ok", "Release Ayarı", cfg.Script, ".gitarc.json güncellendi", "")
	return m.releasePlanLive(live, "", "run_script", "")
}

// resolveRepoScript ensures a configured release script stays strictly inside repoPath (including symlinks).
func resolveRepoScript(repoPath, scriptRel string) (string, error) {
	scriptRel = strings.TrimSpace(scriptRel)
	if scriptRel == "" {
		return "", fmt.Errorf(".gitarc.json içinde release.script tanımlı değil")
	}
	absScript, err := SafeRepoPath(repoPath, scriptRel)
	if err != nil {
		return "", fmt.Errorf("release.script depo dışına çıkamaz: %w", err)
	}
	info, err := os.Stat(absScript)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("release.script bulunamadı veya klasör: %q", scriptRel)
	}
	return absScript, nil
}

// extractChangelogUnreleased returns the body under `## [Yayımlanmamış]` or `## [Unreleased]`.
func extractChangelogUnreleased(content string) string {
	lines := strings.Split(content, "\n")
	inSection := false
	var out []string
	for _, l := range lines {
		trim := strings.TrimSpace(l)
		if strings.HasPrefix(trim, "## ") {
			if inSection {
				break
			}
			low := strings.ToLower(trim)
			if strings.Contains(low, "[yayımlanmamış]") || strings.Contains(low, "[unreleased]") {
				inSection = true
				continue
			}
		}
		if inSection {
			out = append(out, l)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// promoteChangelogSection turns `## [Yayımlanmamış]` / `## [Unreleased]` into a dated release heading
// and inserts a fresh empty unreleased heading above it.
func promoteChangelogSection(content, version, dateStr string) (string, bool) {
	bare := strings.TrimPrefix(strings.TrimSpace(version), "v")
	lines := strings.Split(content, "\n")
	for i, l := range lines {
		trim := strings.TrimSpace(l)
		if !strings.HasPrefix(trim, "## ") {
			continue
		}
		low := strings.ToLower(trim)
		if strings.Contains(low, "[yayımlanmamış]") || strings.Contains(low, "[unreleased]") {
			heading := trim
			replacement := []string{
				heading,
				"",
				fmt.Sprintf("## [%s] - %s", bare, dateStr),
			}
			next := make([]string, 0, len(lines)+2)
			next = append(next, lines[:i]...)
			next = append(next, replacement...)
			next = append(next, lines[i+1:]...)
			return strings.Join(next, "\n"), true
		}
	}
	return content, false
}

func normalizeReleaseAction(action string, cfg model.ReleaseConfig) string {
	switch strings.TrimSpace(action) {
	case "tag_release", "release_pr", "run_script":
		return strings.TrimSpace(action)
	}
	if cfg.Mode == "tag_release" || cfg.Mode == "release_pr" || cfg.Mode == "run_script" {
		return cfg.Mode
	}
	if cfg.Script != "" {
		return "run_script"
	}
	return "tag_release"
}

func releaseFingerprint(headSHA, version, action, script string) string {
	sum := sha256.Sum256([]byte(headSHA + "|" + version + "|" + action + "|" + script))
	return hex.EncodeToString(sum[:8])
}

// ReleasePlan builds a read-only release preview with fingerprint confirmation.
func (m *Manager) ReleasePlan(version, action string) (model.ReleasePlan, error) {
	return m.ReleasePlanChannel(version, action, "")
}

// ReleasePlanChannel: channel == "" eski davranıştır (bulunulan HEAD'den kes). Dolu kanal adı, sürümü o kanalın
// uzaktaki ucuna keser; bulunulan dal, omurga ve kirli dosyalar bu karara karışmaz.
func (m *Manager) ReleasePlanChannel(version, action, channel string) (model.ReleasePlan, error) {
	if m.NoProject() {
		return model.ReleasePlan{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if live, ok := m.activeLiveRepo(); ok {
		return m.releasePlanLive(live, version, action, channel)
	}
	return m.releasePlanSim(version, action, channel)
}

func (m *Manager) releasePlanLive(live *repoEntry, version, action, channel string) (model.ReleasePlan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	snap, err := m.Snapshot()
	if err != nil {
		return model.ReleasePlan{}, err
	}
	cfg := loadReleaseConfig(live.path)
	act := normalizeReleaseAction(action, cfg)

	latestTag := ""
	if out, _, err := runCmd(ctx, live.path, "git", "describe", "--tags", "--abbrev=0"); err == nil {
		latestTag = strings.TrimSpace(out)
	}
	curBranch := snap.Repo.CurrentBranch
	headClean := snap.Repo.DirtyCount == 0
	defBranch := snap.Repo.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}

	remote := strings.TrimSpace(snap.Repo.RemoteName)
	if remote == "" {
		remote = "origin"
	}
	channels, stableCh := releaseChannels(ctx, live.path, remote, defBranch)
	var sel *model.ReleaseChannel
	if ch := strings.TrimSpace(channel); ch != "" {
		for i := range channels {
			if channels[i].Name == ch {
				sel = &channels[i]
			}
		}
		if sel == nil {
			return model.ReleasePlan{}, fmt.Errorf("bilinmeyen release kanalı: %q", ch)
		}
	}

	patch, minor, major := bumpSemVer(latestTag)
	tipFull := ""
	tipFromRemote := false
	if sel != nil {
		tags := listReleaseTags(ctx, live.path)
		latestTag = latestStableTag(tags)
		patch, minor, major = channelBumps(tags, sel.Suffix, sel.Stable)
		tipFull, tipFromRemote, _ = channelTip(ctx, live.path, remote, sel.Name)
	}
	ver := strings.TrimSpace(version)
	if ver == "" {
		if sel != nil {
			ver = patch
		} else if pre := preReleaseTagForBranch(curBranch, defBranch); pre != "" {
			ver = patch + "-" + pre + ".1"
		} else {
			ver = patch
		}
	}

	headSHA := ""
	if sel != nil {
		headSHA = shortSHA(tipFull)
	} else if out, _, err := runCmd(ctx, live.path, "git", "rev-parse", "--short=7", "HEAD"); err == nil {
		headSHA = strings.TrimSpace(out)
	}

	// Release notes from CHANGELOG.md unreleased section, falling back to recent commits.
	changelogName := cfg.Changelog
	if changelogName == "" {
		changelogName = "CHANGELOG.md"
	}
	notes := ""
	var changelogBlocker string
	if safeCL, pathErr := SafeRepoPath(live.path, changelogName); pathErr != nil {
		changelogBlocker = fmt.Sprintf("geçersiz changelog yolu: %v", pathErr)
	} else if raw, err := os.ReadFile(safeCL); err == nil {
		notes = extractChangelogUnreleased(string(raw))
	}
	if sel != nil && !sel.Stable {
		notes = "" // ön-sürüm notları kararlı sürümün CHANGELOG'undan değil, kanalın commit'lerinden gelir
	}
	if notes == "" {
		end := "HEAD"
		if sel != nil {
			end = tipFull
		}
		rng := end
		if latestTag != "" {
			rng = latestTag + ".." + end
		}
		if out, _, err := runCmd(ctx, live.path, "git", "log", rng, "--oneline", "-n", "25"); err == nil {
			notes = strings.TrimSpace(out)
		}
	}

	plan := model.ReleasePlan{
		Mode:              "live",
		DefaultBranch:     defBranch,
		CurrentBranch:     curBranch,
		HeadSHA:           headSHA,
		HeadClean:         headClean,
		MainCIState:       "",
		LatestTag:         latestTag,
		SuggestedPatch:    patch,
		SuggestedMinor:    minor,
		SuggestedMajor:    major,
		Version:           ver,
		Action:            act,
		Notes:             notes,
		Config:            cfg,
		DiscoveredScripts: discoverRepoScripts(live.path),
		Channels:          channels,
		StableChannel:     stableCh,
	}
	if sel != nil {
		plan.Channel = sel.Name
		plan.TipSHA = tipFull
		plan.Prerelease = !sel.Stable
		plan.HeadClean = true // kanal ucu çalışma klasöründen bağımsızdır
	}
	if snap.Repo.MainCI != nil {
		plan.MainCIState = snap.Repo.MainCI.State
	}

	tagExistsMsg := ""
	if err := validateReleaseVersion(ver); err != nil {
		plan.Blockers = append(plan.Blockers, err.Error())
	} else {
		if _, _, err := runCmd(ctx, live.path, "git", "rev-parse", "--verify", "--quiet", "refs/tags/"+ver); err == nil {
			tagExistsMsg = fmt.Sprintf("'%s' etiketi zaten mevcut", ver)
			plan.Blockers = append(plan.Blockers, tagExistsMsg)
		}
	}
	cutRef := "HEAD"
	if sel != nil {
		cutRef = tipFull
	}
	if cutRef != "" {
		plan.TipSubject, plan.TipTags = releaseCutCommitInfo(ctx, live.path, cutRef)
		if blocker := releaseAlreadyTaggedBlocker(headSHA, plan.TipTags, ver); blocker != "" {
			plan.Blockers = append(plan.Blockers, blocker)
			plan.TipAlreadyTagged = true
			plan.TipTaggedNote = blocker
		}
		// Etiket tam kesilecek commit'te duruyorsa bu bir hata değil, sürümün az önce kesilmiş olmasının sonucudur.
		plan.AlreadyCut, plan.CutNotes = releaseAlreadyCut(tagExistsMsg, plan.TipTags, ver)
	}
	if sel == nil {
		if _, _, err := runCmd(ctx, live.path, "git", "symbolic-ref", "-q", "HEAD"); err != nil {
			plan.Warnings = append(plan.Warnings, "Çalışma klasörü hiçbir dalda değil (detached HEAD); sürüm eski bir commit'ten kesilebilir. Bir kanal (main/beta) seçmeniz önerilir.")
		}
	}
	if m.IsTeamMode() {
		plan.Blockers = append(plan.Blockers, "Team Server modunda release oluşturma kapalıdır")
	}
	if changelogBlocker != "" {
		plan.Blockers = append(plan.Blockers, changelogBlocker)
	}
	if !headClean && sel == nil {
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("Çalışma alanında %d kaydedilmemiş dosya var; önce commit veya temizlik yapın", snap.Repo.DirtyCount))
	}
	if headSHA == "" {
		plan.Blockers = append(plan.Blockers, "Depoda henüz commit yok")
	}
	if sel != nil {
		if !sel.Stable && !strings.Contains(ver, "-") {
			plan.Blockers = append(plan.Blockers, fmt.Sprintf("'%s' ön-sürüm kanalıdır; kararlı sürüm (%s) kesilemez. Örn: %s", sel.Name, ver, patch))
		}
		if !sel.Stable && act == "release_pr" {
			plan.Blockers = append(plan.Blockers, "Release PR (CHANGELOG) yalnızca kararlı kanal içindir")
		}
		if tipFull == "" {
			plan.Blockers = append(plan.Blockers, fmt.Sprintf("'%s' kanalının ucu bulunamadı", sel.Name))
		}
		if !tipFromRemote {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("'%s' kanalı uzakta bulunamadı; yerel dalın ucu kullanılacak", sel.Name))
		} else if n := channelUnpushed(ctx, live.path, remote, sel.Name); n > 0 {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("Yerel '%s' dalında pushlanmamış %d commit var; etiket yalnızca uzaktaki uca (%s) konur.", sel.Name, n, shortSHA(tipFull)))
		}
		if !sel.Stable {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("Ön-sürüm (%s) '%s' kanalının ucundan oluşturulacak; kararlı kanalı etkilemez. Bu kanalın CI durumu denetlenmedi.", ver, sel.Name))
		}
	} else if curBranch != "" && curBranch != defBranch {
		if !strings.Contains(ver, "-") {
			pre := preReleaseTagForBranch(curBranch, defBranch)
			if pre == "" {
				pre = "beta"
			}
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("Şu an '%s' dalındasınız (varsayılan dal: '%s'). Kararlı sürüm için '%s' dalına geçin veya ön-sürüm etiketi (%s-%s.1) kullanın.", curBranch, defBranch, defBranch, patch, pre))
		} else {
			plan.Warnings = append(plan.Warnings, fmt.Sprintf("Ön-sürüm (%s) '%s' dalından oluşturulacak; Stable kanalını etkilemez.", ver, curBranch))
		}
	}
	// Ana dal CI kapısı yalnızca ana dalı (kararlı kanalı) yayınlarken anlamlıdır.
	if sel == nil || (sel.Stable && sel.Name == defBranch) {
		if blocker, warn := releaseMainCIGate(act, plan.MainCIState, defBranch); blocker != "" {
			plan.Blockers = append(plan.Blockers, blocker)
		} else if warn != "" {
			plan.Warnings = append(plan.Warnings, warn)
		}
	}

	tagTarget := ""
	if sel != nil {
		tagTarget = " " + shortSHA(tipFull)
	}
	switch act {
	case "tag_release":
		plan.Steps = []string{
			fmt.Sprintf("git tag -a %s -m \"Release %s\"%s", ver, ver, tagTarget),
			fmt.Sprintf("git push origin %s", ver),
			fmt.Sprintf("gh release create %s (GitHub uzak deposu ve gh varsa)", ver),
		}
	case "release_pr":
		plan.Steps = []string{
			fmt.Sprintf("İzole worktree içinde release/%s dalı açılır (aktif çalışma alanına dokunulmaz)", ver),
			fmt.Sprintf("%s içindeki [Yayımlanmamış]/[Unreleased] başlığı [%s] olarak tarihlenir", changelogName, strings.TrimPrefix(ver, "v")),
			fmt.Sprintf("git push -u origin release/%s + gh pr create", ver),
		}
	case "run_script":
		if sel != nil {
			if strings.TrimSpace(cfg.Script) == "" {
				plan.Blockers = append(plan.Blockers, ".gitarc.json içinde release.script tanımlı değil")
			} else if tipFull != "" && !scriptInCommit(ctx, live.path, tipFull, cfg.Script) {
				plan.Blockers = append(plan.Blockers, fmt.Sprintf("%q betiği '%s' kanalının ucunda yok; betik kanalın ucunda (izole klasörde) koşar. Önce betiği o kanala birleştirin", cfg.Script, sel.Name))
			} else {
				plan.Steps = []string{
					fmt.Sprintf("İzole klasörde (%s ucu %s) GITARC_RELEASE_VERSION=%s GITARC_RELEASE_CHANNEL=%s %s", sel.Name, shortSHA(tipFull), ver, sel.Name, cfg.Script),
				}
			}
		} else if _, err := resolveRepoScript(live.path, cfg.Script); err != nil {
			plan.Blockers = append(plan.Blockers, err.Error())
		} else {
			plan.Steps = []string{
				fmt.Sprintf("GITARC_RELEASE_VERSION=%s %s", ver, cfg.Script),
			}
		}
	}

	plan.Ready = len(plan.Blockers) == 0
	if plan.Ready {
		fpHead := headSHA
		if sel != nil {
			fpHead = sel.Name + "@" + tipFull
		}
		plan.Fingerprint = releaseFingerprint(fpHead, ver, act, cfg.Script)
	}
	return plan, nil
}

// releaseCutCommitInfo: kesilecek commit'in konusu ve üstündeki etiketler (sıralı). Okunamazsa boş döner; plan bundan dolayı düşmez.
func releaseCutCommitInfo(ctx context.Context, repoPath, ref string) (subject string, tags []string) {
	if out, _, err := runCmd(ctx, repoPath, "git", "log", "-1", "--format=%s", ref); err == nil {
		subject = strings.TrimSpace(out)
	}
	if out, _, err := runCmd(ctx, repoPath, "git", "tag", "--points-at", ref, "--sort=refname"); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				tags = append(tags, l)
			}
		}
	}
	return subject, tags
}

// releaseAlreadyTaggedBlocker: kesilecek commit zaten BAŞKA bir sürüm etiketini taşıyorsa yeni sürüm öncekiyle birebir aynı olur
// (örn. eski bir commit'te kalmış çalışma klasöründen kararlı sürüm kesmek). Saf; aynı adlı etiket başka bir engelle ("zaten mevcut") raporlanır.
// releaseAlreadyCut: sürüm etiketi kesilecek commit'in üstündeyse sürüm zaten kesilmiştir; yineleme engelinin
// (hata olmayan) açıklamasını döndürür. Etiket başka bir commit'teyse gerçek bir çakışmadır → false.
func releaseAlreadyCut(tagExistsMsg string, tipTags []string, version string) (bool, []string) {
	if tagExistsMsg == "" {
		return false, nil
	}
	for _, tg := range tipTags {
		if tg == version {
			return true, []string{tagExistsMsg}
		}
	}
	return false, nil
}

func releaseAlreadyTaggedBlocker(shortHead string, tags []string, version string) string {
	var others []string
	for _, tg := range tags {
		if tg != version {
			others = append(others, tg)
		}
	}
	if len(others) == 0 {
		return ""
	}
	return fmt.Sprintf("Kesilecek commit (%s) zaten %s etiketli; yeni sürüm öncekiyle birebir aynı olur. Önce yeni değişiklikleri o kanala birleştirin ya da doğru kanalı seçin", shortHead, strings.Join(others, ", "))
}

func (m *Manager) releasePlanSim(version, action, channel string) (model.ReleasePlan, error) {
	snap, err := m.Snapshot()
	if err != nil {
		return model.ReleasePlan{}, err
	}
	latestTag := "v" + AppVersion
	patch, minor, major := bumpSemVer(latestTag)
	ver := strings.TrimSpace(version)
	if ver == "" {
		ver = patch
	}
	cfg := model.ReleaseConfig{Mode: "tag_release", Changelog: "CHANGELOG.md"}
	act := normalizeReleaseAction(action, cfg)
	headSHA := "9f10b77"
	if len(snap.Nodes) > 0 {
		headSHA = snap.Nodes[len(snap.Nodes)-1].ShortSHA
	}
	var simChannels []model.ReleaseChannel
	stableName := snap.Repo.DefaultBranch
	if stableName == "" {
		stableName = "main"
	}
	for _, tr := range snap.Repo.Tracks {
		ch := model.ReleaseChannel{Name: tr.Name, Stable: tr.Name == stableName}
		if !ch.Stable {
			ch.Suffix = channelSuffix(tr.Name)
		}
		simChannels = append(simChannels, ch)
	}
	if len(simChannels) < 2 {
		simChannels = nil
	}
	selChannel := ""
	prerelease := false
	if c := strings.TrimSpace(channel); c != "" {
		for _, ch := range simChannels {
			if ch.Name == c {
				selChannel = c
				prerelease = !ch.Stable
				if prerelease && strings.TrimSpace(version) == "" {
					ver = fmt.Sprintf("%s-%s.1", patch, ch.Suffix)
					patch = ver
				}
			}
		}
		if selChannel == "" {
			return model.ReleasePlan{}, fmt.Errorf("bilinmeyen release kanalı: %q", c)
		}
	}
	plan := model.ReleasePlan{
		Channels:       simChannels,
		StableChannel:  stableName,
		Channel:        selChannel,
		Prerelease:     prerelease,
		Mode:           "simulation",
		DefaultBranch:  snap.Repo.DefaultBranch,
		CurrentBranch:  snap.Repo.DefaultBranch,
		HeadSHA:        headSHA,
		HeadClean:      true,
		MainCIState:    "SUCCESS",
		LatestTag:      latestTag,
		SuggestedPatch: patch,
		SuggestedMinor: minor,
		SuggestedMajor: major,
		Version:        ver,
		Action:         act,
		Notes:          "- Demo release notes collected from CHANGELOG.md",
		Config:         cfg,
		Steps: []string{
			fmt.Sprintf("[Demo] %s için %s akışı simüle edilir", ver, act),
		},
	}
	if err := validateReleaseVersion(ver); err != nil {
		plan.Blockers = append(plan.Blockers, err.Error())
	}
	if prerelease && !strings.Contains(ver, "-") {
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("'%s' ön-sürüm kanalıdır; kararlı sürüm (%s) kesilemez", selChannel, ver))
	}
	if act == "run_script" {
		plan.Blockers = append(plan.Blockers, ".gitarc.json içinde release.script tanımlı değil (demo)")
	}
	plan.Ready = len(plan.Blockers) == 0
	if plan.Ready {
		plan.Fingerprint = releaseFingerprint(headSHA+"|"+selChannel, ver, act, cfg.Script)
	}
	return plan, nil
}

// ApplyRelease executes the planned release action after verifying the plan fingerprint.
func (m *Manager) ApplyRelease(version, action, notes, confirm string, paramValues map[string]string) (model.ReleaseResult, error) {
	return m.ApplyReleaseChannel(version, action, notes, confirm, "", paramValues)
}

// ApplyReleaseChannel: kanal modunda önce kanalın uzaktaki ucu tazelenir (eski uca etiket konmasın);
// uç değiştiyse plan parmak izi tutmaz ve uygulama reddedilir.
func (m *Manager) ApplyReleaseChannel(version, action, notes, confirm, channel string, paramValues map[string]string) (model.ReleaseResult, error) {
	if ch := strings.TrimSpace(channel); ch != "" {
		if live, ok := m.activeLiveRepo(); ok {
			fctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			remote := "origin"
			if snap, err := m.Snapshot(); err == nil && strings.TrimSpace(snap.Repo.RemoteName) != "" {
				remote = strings.TrimSpace(snap.Repo.RemoteName)
			}
			err := fetchChannelTip(fctx, live.path, remote, ch)
			cancel()
			if err != nil {
				return model.ReleaseResult{}, err
			}
		}
	}
	plan, err := m.ReleasePlanChannel(version, action, channel)
	if err != nil {
		return model.ReleaseResult{}, err
	}
	if !plan.Ready {
		return model.ReleaseResult{}, fmt.Errorf("release uygulanamaz: %s", strings.Join(plan.Blockers, "; "))
	}
	if strings.TrimSpace(confirm) == "" || strings.TrimSpace(confirm) != plan.Fingerprint {
		return model.ReleaseResult{}, fmt.Errorf("release planı değişti veya onaylanmadı; planı yeniden inceleyip onaylayın")
	}
	finalNotes := strings.TrimSpace(notes)
	if finalNotes == "" {
		finalNotes = plan.Notes
	}

	if live, ok := m.activeLiveRepo(); ok {
		return m.applyReleaseLive(live, plan, finalNotes, paramValues)
	}
	// Simulation mode
	isDry := isDryRunRelease(plan.Config.Params, paramValues)
	progKey := m.releaseProgressKey()
	if err := m.tryBeginReleaseProgressFor(progKey, plan.Version, plan.Action, isDry); err != nil {
		return model.ReleaseResult{}, err
	}
	m.addReleaseStepFor(progKey, "Demo plan doğrulandı", "ok")
	m.addReleaseStepFor(progKey, plan.Version+" simüle edildi", "ok")
	m.finishReleaseProgressFor(progKey, nil)
	m.recordLogFor(progKey, "ok", "Release", plan.Version, fmt.Sprintf("Demo release (%s) oluşturuldu", plan.Action), "")
	snap, _ := m.Snapshot()
	return model.ReleaseResult{
		OK:          true,
		Version:     plan.Version,
		Action:      plan.Action,
		DryRun:      isDry,
		Tag:         plan.Version,
		ParsedSteps: []string{"Demo plan doğrulandı", plan.Version + " yayınlandı"},
		Message:     fmt.Sprintf("✓ Demo: %s (%s) simüle edildi", plan.Version, plan.Action),
		Snapshot:    snap,
	}, nil
}

func (m *Manager) applyReleaseLive(live *repoEntry, plan model.ReleasePlan, notes string, paramValues map[string]string) (res model.ReleaseResult, retErr error) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	progKey := live.id
	if progKey == "" {
		progKey = m.releaseProgressKey()
	}
	isDry := plan.Action == "run_script" && isDryRunRelease(plan.Config.Params, paramValues)
	if err := m.tryBeginReleaseProgressFor(progKey, plan.Version, plan.Action, isDry); err != nil {
		return model.ReleaseResult{}, err
	}
	m.setReleaseCancelFor(progKey, cancel) // "Durdur & Sil" betiği/işlemi bu bağlamdan durdurur
	defer func() {
		m.finishReleaseProgressFor(progKey, retErr)
	}()

	remoteName := pushRemoteFor(ctx, live.path, plan.DefaultBranch)
	hasOrigin := false
	isGH := false
	if _, err := checkPushRemote(ctx, live.path, remoteName); err == nil {
		hasOrigin = true
		if _, rerr := ghRepoFor(ctx, live.path, remoteName); rerr == nil {
			isGH = true
		}
	}
	_, ghErr := exec.LookPath("gh")
	hasGH := isGH && ghErr == nil

	switch plan.Action {
	case "tag_release":
		m.addReleaseStepFor(progKey, "git tag -a "+plan.Version+" oluşturuluyor", "running")
		tagArgs := []string{"tag", "-a", plan.Version, "-m", "Release " + plan.Version}
		if plan.Channel != "" && plan.TipSHA != "" {
			tagArgs = append(tagArgs, plan.TipSHA) // kanalın ucu; HEAD değil
		}
		if out, _, err := runCmd(ctx, live.path, "git", tagArgs...); err != nil {
			m.recordLogFor(live.id, "error", "Release", plan.Version, "Tag oluşturulamadı", strings.TrimSpace(out))
			return model.ReleaseResult{}, fmt.Errorf("tag oluşturulamadı: %s", strings.TrimSpace(out))
		}
		m.appendReleaseLogLineFor(progKey, "✓ git tag -a "+plan.Version+" ok")
		var outputs []string
		outputs = append(outputs, "git tag -a "+plan.Version+" ok")
		var parsedSteps []string
		parsedSteps = append(parsedSteps, "Tag "+plan.Version+" oluşturuldu")
		if hasOrigin {
			m.addReleaseStepFor(progKey, "Tag "+remoteName+" uzak deposuna pushlanıyor", "running")
			if out, _, err := runCmd(ctx, live.path, "git", "push", remoteName, plan.Version); err != nil {
				m.recordLogFor(live.id, "error", "Release", plan.Version, "Tag pushlanamadı", strings.TrimSpace(out))
				return model.ReleaseResult{}, fmt.Errorf("tag oluşturuldu ama %s uzak deposuna pushlanamadı: %s", remoteName, strings.TrimSpace(out))
			}
			m.appendReleaseLogLineFor(progKey, "✓ git push "+remoteName+" "+plan.Version+" ok")
			outputs = append(outputs, "git push "+remoteName+" "+plan.Version+" ok")
			parsedSteps = append(parsedSteps, "Tag "+remoteName+" uzak deposuna pushlandı")
		}
		relURL := ""
		if hasGH {
			m.addReleaseStepFor(progKey, "GitHub Release "+plan.Version+" oluşturuluyor", "running")
			args := []string{"release", "create", plan.Version, "--title", plan.Version, "--notes", notes}
			if plan.Prerelease || strings.Contains(plan.Version, "-") {
				args = append(args, "--prerelease", "--latest=false") // ön-sürüm "Latest" olmaz
			}
			out, _, err := runGH(ctx, live.path, remoteName, args...)
			if err != nil {
				m.recordLogFor(live.id, "error", "Release", plan.Version, "GitHub Release açılamadı", strings.TrimSpace(out))
				return model.ReleaseResult{}, fmt.Errorf("tag pushlandı ama GitHub Release oluşturulamadı: %s", strings.TrimSpace(out))
			}
			relURL = strings.TrimSpace(out)
			m.appendReleaseLogLineFor(progKey, "✓ gh release create: "+relURL)
			outputs = append(outputs, "gh release create: "+relURL)
			parsedSteps = append(parsedSteps, "GitHub Release "+plan.Version+" yayınlandı")
		}
		m.addReleaseStepFor(progKey, "CHANGELOG arşiv PR'ı kontrol ediliyor", "running")
		if step, line := archiveChangelogUnlessPrerelease(ctx, live.path, remoteName, hasOrigin, hasGH, plan); step != "" {
			parsedSteps = append(parsedSteps, step)
			m.addReleaseStepFor(progKey, step, "ok")
			if line != "" {
				m.appendReleaseLogLineFor(progKey, line)
				outputs = append(outputs, line)
			}
		}
		InvalidateGHCache(live.path)
		m.recordLogFor(live.id, "ok", "Release", plan.Version, fmt.Sprintf("%s tag & release yayınlandı", plan.Version), relURL)
		snap, _ := m.Snapshot()
		return model.ReleaseResult{
			OK:          true,
			Version:     plan.Version,
			Action:      plan.Action,
			Tag:         plan.Version,
			URL:         relURL,
			Output:      strings.Join(outputs, "\n"),
			ParsedSteps: parsedSteps,
			Message:     fmt.Sprintf("✓ %s etiketi oluşturuldu ve yayınlandı", plan.Version),
			Snapshot:    snap,
		}, nil

	case "release_pr":
		relBranch := "release/" + plan.Version
		baseRef := "HEAD"
		if plan.Channel != "" && plan.TipSHA != "" {
			baseRef = plan.TipSHA
		}
		wtDir, wtCleanup, err := openTempWorktree(ctx, live.path, "gitarc-relpr-*", baseRef, relBranch)
		if err != nil {
			return model.ReleaseResult{}, fmt.Errorf("izole release worktree açılamadı: %v", err)
		}
		defer wtCleanup()
		changelogName := plan.Config.Changelog
		if changelogName == "" {
			changelogName = "CHANGELOG.md"
		}
		clPath, clErr := SafeRepoPath(wtDir, changelogName)
		if clErr != nil {
			return model.ReleaseResult{}, fmt.Errorf("geçersiz changelog yolu: %w", clErr)
		}
		updated := false
		if raw, err := os.ReadFile(clPath); err == nil {
			if next, ok := promoteChangelogSection(string(raw), plan.Version, time.Now().Format("2006-01-02")); ok {
				if err := os.WriteFile(clPath, []byte(next), 0o644); err != nil {
					return model.ReleaseResult{}, err
				}
				updated = true
			}
		}
		commitArgs := []string{"commit", "-m", "chore(release): prepare " + plan.Version}
		if updated {
			if out, _, err := runCmd(ctx, wtDir, "git", "add", "--", changelogName); err != nil {
				return model.ReleaseResult{}, fmt.Errorf("changelog stage edilemedi: %s", strings.TrimSpace(out))
			}
		} else {
			commitArgs = append(commitArgs, "--allow-empty")
		}
		if out, _, err := runCmd(ctx, wtDir, "git", commitArgs...); err != nil {
			return model.ReleaseResult{}, fmt.Errorf("release commit atılamadı: %s", strings.TrimSpace(out))
		}
		var outputs []string
		outputs = append(outputs, "branch "+relBranch+" committed")
		if hasOrigin {
			if out, _, err := runCmd(ctx, wtDir, "git", "push", "-u", remoteName, relBranch); err != nil {
				return model.ReleaseResult{}, fmt.Errorf("release dalı pushlanamadı: %s", strings.TrimSpace(out))
			}
			outputs = append(outputs, "git push -u "+remoteName+" "+relBranch+" ok")
		}
		prURL := ""
		if hasGH {
			urlOut, err := createGitHubPR(ctx, live.path, createPRParams{
				WorkDir:    wtDir,
				Remote:     remoteName,
				HeadBranch: relBranch,
				BaseBranch: plan.DefaultBranch,
				Title:      "chore(release): " + plan.Version,
				Body:       notes,
			})
			if err != nil {
				return model.ReleaseResult{}, fmt.Errorf("release dalı pushlandı ancak PR açılamadı: %v", err)
			}
			prURL = urlOut
			outputs = append(outputs, "gh pr create: "+prURL)
		}
		InvalidateGHCache(live.path)
		m.recordLogFor(live.id, "ok", "Release PR", relBranch, fmt.Sprintf("%s için release PR hazırlandı", plan.Version), prURL)
		snap, _ := m.Snapshot()
		return model.ReleaseResult{
			OK:       true,
			Version:  plan.Version,
			Action:   plan.Action,
			Branch:   relBranch,
			URL:      prURL,
			Output:   strings.Join(outputs, "\n"),
			Message:  fmt.Sprintf("✓ %s dalı oluşturuldu ve yayınlandı", relBranch),
			Snapshot: snap,
		}, nil

	case "run_script":
		runDir := live.path
		if plan.Channel != "" {
			// Kanal modu: betik kullanıcının klasöründe değil, kanalın ucunda açılan izole (detached) klasörde koşar.
			m.addReleaseStepFor(progKey, "Kanal ucu ("+plan.Channel+" "+shortSHA(plan.TipSHA)+") için izole klasör açılıyor", "running")
			wt, cleanup, werr := addChannelWorktree(ctx, live.path, plan.TipSHA)
			if werr != nil {
				return model.ReleaseResult{}, werr
			}
			defer cleanup()
			runDir = wt
		}
		scriptAbs, err := resolveRepoScript(runDir, plan.Config.Script)
		if err != nil {
			return model.ReleaseResult{}, err
		}
		cmd := exec.CommandContext(ctx, scriptAbs, plan.Version)
		cmd.Dir = runDir
		env := append(os.Environ(),
			"GITARC_RELEASE_VERSION="+plan.Version,
			"GITARC_RELEASE_NOTES="+notes,
			"GITARC_DEFAULT_BRANCH="+plan.DefaultBranch,
		)
		if plan.Channel != "" {
			env = append(env,
				"GITARC_RELEASE_CHANNEL="+plan.Channel,
				"GITARC_RELEASE_PRERELEASE="+strconv.FormatBool(plan.Prerelease),
			)
		}
		// Sadece .gitarc.json içinde beyan edilen güvenli parametre anahtarları iletilir (key allowlist + güvenlik filtresi).
		for _, p := range plan.Config.Params {
			if isForbiddenReleaseEnvKey(p.Key) {
				continue
			}
			val := p.Default
			if paramValues != nil {
				if v, ok := paramValues[p.Key]; ok {
					val = strings.TrimSpace(v)
				}
			}
			env = append(env, p.Key+"="+val)
		}
		cmd.Env = env
		m.addReleaseStepFor(progKey, plan.Config.Script+" çalıştırılıyor ("+plan.Version+")", "running")
		rawOut, err := runCmdStreaming(ctx, cmd, func(line string) { m.appendReleaseLogLineFor(progKey, line) })
		outStr := strings.TrimSpace(rawOut)
		if err != nil {
			m.recordLogFor(live.id, "error", "Release Script", plan.Version, "Özel release scripti başarısız", outStr)
			return model.ReleaseResult{}, fmt.Errorf("release scripti hata verdi: %v\n%s", err, outStr)
		}
		parsedSteps := parseReleaseSteps(outStr)
		if !isDry {
			m.addReleaseStepFor(progKey, "CHANGELOG arşiv PR'ı hazırlanıyor", "running")
			if step, line := archiveChangelogUnlessPrerelease(ctx, live.path, remoteName, hasOrigin, hasGH, plan); step != "" {
				parsedSteps = append(parsedSteps, step)
				m.addReleaseStepFor(progKey, step, "ok")
				if line != "" {
					m.appendReleaseLogLineFor(progKey, line)
					if outStr != "" {
						outStr += "\n"
					}
					outStr += line
				}
			}
		}
		InvalidateGHCache(live.path)
		m.recordLog("ok", "Release Script", plan.Version, fmt.Sprintf("%s çalıştırıldı", plan.Config.Script), outStr)
		snap, _ := m.Snapshot()
		return model.ReleaseResult{
			OK:          true,
			Version:     plan.Version,
			Action:      plan.Action,
			DryRun:      isDry,
			Tag:         plan.Version,
			Output:      outStr,
			ParsedSteps: parsedSteps,
			Message:     fmt.Sprintf("✓ %s başarıyla çalıştırıldı (%s)", plan.Config.Script, plan.Version),
			Snapshot:    snap,
		}, nil
	}

	return model.ReleaseResult{}, fmt.Errorf("desteklenmeyen release eylemi: %q", plan.Action)
}

// archiveChangelogUnlessPrerelease: CHANGELOG arşiv PR'ı yalnızca kararlı sürümler içindir;
// ön-sürüm (v1.2.3-beta.1) [Yayımlanmamış] bölümünü tarihlemez.
func archiveChangelogUnlessPrerelease(ctx context.Context, repoPath, remoteName string, hasOrigin, hasGH bool, plan model.ReleasePlan) (string, string) {
	if plan.Prerelease || strings.Contains(plan.Version, "-") {
		return "", ""
	}
	return autoArchiveChangelogPR(ctx, repoPath, remoteName, hasOrigin, hasGH, plan)
}

func isDryRunRelease(params []model.ReleaseParam, values map[string]string) bool {
	if values != nil {
		if v, ok := values["DRY_RUN"]; ok {
			return strings.EqualFold(strings.TrimSpace(v), "true")
		}
	}
	for _, p := range params {
		if p.Key == "DRY_RUN" {
			return strings.EqualFold(strings.TrimSpace(p.Default), "true")
		}
	}
	return false
}

// autoArchiveChangelogPR promotes `## [Yayımlanmamış]` / `## [Unreleased]` to `## [X.Y.Z] - YYYY-MM-DD`
// in an isolated worktree (`chore/changelog-<version>`) and opens a PR after a real release succeeds.
// Never touches the user's working tree and never fails an already-published release.
func autoArchiveChangelogPR(ctx context.Context, repoPath, remoteName string, hasOrigin, hasGH bool, plan model.ReleasePlan) (stepMsg, logLine string) {
	changelogName := plan.Config.Changelog
	if changelogName == "" {
		changelogName = "CHANGELOG.md"
	}
	safeSrc, pathErr := SafeRepoPath(repoPath, changelogName)
	if pathErr != nil {
		return "", ""
	}
	baseRef := "HEAD"
	if plan.Channel != "" && plan.TipSHA != "" {
		baseRef = plan.TipSHA
	}
	var rawStr string
	if baseRef != "HEAD" {
		cleanCL := normalizeRelRepoPath(changelogName)
		if out, _, err := runCmd(ctx, repoPath, "git", "show", baseRef+":"+cleanCL); err == nil {
			rawStr = out
		}
	}
	if rawStr == "" {
		raw, err := os.ReadFile(safeSrc)
		if err != nil {
			return "", ""
		}
		rawStr = string(raw)
	}
	if extractChangelogUnreleased(rawStr) == "" {
		return "", ""
	}
	nextContent, ok := promoteChangelogSection(rawStr, plan.Version, time.Now().Format("2006-01-02"))
	if !ok {
		return "", ""
	}

	archiveBranch := "chore/changelog-" + plan.Version
	wtDir, wtCleanup, err := openTempWorktree(ctx, repoPath, "gitarc-cl-archive-*", baseRef, archiveBranch)
	if err != nil {
		return "CHANGELOG arşiv dalı atlandı (dal zaten var olabilir)", "changelog archive skipped: " + err.Error()
	}
	defer wtCleanup()
	safeDst, dstErr := SafeRepoPath(wtDir, changelogName)
	if dstErr != nil {
		return "CHANGELOG arşivlenemedi (geçersiz yol)", dstErr.Error()
	}
	if err := os.WriteFile(safeDst, []byte(nextContent), 0o644); err != nil {
		return "CHANGELOG arşivlenemedi", err.Error()
	}
	if out, _, err := runCmd(ctx, wtDir, "git", "add", changelogName); err != nil {
		return "CHANGELOG stage edilemedi", strings.TrimSpace(out)
	}
	if out, _, err := runCmd(ctx, wtDir, "git", "commit", "-m", "chore(changelog): archive "+plan.Version); err != nil {
		return "CHANGELOG commit atılamadı", strings.TrimSpace(out)
	}
	if !hasOrigin {
		return "CHANGELOG.md " + archiveBranch + " dalında arşivlendi (yerel)", "branch " + archiveBranch + " committed"
	}
	if out, _, err := runCmd(ctx, wtDir, "git", "push", "-u", remoteName, archiveBranch); err != nil {
		return "CHANGELOG arşiv dalı pushlanamadı", strings.TrimSpace(out)
	}
	if !hasGH {
		return "CHANGELOG.md arşiv dalı pushlandı (" + archiveBranch + ")", "git push -u " + remoteName + " " + archiveBranch + " ok"
	}
	prTitle := "chore(changelog): " + plan.Version + " değişikliklerini arşivle"
	prBody := fmt.Sprintf("`%s` sürümü yayınlandığı için `CHANGELOG.md` içindeki `[Yayımlanmamış]` bölümü `## [%s]` başlığı altına taşındı; bir sonraki sürümde yalnızca yeni değişiklikler listelenecek.", plan.Version, strings.TrimPrefix(plan.Version, "v"))
	prURL, err := createGitHubPR(ctx, repoPath, createPRParams{
		WorkDir:    wtDir,
		Remote:     remoteName,
		HeadBranch: archiveBranch,
		BaseBranch: plan.DefaultBranch,
		Title:      prTitle,
		Body:       prBody,
	})
	if err != nil {
		return "CHANGELOG arşiv dalı pushlandı ama PR açılamadı", err.Error()
	}
	return "CHANGELOG.md arşivlendi (PR açıldı: " + archiveBranch + ")", "changelog archive PR: " + prURL
}

func releaseMainCIGate(act, mainCIState, defBranch string) (blocker, warning string) {
	if defBranch == "" {
		defBranch = "main"
	}
	isPublish := act == "tag_release" || act == "run_script"
	switch mainCIState {
	case "RUNNING":
		msg := fmt.Sprintf("%s CI testleri hâlâ koşuyor; release oluşturmadan önce testlerin bitmesini bekleyin", defBranch)
		if isPublish {
			return msg, ""
		}
		return "", msg
	case "FAILURE":
		msg := fmt.Sprintf("%s CI testleri başarısız (FAILURE); release öncesi hatayı giderin", defBranch)
		if isPublish {
			return msg, ""
		}
		return "", msg
	default:
		return "", ""
	}
}
