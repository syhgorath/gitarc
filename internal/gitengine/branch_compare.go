package gitengine

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gitarc/internal/model"
)

// Dal/ray karşılaştırma (SALT OKUNUR): "beta'da ne var, main'de ne yok?"
// Hiçbir şey yazmaz, ağa çıkmaz (uzak referanslar son `git fetch` anındaki hâliyle okunur), çalışma ağacına/indeksine dokunmaz.
// Okunan ref: uzak dal (origin/<ad>) varsa o (GitHub'daki gerçek), yoksa yerel dal.

const (
	compareTimeout    = 20 * time.Second
	compareMaxCommits = 50
	compareMaxFiles   = 300
)

// CompareBranches: base → head yönünde iki dalı karşılaştırır.
func (m *Manager) CompareBranches(base, head string) (model.BranchCompare, error) {
	base, head = strings.TrimSpace(base), strings.TrimSpace(head)
	if err := validateBranchName(base); err != nil {
		return model.BranchCompare{}, fmt.Errorf("karşılaştırılacak ilk dal geçersiz: %w", err)
	}
	if err := validateBranchName(head); err != nil {
		return model.BranchCompare{}, fmt.Errorf("karşılaştırılacak ikinci dal geçersiz: %w", err)
	}
	if live, ok := m.activeLiveRepo(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), compareTimeout)
		defer cancel()
		return compareBranchesLive(ctx, live.path, base, head)
	}
	if m.NoProject() {
		return model.BranchCompare{}, fmt.Errorf("henüz açık bir proje yok")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return simCompareBranchesLocked(&m.simRepo, base, head)
}

// compareRef: uzak dal varsa onu, yoksa yerel dalı döndürür.
func compareRef(ctx context.Context, repoPath, name string) (ref, sha string, err error) {
	for _, cand := range []string{"refs/remotes/origin/" + name, "refs/heads/" + name} {
		if s, e := revParse(ctx, repoPath, cand); e == nil {
			return strings.TrimPrefix(strings.TrimPrefix(cand, "refs/remotes/"), "refs/heads/"), s, nil
		}
	}
	return "", "", fmt.Errorf("dal bulunamadı: %s (ne yerelde ne uzakta; `git fetch` gerekebilir)", name)
}

func compareBranchesLive(ctx context.Context, repoPath, base, head string) (model.BranchCompare, error) {
	out := model.BranchCompare{Mode: "live", Base: base, Head: head, AheadCommits: []model.CompareCommit{}, BehindCommits: []model.CompareCommit{}, Files: []model.DiffFileSummary{}}
	baseRef, baseSHA, err := compareRef(ctx, repoPath, base)
	if err != nil {
		return out, err
	}
	headRef, headSHA, err := compareRef(ctx, repoPath, head)
	if err != nil {
		return out, err
	}
	out.BaseRef, out.HeadRef = baseRef, headRef
	if !strings.HasPrefix(baseRef, "origin/") || !strings.HasPrefix(headRef, "origin/") {
		out.Notes = append(out.Notes, "Yerelde kalan bir dal okundu; GitHub'daki hâli farklı olabilir.")
	}

	if txt, _, e := runCmd(ctx, repoPath, "git", "rev-list", "--left-right", "--count", baseSHA+"..."+headSHA); e == nil {
		var behind, ahead int
		if n, _ := fmt.Sscanf(strings.TrimSpace(txt), "%d %d", &behind, &ahead); n == 2 {
			out.Behind, out.Ahead = behind, ahead
		}
	}
	out.AheadCommits = compareCommits(ctx, repoPath, baseSHA+".."+headSHA)
	out.BehindCommits = compareCommits(ctx, repoPath, headSHA+".."+baseSHA)
	if out.Ahead > len(out.AheadCommits) || out.Behind > len(out.BehindCommits) {
		out.Truncated = true
	}

	// İçerik farkı: base'in ağacı → head'in ağacı (iki nokta). Yeniden adlandırma tespiti yok: satırlar dosya başına sade kalır.
	txt, code, e := runCmd(ctx, repoPath, "git", "diff", "--numstat", "--no-renames", baseSHA, headSHA)
	if e != nil && code != 0 {
		return out, fmt.Errorf("içerik farkı okunamadı")
	}
	out.Files, out.Additions, out.Deletions = parseNumstat(txt)
	if st, _, e2 := runCmd(ctx, repoPath, "git", "diff", "--name-status", "--no-renames", baseSHA, headSHA); e2 == nil {
		letters := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(st), "\n") {
			if f := strings.SplitN(line, "\t", 2); len(f) == 2 {
				letters[f[1]] = f[0]
			}
		}
		for i := range out.Files {
			out.Files[i].Status = letters[out.Files[i].Path]
		}
	}
	if len(out.Files) > compareMaxFiles {
		out.Files, out.Truncated = out.Files[:compareMaxFiles], true
	}
	out.Identical = baseSHA == headSHA || strings.TrimSpace(txt) == ""
	if out.Identical && (out.Ahead > 0 || out.Behind > 0) {
		out.Notes = append(out.Notes, "İçerik birebir aynı; fark yalnızca commit geçmişinde (örn. karşılıklı birleştirme commit'leri).")
	}
	return out, nil
}

