package gitengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"gitarc/internal/model"
)

// GuardConfig defines repository security policies to prevent accidental leaks.
type GuardConfig struct {
	NoGitAddAll     bool     `json:"noGitAddAll"`
	SecretPatterns  []string `json:"secretPatterns"`
	ContentPatterns []string `json:"contentPatterns"`
}

// DefaultGuardConfig enforces strict defaults even when no .gitarc exists.
var DefaultGuardConfig = GuardConfig{
	NoGitAddAll: true,
	SecretPatterns: []string{
		"img/logoyeni.jpg",
		"referans/**",
		"referans/*",
		"referans",
		".mcp.json",
		".env*",
		"*.env",
		"*.pem",
		"*.key",
		"*.p12",
		"id_*",
		"id_rsa*",
		"id_ed25519*",
	},
	ContentPatterns: []string{
		// Parçalı yazım: tarayıcı kendi kaynak dosyasını (guard_config.go) özel anahtar sanıp engellemesin.
		"BEGIN " + "OPENSSH PRIVATE KEY",
		"BEGIN " + "RSA PRIVATE KEY",
		"BEGIN " + "EC PRIVATE KEY",
		"BEGIN " + "ENCRYPTED PRIVATE KEY",
		"BEGIN " + "PRIVATE KEY",
		"BEGIN " + "DSA PRIVATE KEY",
		"PRIVATE " + "KEY-----",
	},
}

const maxSecretScanBytes int64 = 32 * 1024 * 1024

type secretTokenRule struct {
	name string
	re   *regexp.Regexp
}

// Parçalı yazım: guard_config.go kendi kendini gizli token sanıp engellemesin.
var secretTokenRules = []secretTokenRule{
	{name: "GitHub Token (ghp_)", re: regexp.MustCompile(`\bgh` + `p_[A-Za-z0-9]{20,}\b`)},
	{name: "GitHub PAT (github_pat_)", re: regexp.MustCompile(`\bgithub_` + `pat_[A-Za-z0-9_]{20,}\b`)},
	{name: "GitHub Token (gh*_)", re: regexp.MustCompile(`\bgh[ousr]` + `_[A-Za-z0-9]{20,}\b`)},
	{name: "AWS Access Key (AKIA)", re: regexp.MustCompile(`\bAK` + `IA[0-9A-Z]{16}\b`)},
	{name: "API Secret Key (sk-)", re: regexp.MustCompile(`\bsk` + `-(?:proj-|ant-api\d+-|live_|test_)?[A-Za-z0-9_-]{20,}\b`)},
}

var userHomeLeakRe = regexp.MustCompile(`/(?:Users|home)/[a-zA-Z0-9._-]+`)

func matchSecretToken(content string) string {
	for _, rule := range secretTokenRules {
		if rule.re.MatchString(content) {
			return rule.name
		}
	}
	return ""
}

// SecretFinding represents a single finding from unified secret/privacy scanning.
type SecretFinding struct {
	Path    string `json:"path"`
	Pattern string `json:"pattern"`
	Reason  string `json:"reason"`
}

// SecretScanResult summarizes a unified ScanPathsForSecrets run.
type SecretScanResult struct {
	Scanned  int
	Findings []SecretFinding
}

func normalizeRelRepoPath(relPath string) string {
	raw := strings.TrimSpace(relPath)
	if raw == "" {
		return ""
	}
	norm := filepath.ToSlash(filepath.Clean(raw))
	norm = strings.TrimPrefix(norm, "./")
	return norm
}

func isExactTrackedFile(ctx context.Context, repoPath, cleanRel string) (exact bool, hasChildren bool) {
	out, _, err := runCmd(ctx, repoPath, "git", "ls-files", "--", cleanRel)
	if err != nil {
		return false, false
	}
	for _, line := range strings.Split(out, "\n") {
		p := normalizeRelRepoPath(line)
		if p == "" || p == "." {
			continue
		}
		if p == cleanRel {
			exact = true
		} else if strings.HasPrefix(p, cleanRel+"/") {
			hasChildren = true
		}
	}
	return exact, hasChildren
}

