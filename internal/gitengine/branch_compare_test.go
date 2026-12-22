package gitengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCompareFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
}

func openCompareRepo(t *testing.T, dir string) *Manager {
	t.Helper()
	mgr := NewManager(dir)
	if _, err := mgr.SwitchRepo("live-custom"); err != nil {
		t.Fatal(err)
	}
	return mgr
}

// beta'da olup main'de olmayan commit ve dosya doğru sayılır; main'de olup beta'da olmayan da ayrıca görünür.
func TestCompareBranchesLiveShowsCommitsAndContentDiff(t *testing.T) {
	dir, run := newGitHubLikeRepo(t)
	run("checkout", "-b", "beta")
	writeCompareFile(t, dir, "yeni.txt", "a\nb\nc\n")
	run("add", "-A")
	run("commit", "-m", "feat: beta yeniligi")
	run("push", "-u", "origin", "beta")
	run("checkout", "main")
	writeCompareFile(t, dir, "ana.txt", "x\n")
	run("add", "-A")
	run("commit", "-m", "fix: main duzeltmesi")
	run("push", "origin", "main")

	mgr := openCompareRepo(t, dir)
	// base=main, head=beta → Ahead = beta'ya özgü, Behind = main'e özgü.
	c, err := mgr.CompareBranches("main", "beta")
	if err != nil {
		t.Fatal(err)
	}
	if c.Mode != "live" || c.Ahead != 1 || c.Behind != 1 {
		t.Fatalf("ahead/behind 1/1 beklenirdi: %+v", c)
	}
	if len(c.AheadCommits) != 1 || !strings.Contains(c.AheadCommits[0].Subject, "beta yeniligi") {
		t.Fatalf("beta'ya özgü commit beklenirdi: %+v", c.AheadCommits)
	}
	if len(c.BehindCommits) != 1 || !strings.Contains(c.BehindCommits[0].Subject, "main duzeltmesi") {
		t.Fatalf("main'e özgü commit beklenirdi: %+v", c.BehindCommits)
	}
	got := map[string]string{}
	for _, f := range c.Files {
		got[f.Path] = f.Status
	}
	// İçerik farkı base→head: yeni.txt eklenir (A), ana.txt silinir (D).
	if got["yeni.txt"] != "A" || got["ana.txt"] != "D" || len(c.Files) != 2 {
		t.Fatalf("dosya durumları yanlış: %+v", c.Files)
	}
	if c.Additions != 3 || c.Deletions != 1 || c.Identical {
		t.Fatalf("satır sayıları yanlış: %+v", c)
	}
}

// Karşılıklı birleştirme commit'leri yüzünden commit sayıları farklı ama içerik aynı olabilir: dürüstçe "aynı" denir.
func TestCompareBranchesIdenticalContentDifferentHistory(t *testing.T) {
	dir, run := newGitHubLikeRepo(t)
	run("checkout", "-b", "beta")
	run("commit", "--allow-empty", "-m", "bos commit")
	run("push", "-u", "origin", "beta")
	run("checkout", "main")

	c, err := openCompareRepo(t, dir).CompareBranches("main", "beta")
	if err != nil {
		t.Fatal(err)
	}
	if !c.Identical || c.Ahead != 1 || len(c.Files) != 0 {
		t.Fatalf("içerik aynı, 1 commit önde beklenirdi: %+v", c)
	}
	if len(c.Notes) == 0 {
		t.Fatalf("açıklayıcı not beklenirdi: %+v", c)
	}
}

// Salt okunurluk: karşılaştırma çalışma ağacındaki kirli dosyalara ve HEAD'e dokunmaz.
func TestCompareBranchesNeverTouchesWorkingTree(t *testing.T) {
	dir, run := newGitHubLikeRepo(t)
	addFeatureBranch(t, dir, run, "feat/x")
	run("push", "-u", "origin", "feat/x")
	writeCompareFile(t, dir, "kirli.txt", "dokunma")
	mgr := openCompareRepo(t, dir)
	headBefore, _ := revParse(context.Background(), dir, "HEAD")
	if _, err := mgr.CompareBranches("main", "feat/x"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "kirli.txt")); string(b) != "dokunma" {
		t.Fatal("kirli dosya değişti")
	}
	if after, _ := revParse(context.Background(), dir, "HEAD"); after != headBefore {
		t.Fatal("HEAD değişti")
	}
}

func TestCompareBranchesRejectsBadAndMissingBranches(t *testing.T) {
	dir, _ := newGitHubLikeRepo(t)
	mgr := openCompareRepo(t, dir)
	for _, bad := range [][2]string{{"main", "--upload-pack=x"}, {"", "main"}, {"main", "yok/boyle-dal"}} {
		if _, err := mgr.CompareBranches(bad[0], bad[1]); err == nil {
			t.Fatalf("hata beklenirdi: %v", bad)
		}
	}
}

func TestParseNumstatHandlesBinaryAndEmpty(t *testing.T) {
	files, a, d := parseNumstat("3\t1\ta.go\n-\t-\timg.png\n")
	if len(files) != 2 || a != 3 || d != 1 || files[1].Additions != 0 {
		t.Fatalf("beklenmeyen: %+v %d %d", files, a, d)
	}
	if files, _, _ := parseNumstat(""); len(files) != 0 {
		t.Fatal("boş çıktı dosya üretmemeli")
	}
}

func TestCompareBranchesSimulation(t *testing.T) {
	mgr := NewManager("")
	snap, _ := mgr.Snapshot()
	var name string
	for _, b := range snap.Branches {
		if b.State == "open" && b.AheadMain > 0 && len(b.ChangedFiles) > 0 {
			name = b.Name
			break
		}
	}
	if name == "" {
		t.Skip("simülasyonda uygun dal yok")
	}
	c, err := mgr.CompareBranches(snap.Repo.DefaultBranch, name)
	if err != nil || c.Mode != "simulation" || c.Ahead == 0 || len(c.Files) == 0 {
		t.Fatalf("simülasyon karşılaştırması: %+v %v", c, err)
	}
	if _, err := mgr.CompareBranches(name, name); err == nil {
		t.Fatal("ana dal içermeyen çift simülasyonda reddedilmeli")
	}
}
