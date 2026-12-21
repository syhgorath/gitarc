package gitengine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gitarc/internal/model"
)

// Release kanalları: her ortam rayı (main, beta, staging, ...) bir kanaldır.
//   - Kararlı kanal (uzaktaki varsayılan dal, genelde main) düz sürüm üretir: v1.2.3
//   - Diğer kanallar, kanal adıyla ön-sürüm üretir: v1.2.3-beta.1, v1.2.3-staging.2
//
// Sürüm, bulunduğun dala/omurgaya değil SEÇİLEN kanalın uzaktaki ucuna (origin/<kanal>) kesilir;
// çalışma klasörüne, HEAD'e ve kirli dosyalara dokunulmaz.

// reChannelTag, etiketi çekirdek sürüm + isteğe bağlı ön-sürüm olarak ayrıştırır.
var reChannelTag = reReleaseSemVerCapture

type semverTag struct {
	maj, min, pat int
	pre           string
	raw           string
}

func parseSemverTag(tag string) (semverTag, bool) {
	m := reChannelTag.FindStringSubmatch(strings.TrimSpace(tag))
	if len(m) < 5 {
		return semverTag{}, false
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	pat, _ := strconv.Atoi(m[3])
	return semverTag{maj: maj, min: min, pat: pat, pre: m[4], raw: m[0]}, true
}

func (a semverTag) core() string { return fmt.Sprintf("v%d.%d.%d", a.maj, a.min, a.pat) }

func coreLess(a, b semverTag) bool {
	if a.maj != b.maj {
		return a.maj < b.maj
	}
	if a.min != b.min {
		return a.min < b.min
	}
	return a.pat < b.pat
}

// channelSuffix kanal adını geçerli bir SemVer ön-sürüm tanımlayıcısına çevirir ([0-9A-Za-z-]).
func channelSuffix(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		s = "pre"
	}
	return s
}

// latestStableTag, ön-sürüm olmayan en yüksek sürüm etiketini döndürür ("" = yok).
func latestStableTag(tags []string) string {
	var best semverTag
	found := false
	for _, t := range tags {
		v, ok := parseSemverTag(t)
		if !ok || v.pre != "" {
			continue
		}
		if !found || coreLess(best, v) {
			best, found = v, true
		}
	}
	if !found {
		return ""
	}
	return best.raw
}

// nextChannelN, çekirdek sürüm `base` için kanalın bir sonraki ön-sürüm numarasını verir (v1.2.3-beta.N → N+1).
func nextChannelN(tags []string, base, suffix string) int {
	max := 0
	for _, t := range tags {
		v, ok := parseSemverTag(t)
		if !ok || v.core() != base {
			continue
		}
		rest, has := strings.CutPrefix(v.pre, suffix+".")
		if !has {
			continue
		}
		if n, err := strconv.Atoi(rest); err == nil && n > max {
			max = n
		}
	}
	return max + 1
}

// highestChannelBase, bu kanalın mevcut ön-sürüm etiketlerindeki en yüksek çekirdek sürümü verir.
func highestChannelBase(tags []string, suffix string) (semverTag, bool) {
	var best semverTag
	found := false
	for _, t := range tags {
		v, ok := parseSemverTag(t)
		if !ok || !strings.HasPrefix(v.pre, suffix+".") {
			continue
		}
		if !found || coreLess(best, v) {
			best, found = v, true
		}
	}
	return best, found
}

// channelBumps kanal için patch/minor/major önerilerini üretir.
// Kararlı kanal: son kararlı etiketten düz sürümler. Ön-sürüm kanalı: aynı sürümler + "-<kanal>.N";
// kanalın zaten daha yüksek bir sürüme ön-sürümü varsa (v0.11.0-beta.1) öneri onun altına düşmez.
func channelBumps(tags []string, suffix string, stable bool) (patch, minor, major string) {
	patch, minor, major = bumpSemVer(latestStableTag(tags))
	if stable {
		return patch, minor, major
	}
	if hi, ok := highestChannelBase(tags, suffix); ok {
		if pv, ok2 := parseSemverTag(patch); ok2 && coreLess(pv, hi) {
			patch = hi.core()
		}
	}
	with := func(base string) string {
		return fmt.Sprintf("%s-%s.%d", base, suffix, nextChannelN(tags, base, suffix))
	}
	return with(patch), with(minor), with(major)
}

func listReleaseTags(ctx context.Context, repoPath string) []string {
	out, _, err := runCmd(ctx, repoPath, "git", "tag", "--list", "v*")
	if err != nil {
		return nil
	}
	var tags []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			tags = append(tags, l)
		}
	}
	return tags
}

// channelTip, kanalın ucunu verir: önce uzaktaki izleme dalı (origin/<kanal>), yoksa yerel dal.
func channelTip(ctx context.Context, repoPath, remote, name string) (sha string, fromRemote bool, ok bool) {
	if remote != "" {
		if out, _, err := runCmd(ctx, repoPath, "git", "rev-parse", "--verify", "--quiet", "refs/remotes/"+remote+"/"+name+"^{commit}"); err == nil {
			if s := strings.TrimSpace(out); s != "" {
				return s, true, true
			}
		}
	}
	if out, _, err := runCmd(ctx, repoPath, "git", "rev-parse", "--verify", "--quiet", "refs/heads/"+name+"^{commit}"); err == nil {
		if s := strings.TrimSpace(out); s != "" {
			return s, false, true
		}
	}
	return "", false, false
}