// ValidateExplicitRepoFilePath ensures relPath refers to a single safe file inside repoPath
// (rejecting directories, root ".", trailing slashes, traversal, outside symlinks, and untracked missing paths).
// Deleted tracked single files remain allowed (deletedTracked=true).
func ValidateExplicitRepoFilePath(ctx context.Context, repoPath, relPath string) (cleanRel, fullPath string, deletedTracked bool, err error) {
	raw := strings.TrimSpace(relPath)
	if raw == "" || strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, "\\") {
		return "", "", false, fmt.Errorf("GÜVENLİK ENGELİ: klasör veya kök dizin yolu ('%s') kabul edilmez; her dosya açıkça belirtilmelidir", relPath)
	}
	cleanRel = normalizeRelRepoPath(raw)
	if cleanRel == "" || cleanRel == "." || cleanRel == ".." {
		return "", "", false, fmt.Errorf("GÜVENLİK ENGELİ: klasör veya kök dizin yolu ('%s') kabul edilmez; her dosya açıkça belirtilmelidir", relPath)
	}
	fullPath, err = SafeRepoPath(repoPath, raw)
	if err != nil {
		return "", "", false, fmt.Errorf("GÜVENLİK ENGELİ: %v", err)
	}
	st, lstatErr := os.Lstat(fullPath)
	if lstatErr == nil {
		if st.IsDir() {
			return "", "", false, fmt.Errorf("GÜVENLİK ENGELİ: '%s' bir klasördür; yalnızca tekil dosya yollarına izin verilir", cleanRel)
		}
		if st.Mode()&os.ModeSymlink != 0 {
			if targetSt, statErr := os.Stat(fullPath); statErr == nil && targetSt.IsDir() {
				return "", "", false, fmt.Errorf("GÜVENLİK ENGELİ: '%s' bir klasördür; yalnızca tekil dosya yollarına izin verilir", cleanRel)
			}
		}
		return cleanRel, fullPath, false, nil
	}
	if errors.Is(lstatErr, os.ErrNotExist) {
		exact, hasChildren := isExactTrackedFile(ctx, repoPath, cleanRel)
		if exact {
			return cleanRel, fullPath, true, nil
		}
		if hasChildren {
			return "", "", false, fmt.Errorf("GÜVENLİK ENGELİ: '%s' bir klasördür; yalnızca tekil dosya yollarına izin verilir", cleanRel)
		}
		return "", "", false, fmt.Errorf("'%s' dosyası çalışma ağacında bulunamadı ve git tarafından izlenmiyor", cleanRel)
	}
	return "", "", false, fmt.Errorf("'%s' dosyası denetlenemedi: %w", cleanRel, lstatErr)
}

func scanFileContentStream(fullPath string, contentPatterns []string, userHomeRe *regexp.Regexp) (secretPat string, homeLeak string, err error) {
	st, err := os.Stat(fullPath)
	if err != nil {
		return "", "", err
	}
	if st.IsDir() {
		return "", "", fmt.Errorf("klasör yolu içerik taraması için geçerli değil")
	}
	if st.Size() > maxSecretScanBytes {
		return "", "", fmt.Errorf("dosya 32 MB tarama sınırını aşıyor; taranamadı")
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return "", "", err
	}
	defer f.Close()

	const (
		chunkSize   = 64 * 1024
		overlapSize = 256
	)
	buf := make([]byte, chunkSize)
	var tail []byte
	var totalRead int64
	for {
		n, readErr := f.Read(buf)
		if n > 0 {
			totalRead += int64(n)
			if totalRead > maxSecretScanBytes {
				return "", "", fmt.Errorf("dosya 32 MB tarama sınırını aşıyor; taranamadı")
			}
			window := make([]byte, len(tail)+n)
			copy(window, tail)
			copy(window[len(tail):], buf[:n])
			contentStr := string(window)
			for _, pat := range contentPatterns {
				if strings.Contains(contentStr, pat) {
					return pat, homeLeak, nil
				}
			}
			if tokPat := matchSecretToken(contentStr); tokPat != "" {
				return tokPat, homeLeak, nil
			}
			if userHomeRe != nil && homeLeak == "" {
				if loc := userHomeRe.FindString(contentStr); loc != "" {
					homeLeak = loc
				}
			}
			if len(window) > overlapSize {
				tail = append(tail[:0], window[len(window)-overlapSize:]...)
			} else {
				tail = append(tail[:0], window...)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", "", readErr
		}
	}
	return "", homeLeak, nil
}

// LoadGuardConfig reads .gitarc or .gitarc.json from repoPath or returns DefaultGuardConfig.
func LoadGuardConfig(repoPath string) GuardConfig {
	cfg := GuardConfig{
		NoGitAddAll:     DefaultGuardConfig.NoGitAddAll,
		SecretPatterns:  append([]string(nil), DefaultGuardConfig.SecretPatterns...),
		ContentPatterns: append([]string(nil), DefaultGuardConfig.ContentPatterns...),
	}

	for _, fname := range []string{".gitarc", ".gitarc.json"} {
		p := filepath.Join(repoPath, fname)
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var parsed GuardConfig
		if err := json.Unmarshal(data, &parsed); err == nil {
			cfg.NoGitAddAll = parsed.NoGitAddAll || cfg.NoGitAddAll
			if len(parsed.SecretPatterns) > 0 {
				cfg.SecretPatterns = mergeUniquePatterns(cfg.SecretPatterns, parsed.SecretPatterns)
			}
			if len(parsed.ContentPatterns) > 0 {
				cfg.ContentPatterns = mergeUniquePatterns(cfg.ContentPatterns, parsed.ContentPatterns)
			}
			break
		}
	}
	return cfg
}

func mergeUniquePatterns(base, custom []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range append(base, custom...) {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			out = append(out, trimmed)
		}
	}
	return out
}

