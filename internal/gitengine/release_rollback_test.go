package gitengine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// rollbackWorld: v9.9.9 etiketi yerelde+uzakta, GitHub'da TASLAK sürüm ve süren bir Actions koşusu. `gh run cancel` koşuyu bitirir.
type rollbackWorld struct {
	t    *testing.T
	dir  string
	run  func(args ...string)
	stub *ghStub
	mgr  *Manager
}

func newRollbackWorld(t *testing.T, draft bool) *rollbackWorld {
	t.Helper()
	isoHome(t)
	stub := newGHStub(t)
	dir, run := newGitHubLikeRepo(t)
	run("tag", "-a", "v9.9.9", "-m", "Release v9.9.9")
	run("push", "origin", "refs/tags/v9.9.9")
	w := &rollbackWorld{t: t, dir: dir, run: run, stub: stub}
	w.hook("release_view", "#!/bin/sh\necho '{\"isDraft\":"+boolStr(draft)+",\"isPrerelease\":false,\"tagName\":\"v9.9.9\"}'\n")
	w.hook("run_cancel", "#!/bin/sh\ntouch \"$GH_STUB_DIR/cancelled\"\n")
	w.hook("run_list", "#!/bin/sh\nif [ -f \"$GH_STUB_DIR/cancelled\" ]; then echo '[]'; else echo '[{\"databaseId\":777,\"workflowName\":\"Desktop Packages\",\"status\":\"in_progress\",\"headBranch\":\"v9.9.9\"},{\"databaseId\":778,\"workflowName\":\"CI\",\"status\":\"in_progress\",\"headBranch\":\"beta\"}]'; fi\n")
	w.mgr = switchLive(t, dir)
	return w
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func (w *rollbackWorld) hook(key, body string) {
	w.t.Helper()
	body = strings.ReplaceAll(body, "\n", "\n")
	if err := os.WriteFile(filepath.Join(w.stub.dir, key+".hook"), []byte(body), 0o755); err != nil {
		w.t.Fatal(err)
	}
}

func (w *rollbackWorld) remoteHasTag() bool {
	out, _, _ := runCmd(context.Background(), w.dir, "git", "ls-remote", "--tags", "origin", "refs/tags/v9.9.9")
	return strings.TrimSpace(out) != ""
}

func (w *rollbackWorld) localHasTag() bool {
	_, err := revParse(context.Background(), w.dir, "refs/tags/v9.9.9")
	return err == nil
}

// Taslak sürüm + etiket + süren koşu: planı gösterir, onayla uygulanınca koşu ÖNCE durdurulur, sonra taslak ve etiketler silinir.
func TestReleaseRollbackStopsRunsThenDeletesDraftAndTags(t *testing.T) {
	rollbackPollEvery = 50 * time.Millisecond
	w := newRollbackWorld(t, true)
	plan, err := w.mgr.ReleaseRollbackPlan("v9.9.9")
	if err != nil || !plan.Ready || !plan.Draft || !plan.LocalTag || !plan.RemoteTag || len(plan.Runs) != 1 || plan.Runs[0].ID != "777" {
		t.Fatalf("plan beklenenden farklı (yalnızca bu etikete bağlı koşu): %+v %v", plan, err)
	}
	if len(plan.Actions) < 4 || plan.Fingerprint == "" {
		t.Fatalf("eylemler ve parmak izi beklenirdi: %+v", plan)
	}
	if _, err := w.mgr.ReleaseRollback("v9.9.9", "yanlis"); err == nil || !w.remoteHasTag() || !w.localHasTag() {
		t.Fatalf("yanlış parmak izi hiçbir şeyi silmemeli: %v", err)
	}
	res, err := w.mgr.ReleaseRollback("v9.9.9", plan.Fingerprint)
	if err != nil || !res.OK {
		t.Fatalf("geri alma: %+v %v", res, err)
	}
	if w.remoteHasTag() || w.localHasTag() {
		t.Fatal("uzak ve yerel etiket silinmeli")
	}
	calls := w.stub.calls()
	idx := func(sub string) int {
		for i, c := range calls {
			if strings.Contains(c, sub) {
				return i
			}
		}
		return -1
	}
	cancelAt, deleteAt := idx("run cancel 777"), idx("release delete v9.9.9 --yes")
	if cancelAt < 0 || deleteAt < 0 || cancelAt > deleteAt {
		t.Fatalf("koşu ÖNCE durdurulmalı, sonra taslak silinmeli: %v", calls)
	}
	if idx("run cancel 778") >= 0 {
		t.Fatal("başka etikete/dala ait koşu durdurulmamalı")
	}
	if idx("--cleanup-tag") >= 0 || idx("--admin") >= 0 {
		t.Fatalf("beklenmeyen bayrak: %v", calls)
	}
}

// YAYINLANMIŞ sürüm asla silinmez: plan engel döner, uygulama reddeder, hiçbir şey değişmez.
func TestReleaseRollbackNeverDeletesAPublishedRelease(t *testing.T) {
	w := newRollbackWorld(t, false)
	plan, err := w.mgr.ReleaseRollbackPlan("v9.9.9")
	if err != nil || plan.Ready || len(plan.Blockers) == 0 || !strings.Contains(plan.Blockers[0], "YAYINLANMIŞ") {
		t.Fatalf("yayınlanmış sürüm için engel beklenirdi: %+v %v", plan, err)
	}
	if _, err := w.mgr.ReleaseRollback("v9.9.9", plan.Fingerprint); err == nil {
		t.Fatal("yayınlanmış sürüm geri alınmamalı")
	}
	if !w.remoteHasTag() || !w.localHasTag() || w.stub.called("release delete") || w.stub.called("run cancel") {
		t.Fatalf("hiçbir şey değişmemeli: %v", w.stub.calls())
	}
}

// Koşu durmadıysa (yayına alma adımı taslağı yayımlayabilir) HİÇBİR ŞEY silinmez.
func TestReleaseRollbackDeletesNothingWhileRunsKeepRunning(t *testing.T) {
	rollbackPollEvery, rollbackStopWait = 20*time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() { rollbackPollEvery, rollbackStopWait = 2*time.Second, 45*time.Second })
	w := newRollbackWorld(t, true)
	w.hook("run_cancel", "#!/bin/sh\nexit 0\n") // iptal isteği kabul edilir ama koşu durmaz
	plan, _ := w.mgr.ReleaseRollbackPlan("v9.9.9")
	if _, err := w.mgr.ReleaseRollback("v9.9.9", plan.Fingerprint); err == nil || !strings.Contains(err.Error(), "durmadı") {
		t.Fatalf("koşu durmadıysa hata beklenirdi: %v", err)
	}
	if !w.remoteHasTag() || !w.localHasTag() || w.stub.called("release delete") {
		t.Fatalf("koşu sürerken taslak/etiket silinmemeli: %v", w.stub.calls())
	}
}