// stableChannelName: uzaktaki varsayılan dal (origin/HEAD) → main → master → verilen yedek.
func stableChannelName(ctx context.Context, repoPath, remote, fallback string) string {
	if remote != "" {
		if out, _, err := runCmd(ctx, repoPath, "git", "symbolic-ref", "--short", "-q", "refs/remotes/"+remote+"/HEAD"); err == nil {
			name := strings.TrimPrefix(strings.TrimSpace(out), remote+"/")
			if name != "" && name != "HEAD" {
				if _, _, ok := channelTip(ctx, repoPath, remote, name); ok {
					return name
				}
			}
		}
	}
	for _, c := range []string{"main", "master"} {
		if _, _, ok := channelTip(ctx, repoPath, remote, c); ok {
			return c
		}
	}
	return fallback
}

// releaseChannels depodaki release kanallarını döndürür (kararlı kanal ilk). İki kanaldan azsa nil:
// tek dallı depolarda kanal seçicisi gösterilmez, eski (HEAD'den kes) davranış sürer.
func releaseChannels(ctx context.Context, repoPath, remote, fallbackStable string) (channels []model.ReleaseChannel, stable string) {
	stable = stableChannelName(ctx, repoPath, remote, fallbackStable)
	seen := map[string]bool{}
	var cands []string
	collect := func(args ...string) {
		out, _, err := runCmd(ctx, repoPath, "git", args...)
		if err != nil {
			return
		}
		for _, l := range strings.Split(out, "\n") {
			n := strings.TrimSpace(l)
			if remote != "" {
				n = strings.TrimPrefix(n, remote+"/")
			}
			if n == "" || n == "HEAD" || seen[n] {
				continue
			}
			seen[n] = true
			cands = append(cands, n)
		}
	}
	if remote != "" {
		collect("for-each-ref", "--format=%(refname:short)", "refs/remotes/"+remote)
	}
	collect("for-each-ref", "--format=%(refname:short)", "refs/heads")
	var existing []string
	for _, n := range cands {
		if _, _, ok := channelTip(ctx, repoPath, remote, n); ok {
			existing = append(existing, n)
		}
	}
	names := discoverEnvironmentRails(stable, existing)
	if len(names) < 2 {
		return nil, stable
	}
	// Kararlı kanal ilk, kalanlar ray sırasıyla.
	ordered := []string{stable}
	for _, n := range names {
		if n != stable {
			ordered = append(ordered, n)
		}
	}
	for _, n := range ordered {
		sha, _, ok := channelTip(ctx, repoPath, remote, n)
		if !ok {
			continue
		}
		ch := model.ReleaseChannel{Name: n, Stable: n == stable, Tip: shortSHA(sha)}
		if !ch.Stable {
			ch.Suffix = channelSuffix(n)
		}
		channels = append(channels, ch)
	}
	if len(channels) < 2 {
		return nil, stable
	}
	return channels, stable
}

// channelUnpushed: yerel kanal dalında uzakta olmayan commit sayısı (etiket yalnızca uzaktaki uca konur).
func channelUnpushed(ctx context.Context, repoPath, remote, name string) int {
	if remote == "" {
		return 0
	}
	out, _, err := runCmd(ctx, repoPath, "git", "rev-list", "--count", remote+"/"+name+".."+name)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(out))
	return n
}

// scriptInCommit, betiğin kanal ucundaki commit'te var olup olmadığını denetler (kanal modunda betik orada koşar).
func scriptInCommit(ctx context.Context, repoPath, sha, scriptRel string) bool {
	rel := filepath.ToSlash(filepath.Clean(strings.TrimPrefix(strings.TrimSpace(scriptRel), "./")))
	if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
		return false
	}
	_, _, err := runCmd(ctx, repoPath, "git", "cat-file", "-e", sha+":"+rel)
	return err == nil
}

// addChannelWorktree: kanal ucunda (detached) izole bir çalışma klasörü açar; temizleyici ile birlikte döner.
func addChannelWorktree(ctx context.Context, repoPath, sha string) (dir string, cleanup func(), err error) {
	dir, err = os.MkdirTemp("", "gitarc-release-channel-*")
	if err != nil {
		return "", nil, err
	}
	if out, _, werr := runCmd(ctx, repoPath, "git", "worktree", "add", "--detach", dir, sha); werr != nil {
		_ = os.RemoveAll(dir)
		return "", nil, fmt.Errorf("kanal ucu için izole çalışma klasörü açılamadı: %s", strings.TrimSpace(out))
	}
	cleanup = func() {
		_, _, _ = runCmd(context.Background(), repoPath, "git", "worktree", "remove", "--force", dir)
		_ = os.RemoveAll(dir)
	}
	return dir, cleanup, nil
}

// fetchChannelTip: kanalın uzaktaki ucunu tazeler; etiketlenecek uç eski kalmasın. Uzak yoksa (yerel depo) atlanır.
func fetchChannelTip(ctx context.Context, repoPath, remote, name string) error {
	if remote == "" {
		return nil
	}
	if _, _, err := runCmd(ctx, repoPath, "git", "remote", "get-url", remote); err != nil {
		return nil
	}
	if out, _, err := runCmd(ctx, repoPath, "git", "fetch", remote, name); err != nil {
		return fmt.Errorf("%s/%s ucu güncellenemedi; ağı kontrol edin: %s", remote, name, strings.TrimSpace(out))
	}
	return nil
}