// IsSecretPath tests whether a relative file path matches any secret pattern.
func IsSecretPath(relPath string, patterns []string) (bool, string) {
	norm := filepath.ToSlash(filepath.Clean(relPath))
	norm = strings.TrimPrefix(norm, "./")
	normLower := strings.ToLower(norm)
	baseLower := strings.ToLower(filepath.Base(norm))

	for _, p := range patterns {
		patNorm := filepath.ToSlash(strings.TrimSpace(p))
		patNorm = strings.TrimPrefix(patNorm, "./")
		patLower := strings.ToLower(patNorm)

		// 1. Directory prefix match (e.g. referans/**, referans/*, referans/)
		if strings.HasSuffix(patLower, "/**") {
			dirPrefix := strings.TrimSuffix(patLower, "/**")
			if normLower == dirPrefix || strings.HasPrefix(normLower, dirPrefix+"/") {
				return true, p
			}
		} else if strings.HasSuffix(patLower, "/*") {
			dirPrefix := strings.TrimSuffix(patLower, "/*")
			if normLower == dirPrefix || strings.HasPrefix(normLower, dirPrefix+"/") {
				return true, p
			}
		} else if strings.HasSuffix(patLower, "/") {
			if strings.HasPrefix(normLower, patLower) {
				return true, p
			}
		} else if normLower == patLower {
			return true, p
		}

		// 2. Basename wildcard or exact match
		if !strings.Contains(patNorm, "/") {
			if matched, _ := filepath.Match(patLower, baseLower); matched {
				return true, p
			}
		}

		// 3. Full relative path match
		if matched, _ := filepath.Match(patLower, normLower); matched {
			return true, p
		}
	}
	return false, ""
}

// SafeRepoPath ensures relPath stays strictly inside repoPath (rejecting absolute paths, ".." traversal, and outside symlinks).
func SafeRepoPath(repoPath, relPath string) (string, error) {
	relPath = strings.TrimSpace(relPath)
	if relPath == "" {
		return "", fmt.Errorf("boş dosya yolu")
	}
	if filepath.IsAbs(relPath) || strings.HasPrefix(relPath, "/") || strings.HasPrefix(relPath, "\\") {
		return "", fmt.Errorf("mutlak dosya yoluna izin verilmez: %q", relPath)
	}
	absRepo, err := filepath.Abs(repoPath)
	if err != nil {
		return "", err
	}
	realRepo, err := filepath.EvalSymlinks(absRepo)
	if err != nil {
		realRepo = absRepo
	}
	full := filepath.Clean(filepath.Join(realRepo, filepath.FromSlash(relPath)))
	rel, err := filepath.Rel(realRepo, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("depo dışına çıkan dosya yoluna izin verilmez: %q", relPath)
	}
	if realTarget, err := filepath.EvalSymlinks(full); err == nil {
		relReal, err := filepath.Rel(realRepo, realTarget)
		if err != nil || relReal == ".." || strings.HasPrefix(relReal, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("depo dışına işaret eden sembolik bağa izin verilmez: %q", relPath)
		}
		return realTarget, nil
	}
	return full, nil
}

// CheckFileContentForSecretsStrict inspects the full file content (streaming, up to 32 MB)
// for sensitive private key headers and common API token formats, returning scan errors instead of swallowing them.
func CheckFileContentForSecretsStrict(repoPath, relPath string, contentPatterns []string) (bool, string, error) {
	fullPath, err := SafeRepoPath(repoPath, relPath)
	if err != nil {
		return false, "", err
	}
	secretPat, _, err := scanFileContentStream(fullPath, contentPatterns, nil)
	if err != nil {
		return false, "", err
	}
	if secretPat != "" {
		return true, secretPat, nil
	}
	return false, "", nil
}

