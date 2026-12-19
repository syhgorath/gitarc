package gitengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gitarc/internal/model"
)

// TestRecursiveConflictStudioVirtualBaseLive: feat/a ve feat/b ikisi de main ile tek başına temizken,
// kuyrukta feat/a'dan sonra feat/b file1.txt üzerinde çakışır. Sanal birleşik taban (main + feat/a)
// üzerinden inceleme ve izole worktree çözümü çalışma ağacına dokunmadan uygulanır ve sonrasında
// QueuePlan([feat/a, feat/b, feat/c]) tümüyle temiz (stopsAt == 0) olur.
func TestRecursiveConflictStudioVirtualBaseLive(t *testing.T) {
	dir := queueRepo(t)
	// Zero-touch doğrulaması: çalışma ağacında kaydedilmemiş dosya bırak.
	dirtyPath := filepath.Join(dir, "dirty-untracked.tmp")
	if err := os.WriteFile(dirtyPath, []byte("dokunma\n"), 0644); err != nil {
		t.Fatal(err)
	}

	mgr := switchLive(t, dir)

	// Başlangıçta feat/b tek başına main ile çakışmaz, ama [feat/a, feat/b] sırasında çakışır.
	before, err := mgr.QueuePlan([]string{"feat/a", "feat/b", "feat/c"})
	if err != nil {
		t.Fatal(err)
	}
	if before.StopsAt != 2 {
		t.Fatalf("başlangıçta kuyruk 2. sırada durmalı: %+v", before)
	}

	// Sanal taban (main + feat/a) üzerinden çakışma incelemesi.
	payload, err := mgr.InspectConflictStudioWithPriors("feat/b", []string{"feat/a"})
	if err != nil {
		t.Fatalf("InspectConflictStudioWithPriors hatası: %v", err)
	}
	if !strings.Contains(payload.BaseRef, "feat/a") {
		t.Fatalf("BaseRef önceki dalı göstermeli: %q", payload.BaseRef)
	}
	if len(payload.Files) != 1 || payload.Files[0].Path != "file1.txt" {
		t.Fatalf("beklenen çakışan dosya file1.txt: %+v", payload.Files)
	}
	if !strings.Contains(payload.Files[0].ConflictHunks, "A") || !strings.Contains(payload.Files[0].ConflictHunks, "B") {
		t.Fatalf("3-yollu blok hem A hem B içeriğini göstermeli:\n%s", payload.Files[0].ConflictHunks)
	}

	// İzole worktree içinde union ile çöz.
	if _, err := mgr.ResolveBranchConflictFilesWithPriors("feat/b", "union", nil, nil, false, []string{"feat/a"}); err != nil {
		t.Fatalf("ResolveBranchConflictFilesWithPriors hatası: %v", err)
	}

	// Zero-touch: çalışma ağacındaki kirli dosya aynen durmalı.
	gotDirty, err := os.ReadFile(dirtyPath)
	if err != nil || string(gotDirty) != "dokunma\n" {
		t.Fatalf("çalışma ağacındaki kirli dosya bozuldu: err=%v body=%q", err, string(gotDirty))
	}

	// Çözüm sonrası kuyruk planı tamamen temiz olmalı.
	after, err := mgr.QueuePlan([]string{"feat/a", "feat/b", "feat/c"})
	if err != nil {
		t.Fatal(err)
	}
	if after.StopsAt != 0 || after.Mergeable != 3 {
		t.Fatalf("çözüm sonrası kuyruk tamamen temiz olmalı: stopsAt=%d mergeable=%d items=%+v", after.StopsAt, after.Mergeable, after.Items)
	}
}