func compareCommits(ctx context.Context, repoPath, rng string) []model.CompareCommit {
	txt, _, err := runCmd(ctx, repoPath, "git", "log", "--max-count="+strconv.Itoa(compareMaxCommits), "--format=%H%x1f%h%x1f%s%x1f%an%x1f%cr", rng)
	list := []model.CompareCommit{}
	if err != nil {
		return list
	}
	for _, line := range strings.Split(strings.TrimSpace(txt), "\n") {
		f := strings.Split(line, "\x1f")
		if len(f) < 5 {
			continue
		}
		list = append(list, model.CompareCommit{SHA: f[0], ShortSHA: f[1], Subject: f[2], Author: f[3], When: f[4]})
	}
	return list
}

// parseNumstat: `git diff --numstat` çıktısını dosya özetlerine çevirir (ikili dosyada "-\t-" → 0/0).
func parseNumstat(txt string) ([]model.DiffFileSummary, int, int) {
	files := []model.DiffFileSummary{}
	adds, dels := 0, 0
	for _, line := range strings.Split(strings.TrimSpace(txt), "\n") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 || f[2] == "" {
			continue
		}
		a, _ := strconv.Atoi(f[0])
		d, _ := strconv.Atoi(f[1])
		files = append(files, model.DiffFileSummary{Path: f[2], Additions: a, Deletions: d})
		adds, dels = adds+a, dels+d
	}
	return files, adds, dels
}

// simCompareBranchesLocked: simülasyonda commit geçmişi yoktur; yalnızca ana dal ↔ dal karşılaştırılır.
func simCompareBranchesLocked(ws *simWorkspace, base, head string) (model.BranchCompare, error) {
	def := ws.repo.DefaultBranch
	out := model.BranchCompare{Mode: "simulation", Base: base, Head: head, AheadCommits: []model.CompareCommit{}, BehindCommits: []model.CompareCommit{}, Files: []model.DiffFileSummary{}}
	if base != def && head != def {
		return out, fmt.Errorf("simülasyon yalnızca ana dal (%s) ile bir dalı karşılaştırır", def)
	}
	other, reverse := head, false
	if head == def {
		other, reverse = base, true
	}
	for _, b := range ws.branches {
		if b.Name != other {
			continue
		}
		out.Ahead, out.Behind = b.AheadMain, b.BehindMain
		if reverse {
			out.Ahead, out.Behind = b.BehindMain, b.AheadMain
		}
		for _, f := range b.ChangedFiles {
			out.Files = append(out.Files, model.DiffFileSummary{Path: f, Status: "M"})
		}
		out.Identical = len(out.Files) == 0 && out.Ahead == 0 && out.Behind == 0
		out.Notes = append(out.Notes, "Simülasyon: commit listesi ve satır sayıları yok.")
		return out, nil
	}
	return out, fmt.Errorf("dal bulunamadı: %s", other)
}