// CheckFileContentForSecrets inspects file content for sensitive private key headers and API tokens.
func CheckFileContentForSecrets(repoPath, relPath string, contentPatterns []string) (bool, string) {
	hasSec, pat, err := CheckFileContentForSecretsStrict(repoPath, relPath, contentPatterns)
	if err != nil {
		return false, ""
	}
	return hasSec, pat
}

// ScanPathsForSecrets runs the exact same secret path/content/token rules used by the commit shield,
// plus user home path leak checks, and never silently reports missing/unreadable/directory paths as clean.
func ScanPathsForSecrets(repoPath string, liveMode bool, paths []string, cfg GuardConfig) SecretScanResult {
	var res SecretScanResult
	for _, rawPath := range paths {
		raw := strings.TrimSpace(rawPath)
		norm := normalizeRelRepoPath(raw)
		if raw == "" || norm == "" || norm == "." || norm == ".." || strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, "\\") {
			res.Findings = append(res.Findings, SecretFinding{
				Path:    rawPath,
				Pattern: "directory-unscanned",
				Reason:  "Klasör yolu doğrudan taranamaz; tekil dosya yolları verilmelidir (temiz sayılmaz).",
			})
			continue
		}

		if liveMode && repoPath != "" {
			fullPath, pathErr := SafeRepoPath(repoPath, raw)
			if pathErr != nil {
				res.Findings = append(res.Findings, SecretFinding{
					Path:    rawPath,
					Pattern: "path-traversal",
					Reason:  "GÜVENLİK ENGELİ: Depo dışındaki dosya yolları taranamaz.",
				})
				continue
			}
			if isSec, pat := IsSecretPath(norm, cfg.SecretPatterns); isSec {
				res.Findings = append(res.Findings, SecretFinding{
					Path:    rawPath,
					Pattern: pat,
					Reason:  fmt.Sprintf("Gizli/korumalı dosya deseni eşleşti (%s); repoya eklenmemelidir.", pat),
				})
			}
			st, lstatErr := os.Lstat(fullPath)
			if lstatErr != nil {
				if errors.Is(lstatErr, os.ErrNotExist) {
					res.Findings = append(res.Findings, SecretFinding{
						Path:    rawPath,
						Pattern: "missing-file",
						Reason:  "Dosya bulunamadı; taranamadı (temiz sayılmaz).",
					})
				} else {
					res.Findings = append(res.Findings, SecretFinding{
						Path:    rawPath,
						Pattern: "unreadable-file",
						Reason:  fmt.Sprintf("Dosya bilgisi okunamadı (%v); taranamadı (temiz sayılmaz).", lstatErr),
					})
				}
				continue
			}
			if st.IsDir() {
				res.Findings = append(res.Findings, SecretFinding{
					Path:    rawPath,
					Pattern: "directory-unscanned",
					Reason:  "Klasör yolu doğrudan taranamaz; tekil dosya yolları verilmelidir (temiz sayılmaz).",
				})
				continue
			}
			if st.Mode()&os.ModeSymlink != 0 {
				if targetSt, statErr := os.Stat(fullPath); statErr == nil && targetSt.IsDir() {
					res.Findings = append(res.Findings, SecretFinding{
						Path:    rawPath,
						Pattern: "directory-unscanned",
						Reason:  "Klasör yolu doğrudan taranamaz; tekil dosya yolları verilmelidir (temiz sayılmaz).",
					})
					continue
				}
			}
			secretPat, homeLeak, scanErr := scanFileContentStream(fullPath, cfg.ContentPatterns, userHomeLeakRe)
			if scanErr != nil {
				res.Findings = append(res.Findings, SecretFinding{
					Path:    rawPath,
					Pattern: "unreadable-file",
					Reason:  fmt.Sprintf("Dosya taranamadı (%v); temiz sayılmaz.", scanErr),
				})
				continue
			}
			res.Scanned++
			if secretPat != "" {
				res.Findings = append(res.Findings, SecretFinding{
					Path:    rawPath,
					Pattern: secretPat,
					Reason:  "Dosya içeriğinde gizli anahtar veya token tespit edildi!",
				})
			}
			if homeLeak != "" {
				res.Findings = append(res.Findings, SecretFinding{
					Path:    rawPath,
					Pattern: "User Home Path Leak",
					Reason:  fmt.Sprintf("Kişisel kullanıcı dosya yolu sızıntısı (%s). Kodda taşınabilir/göreceli yollar kullanılmalıdır.", homeLeak),
				})
			}
			continue
		}

		// Simulation mode: check secret filename patterns without disk I/O.
		if isSec, pat := IsSecretPath(norm, cfg.SecretPatterns); isSec {
			res.Findings = append(res.Findings, SecretFinding{
				Path:    rawPath,
				Pattern: pat,
				Reason:  fmt.Sprintf("Gizli/korumalı dosya deseni eşleşti (%s); repoya eklenmemelidir.", pat),
			})
		}
		res.Scanned++
	}
	return res
}