// TestRecursiveConflictStudioSimParity: sunucu simülasyon motoru priorBranchIDs ile ortak dosya
// çakışmasını inceler, çözer ve sonraki QueuePlan'da bu çifti temiz gösterir.
func TestRecursiveConflictStudioSimParity(t *testing.T) {
	isoHome(t)
	mgr := NewManager("")

	mgr.mu.Lock()
	mgr.simRepo.branches = append(mgr.simRepo.branches,
		simQueueBranch("sim-qa", "feat/qa", 901, []string{"shared.go"}),
		simQueueBranch("sim-qb", "feat/qb", 902, []string{"shared.go"}),
	)
	mgr.mu.Unlock()

	p1, err := mgr.QueuePlan([]string{"sim-qa", "sim-qb"})
	if err != nil {
		t.Fatal(err)
	}
	if p1.StopsAt != 2 {
		t.Fatalf("başlangıçta sim-qb 2. sırada çakışmalı: %+v", p1)
	}

	inspect, err := mgr.InspectConflictStudioWithPriors("sim-qb", []string{"sim-qa"})
	if err != nil {
		t.Fatalf("sim InspectConflictStudioWithPriors hatası: %v", err)
	}
	if !strings.Contains(inspect.BaseRef, "#901") || len(inspect.Files) != 1 || inspect.Files[0].Path != "shared.go" {
		t.Fatalf("beklenen simülasyon sanal tabanı/dosyası yok: %+v", inspect)
	}

	if _, err := mgr.ResolveBranchConflictFilesWithPriors("sim-qb", "ours", nil, nil, false, []string{"sim-qa"}); err != nil {
		t.Fatalf("sim ResolveBranchConflictFilesWithPriors hatası: %v", err)
	}

	p2, err := mgr.QueuePlan([]string{"sim-qa", "sim-qb"})
	if err != nil {
		t.Fatal(err)
	}
	if p2.StopsAt != 0 || p2.Mergeable != 2 {
		t.Fatalf("çözüm sonrası sim kuyruğu temiz olmalı: %+v", p2)
	}
}

func simQueueBranch(id, name string, prNum int, files []string) (b model.BranchArc) {
	b.ID = id
	b.Name = name
	b.State = "open"
	b.ChangedFiles = files
	b.PR = &model.PRStatus{Number: prNum, Title: name}
	return b
}

// TestNonGitHubLocalRemoteQueueStepUpdateAndMerge: yerel bare uzak depoya bağlı (GitHub-dışı) bir depoda
// PR numarası olmadan da kuyruk adımı (güncelle → izole worktree ile birleştir) çalışır ve çalışma ağacına dokunmaz.
func TestNonGitHubLocalRemoteQueueStepUpdateAndMerge(t *testing.T) {
	isoHome(t)
	bareDir := filepath.Join(t.TempDir(), "local-origin.git")
	if out, _, err := runCmd(t.Context(), t.TempDir(), "git", "init", "--bare", "-b", "main", bareDir); err != nil {
		t.Fatalf("bare init: %v %s", err, out)
	}
	dir, run := newTempRepo(t)
	run("remote", "add", "origin", bareDir)
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "base\n")
	run("add", "-A")
	run("commit", "-qm", "init")
	run("push", "-u", "origin", "main")

	run("checkout", "-q", "-b", "feat/local-q")
	write("b.txt", "feature\n")
	run("add", "-A")
	run("commit", "-qm", "feat work")
	run("push", "-u", "origin", "feat/local-q")

	run("checkout", "-q", "main")
	write("c.txt", "main advance\n")
	run("add", "-A")
	run("commit", "-qm", "main advance")
	run("push", "origin", "main")

	// Zero-touch: çalışma ağacında kirli dosya bırak.
	dirtyPath := filepath.Join(dir, "untouched.tmp")
	write("untouched.tmp", "keep me\n")

	mgr := switchLive(t, dir)

	// 1. adım: geride olduğu için update
	p1, err := mgr.QueueStepPlan("feat/local-q")
	if err != nil {
		t.Fatalf("QueueStepPlan(update) hatası: %v", err)
	}
	if p1.Action != "update" || p1.Fingerprint == "" {
		t.Fatalf("beklenen action=update, gelen: %+v", p1)
	}
	if _, err := mgr.QueueStepApply("feat/local-q", p1.Fingerprint); err != nil {
		t.Fatalf("QueueStepApply(update) hatası: %v", err)
	}

	// 2. adım: güncel ve temiz olduğu için yerel izole worktree merge
	p2, err := mgr.QueueStepPlan("feat/local-q")
	if err != nil {
		t.Fatalf("QueueStepPlan(merge) hatası: %v", err)
	}
	if p2.Action != "merge" || p2.Fingerprint == "" {
		t.Fatalf("beklenen action=merge, gelen: %+v", p2)
	}
	if _, err := mgr.QueueStepApply("feat/local-q", p2.Fingerprint); err != nil {
		t.Fatalf("QueueStepApply(merge) hatası: %v", err)
	}

	// Kirli dosya bozulmamış olmalı ve origin/main artık b.txt içermeli.
	if raw, err := os.ReadFile(dirtyPath); err != nil || string(raw) != "keep me\n" {
		t.Fatalf("çalışma ağacı bozuldu: err=%v raw=%q", err, string(raw))
	}
	if out, _, err := runCmd(t.Context(), dir, "git", "show", "origin/main:b.txt"); err != nil || strings.TrimSpace(out) != "feature" {
		t.Fatalf("origin/main birleşen b.txt dosyasını içermeli: err=%v out=%q", err, out)
	}
}