// Taslağı olmayan etiket: yalnızca en yeni sürüm etiketi silinebilir; eski bir etiket korunur.
func TestReleaseRollbackOnlyTouchesNewestTagWithoutRelease(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, run := newGitHubLikeRepo(t)
	run("tag", "-a", "v1.0.0", "-m", "x")
	run("tag", "-a", "v1.1.0", "-m", "x")
	run("push", "origin", "--tags")
	mgr := switchLive(t, dir)
	if p, _ := mgr.ReleaseRollbackPlan("v1.0.0"); p.Ready {
		t.Fatalf("eski etiket korunmalı: %+v", p)
	}
	if p, _ := mgr.ReleaseRollbackPlan("v1.1.0"); !p.Ready {
		t.Fatalf("en yeni etiket geri alınabilmeli: %+v", p)
	}
	if p, _ := mgr.ReleaseRollbackPlan("v7.7.7"); p.Ready || len(p.Blockers) == 0 {
		t.Fatalf("var olmayan sürüm için silinecek bir şey yok: %+v", p)
	}
}

func TestReleaseRollbackRejectsBadVersionStrings(t *testing.T) {
	mgr := NewManager("")
	for _, v := range []string{"", "v1.2", "--help", "v1.2.3; rm -rf /", "main", "../v1.0.0"} {
		if _, err := mgr.ReleaseRollbackPlan(v); err == nil {
			t.Fatalf("geçersiz sürüm reddedilmeli: %q", v)
		}
	}
}

// Aynı projede ikinci release başlatılamaz (modalı kapatıp açınca düğmeye tekrar basılabiliyordu); bitince yeniden mümkün.
func TestReleaseApplyRefusesASecondConcurrentRelease(t *testing.T) {
	mgr := NewManager("")
	if err := mgr.tryBeginReleaseProgress("v1.0.0", "tag_release", false); err != nil {
		t.Fatal(err)
	}
	if err := mgr.tryBeginReleaseProgress("v1.0.1", "tag_release", false); err == nil || !strings.Contains(err.Error(), "zaten çalışıyor") {
		t.Fatalf("ikinci eşzamanlı release reddedilmeli: %v", err)
	}
	canceled := false
	mgr.setReleaseCancel(func() { canceled = true })
	if v, was := mgr.cancelRunningRelease(); !was || v != "v1.0.0" || !canceled {
		t.Fatalf("çalışan release iptal edilebilmeli: %q %v %v", v, was, canceled)
	}
	mgr.finishReleaseProgress(nil)
	if err := mgr.tryBeginReleaseProgress("v1.0.1", "tag_release", false); err != nil {
		t.Fatalf("bitince yeniden başlatılabilmeli: %v", err)
	}
	mgr.finishReleaseProgress(nil)
}