// StageSafeFiles stages only safe, non-ignored, non-secret files using explicit "git add -- <file>".
// It NEVER executes "git add -A", "git add .", or "git add -f".
func StageSafeFiles(ctx context.Context, repoPath string, requestedFiles []string, cfg GuardConfig) ([]string, error) {
	candidates := requestedFiles
	if len(candidates) == 0 {
		statusOut, _, err := runCmd(ctx, repoPath, "git", "status", "--porcelain", "-uall")
		if err != nil {
			return nil, fmt.Errorf("git status okunamadı: %v", err)
		}
		candidates = parsePorcelainFiles(statusOut)
	}

	if len(candidates) == 0 {
		return nil, fmt.Errorf("çalışma ağacında commitlenecek değişiklik bulunamadı")
	}

	// İndekste zaten silme (`D`) olarak stage edilmiş yollar (`git rm --cached` vb.) bir kerede okunur:
	// binlerce derleme çıktısı temizlendiğinde tek tek `git check-ignore`/`stagePath` çağırmadan anında geçilir.
	stagedDeleted := map[string]bool{}
	if delOut, _, err := runCmd(ctx, repoPath, "git", "diff", "--cached", "--name-only", "--diff-filter=D"); err == nil {
		for _, line := range strings.Split(delOut, "\n") {
			p := normalizeRelRepoPath(line)
			if p != "" && p != "." {
				stagedDeleted[p] = true
			}
		}
	}

	var safeFiles []string
	var keptDeletions int
	for _, rawFile := range candidates {
		norm := normalizeRelRepoPath(rawFile)
		if norm != "" && norm != "." && stagedDeleted[norm] {
			if _, pathErr := SafeRepoPath(repoPath, rawFile); pathErr != nil {
				return nil, fmt.Errorf("GÜVENLİK ENGELİ: %v", pathErr)
			}
			keptDeletions++
			continue
		}

		f, _, deletedTracked, pathErr := ValidateExplicitRepoFilePath(ctx, repoPath, rawFile)
		if pathErr != nil {
			return nil, pathErr
		}

		// 1. Check if git ignores this file (e.g. via .gitignore)
		// git check-ignore returns exit code 0 if the path is ignored.
		if _, _, err := runCmd(ctx, repoPath, "git", "check-ignore", "-q", "--", f); err == nil {
			// Ignored by .gitignore -> NEVER stage!
			if len(requestedFiles) > 0 {
				return nil, fmt.Errorf("GÜVENLİK ENGELİ: '%s' dosyası .gitignore tarafından yoksayılıyor. Asla stage edilemez!", f)
			}
			continue
		}

		// 2. Secret filename pattern check
		if isSecret, pat := IsSecretPath(f, cfg.SecretPatterns); isSecret {
			return nil, fmt.Errorf("GÜVENLİK ENGELİ: Gizli/korumalı dosya tespit edildi: '%s' (eşleşen kural: %s). Commit durduruldu!", f, pat)
		}

		// 3. Secret content check (for existing files on disk)
		if !deletedTracked {
			hasSecret, pat, scanErr := CheckFileContentForSecretsStrict(repoPath, f, cfg.ContentPatterns)
			if scanErr != nil {
				return nil, fmt.Errorf("GÜVENLİK ENGELİ: '%s' dosyası taranamadı (%v). Commit durduruldu!", f, scanErr)
			}
			if hasSecret {
				return nil, fmt.Errorf("GÜVENLİK ENGELİ: '%s' dosyası içinde özel anahtar veya token (%s) tespit edildi. Commit engellendi!", f, pat)
			}
		}

		safeFiles = append(safeFiles, f)
	}

	if len(safeFiles) == 0 && keptDeletions == 0 {
		return nil, fmt.Errorf("GÜVENLİK ENGELİ: Belirtilen dosyaların tümü .gitignore veya güvenlik kuralları tarafından filtrelendi")
	}

	// 4. Stage each safe file explicitly using "git add -- <file>"
	for _, sf := range safeFiles {
		if err := stagePath(ctx, repoPath, sf); err != nil {
			return nil, err
		}
	}

	return safeFiles, nil
}