// TestModifyDeleteConflictCapturedAndResolved: modify/delete çakışması ParseMergeTreeOutput tarafından yakalanır
// ve ResolveBranchConflictFilesWithPriors(ours) ile silinen dosya git rm ile temizlenerek çözülür.
func TestModifyDeleteConflictCapturedAndResolved(t *testing.T) {
	raw := "100644 1111111111111111111111111111111111111111 1\tsource/link/index.markdown\n" +
		"100644 2222222222222222222222222222222222222222 3\tsource/link/index.markdown\n" +
		"CONFLICT (modify/delete): source/link/index.markdown deleted in origin/next and modified in HEAD.\n"
	c := ParseMergeTreeOutput(1, raw)
	if c == nil || !c.HasConflict || len(c.Files) != 1 || c.Files[0] != "source/link/index.markdown" {
		t.Fatalf("modify/delete dosyası yakalanmalı: %+v", c)
	}

	isoHome(t)
	dir, run := newTempRepo(t)
	write := func(name, body string) {
		full := filepath.Join(dir, name)
		_ = os.MkdirAll(filepath.Dir(full), 0755)
		if err := os.WriteFile(full, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("source/link/index.markdown", "v1\n")
	run("add", "-A")
	run("commit", "-qm", "base")

	run("checkout", "-q", "-b", "feat/md")
	write("source/link/index.markdown", "v2 from branch\n")
	run("add", "-A")
	run("commit", "-qm", "modify file")

	run("checkout", "-q", "main")
	run("rm", "-q", "source/link/index.markdown")
	run("commit", "-qm", "delete file on main")

	mgr := switchLive(t, dir)
	if _, err := mgr.ResolveBranchConflictFilesWithPriors("feat/md", "ours", nil, nil, false, nil); err != nil {
		t.Fatalf("modify/delete ours çözümü başarısız: %v", err)
	}
	// Çözüm sonrası main ile artık çakışma kalmamalı.
	if out, code, _ := runCmd(t.Context(), dir, "git", "merge-tree", "--write-tree", "main", "feat/md"); code != 0 {
		t.Fatalf("çözüm sonrası çakışma kalmamalı (exit %d): %s", code, out)
	}
}

func TestCurrentIsLongLivedAndQueueRunSkipsAlreadyMerged(t *testing.T) {
	if !IsLongLivedBranch("current", "next") {
		t.Fatal("next aktifken current uzun ömürlü dal sayılmalı")
	}
	if IsLongLivedBranch("current", "current") {
		t.Fatal("varsayılan dalın kendisi longLived sayılmamalı")
	}

	var events []model.QueueRunEvent
	var applied []string
	items := []model.QueueRunItem{
		{Position: 1, BranchID: "b1", Branch: "feat/already-merged"},
		{Position: 2, BranchID: "b2", Branch: "feat/next-clean"},
	}
	out := runQueueLoop(t.Context(), items, queueRunDeps{
		plan: func(id string) (model.QueueStepPlan, error) {
			if id == "b1" {
				return model.QueueStepPlan{Action: "blocked", Branch: "feat/already-merged", Reason: "dal açık değil (birleşmiş ya da silinmiş)"}, nil
			}
			return model.QueueStepPlan{Action: "merge", Branch: "feat/next-clean", Fingerprint: "fp2"}, nil
		},
		apply:    func(id, _ string) error { applied = append(applied, id); return nil },
		head:     func(string) string { return "" },
		now:      func() time.Time { return time.Unix(0, 0) },
		sleep:    func(context.Context, time.Duration) bool { return true },
		emit:     func(e model.QueueRunEvent) { events = append(events, e) },
		progress: func(int, int) {},
	})
	if out.Status != "completed" {
		t.Fatalf("zaten birleşmiş dal atlanıp koşu tamamlanmalı: %+v", out)
	}
	if len(applied) != 1 || applied[0] != "b2" {
		t.Fatalf("yalnızca b2 uygulanmalı: %v", applied)
	}
	if len(events) < 2 || !strings.Contains(events[0].Message, "zaten birleşmiş") {
		t.Fatalf("atlama olayı kaydedilmeli: %+v", events)
	}
}