// stagePath: tek bir yolu stage eder; SİLİNMİŞ dosyaları da. `git add -- <yol>` çalışma ağacında olmayan bir yol için
// ("pathspec did not match") hata verir; silinmiş izlenen dosya `git add -A -- <yol>` ile, `git rm` ile zaten stage
// edilmiş silme ise hiçbir şey yapmadan geçerli sayılır.
func stagePath(ctx context.Context, repoPath, f string) error {
	// `git rm --cached` ile silme zaten indekste stage edildiyse (dosya diskte duruyor olsa bile)
	// tekrar `git add` çağırmak hem .gitignore'a takılır hem de cached silmeyi bozar: olduğu gibi bırak.
	if out, _, err := runCmd(ctx, repoPath, "git", "diff", "--cached", "--name-only", "--diff-filter=D", "--", f); err == nil && strings.TrimSpace(out) != "" {
		return nil
	}
	if _, err := os.Lstat(filepath.Join(repoPath, filepath.FromSlash(f))); err == nil {
		if out, _, err := runCmd(ctx, repoPath, "git", "add", "--", f); err != nil {
			// Dosya zaten izleniyor (tracked) ama üst dizini/kendisi .gitignore içindeyse `git add -- <yol>`
			// reddeder; yalnızca izlenen dosyalar için `git add -u -- <yol>` güvenlidir (izlenmeyenler asla zorlanmaz).
			if _, _, trackedErr := runCmd(ctx, repoPath, "git", "ls-files", "--error-unmatch", "--", f); trackedErr == nil {
				if out2, _, err2 := runCmd(ctx, repoPath, "git", "add", "-u", "--", f); err2 == nil {
					return nil
				} else {
					out = out2
				}
			}
			return fmt.Errorf("'%s' dosyası stage edilemedi: %s", f, strings.TrimSpace(out))
		}
		return nil
	}
	// Çalışma ağacında yok: izlenen bir dosyanın silinmesi mi?
	if _, _, err := runCmd(ctx, repoPath, "git", "ls-files", "--error-unmatch", "--", f); err == nil {
		if out, _, err := runCmd(ctx, repoPath, "git", "add", "-A", "--", f); err != nil {
			return fmt.Errorf("'%s' dosyasının silinmesi stage edilemedi: %s", f, strings.TrimSpace(out))
		}
		return nil
	}
	return fmt.Errorf("'%s' dosyası çalışma ağacında yok ve git tarafından izlenmiyor; commit'e eklenemez", f)
}

var (
	reDiffSummary = regexp.MustCompile(`(\d+)\s+files?\s+changed(?:,\s+(\d+)\s+insertions?\(\+\))?(?:,\s+(\d+)\s+deletions?\(-\))?`)
)

// ParseDiffStat converts git diff --stat text into a structured DiffStat.
func ParseDiffStat(rawStat string) model.DiffStat {
	res := model.DiffStat{
		Stat: strings.TrimSpace(rawStat),
	}
	lines := strings.Split(res.Stat, "\n")
	if len(lines) == 0 || res.Stat == "" {
		return res
	}

	lastLine := strings.TrimSpace(lines[len(lines)-1])
	if m := reDiffSummary.FindStringSubmatch(lastLine); len(m) > 1 {
		if v, err := strconv.Atoi(m[1]); err == nil {
			res.FilesChanged = v
		}
		if len(m) > 2 && m[2] != "" {
			if v, err := strconv.Atoi(m[2]); err == nil {
				res.Insertions = v
			}
		}
		if len(m) > 3 && m[3] != "" {
			if v, err := strconv.Atoi(m[3]); err == nil {
				res.Deletions = v
			}
		}
	} else {
		// Fallback: estimate from lines
		fileCount := 0
		for _, l := range lines {
			if strings.Contains(l, "|") {
				fileCount++
			}
		}
		res.FilesChanged = fileCount
	}

	res.TotalLines = res.Insertions + res.Deletions
	if res.FilesChanged > 10 || res.TotalLines >= 1000 {
		res.IsLargeDiff = true
	}
	return res
}
