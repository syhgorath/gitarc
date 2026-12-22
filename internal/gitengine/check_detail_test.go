package gitengine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const checkJobsJSON = `{"jobs":[
 {"databaseId":111,"name":"go (ubuntu)","status":"completed","conclusion":"failure","url":"u","steps":[
   {"number":1,"name":"Set up job","status":"completed","conclusion":"success"},
   {"number":2,"name":"test","status":"completed","conclusion":"failure"}]},
 {"databaseId":222,"name":"go (macos)","status":"queued","conclusion":"","url":"u","steps":[]}]}`

// run_view stub'ı hem `--json jobs` hem `--log` çağrısına cevap verir: ayırt etmek için hook kullanılır.
func setCheckStub(t *testing.T, s *ghStub) {
	t.Helper()
	hook := "#!/bin/sh\ncase \"$*\" in\n*--json*) cat <<'EOF1'\n" + checkJobsJSON + "\nEOF1\n;;\n*--log*) printf 'go (ubuntu)\\ttest\\t2026-12-22T08:30:57.123Z --- FAIL: TestX\\ngo (ubuntu)\\ttest\\t2026-12-22T08:30:58.000Z FAIL\\n';;\nesac\n"
	if err := os.WriteFile(filepath.Join(s.dir, "run_view.hook"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCheckDetailsLiveShowsStepsAndCleanLogForFinishedJob(t *testing.T) {
	stub := newGHStub(t)
	setCheckStub(t, stub)
	dir, _ := newGitHubLikeRepo(t)
	mgr := openCompareLike(t, dir)
	d, err := mgr.CheckDetails("https://github.com/acme/demo/actions/runs/999/job/111")
	if err != nil {
		t.Fatal(err)
	}
	if d.Mode != "live" || d.Name != "go (ubuntu)" || d.Conclusion != "FAILURE" || len(d.Steps) != 2 || d.Steps[1].Conclusion != "FAILURE" {
		t.Fatalf("adımlar/sonuç yanlış: %+v", d)
	}
	if !strings.Contains(d.Log, "test: --- FAIL: TestX") || strings.Contains(d.Log, "2026-12-22T") {
		t.Fatalf("günlük 'adım: metin' biçiminde ve zaman damgasız olmalı: %q", d.Log)
	}
	if !stub.called("run view 999 --json jobs") || !stub.called("run view 999 --job 111 --log") {
		t.Fatalf("beklenen gh çağrıları yok: %v", stub.calls())
	}
}

func TestCheckDetailsLiveQueuedJobHasNoLogAndSaysSo(t *testing.T) {
	stub := newGHStub(t)
	setCheckStub(t, stub)
	dir, _ := newGitHubLikeRepo(t)
	d, err := openCompareLike(t, dir).CheckDetails("https://github.com/acme/demo/actions/runs/999/job/222")
	if err != nil {
		t.Fatal(err)
	}
	if d.Status != "QUEUED" || d.Log != "" || len(d.Notes) == 0 {
		t.Fatalf("bekleyen işte günlük uydurulmamalı, not düşülmeli: %+v", d)
	}
	if stub.called("--log") {
		t.Fatalf("bitmemiş iş için günlük istenmemeli: %v", stub.calls())
	}
}

// URL'nin kendisi hiçbir yere gitmez ve kabuğa/gh'ye verilmez: yalnızca sayısal kimlikler kullanılır.
func TestCheckDetailsOnlyUsesNumericIDsAndRefusesNonActionsLinks(t *testing.T) {
	stub := newGHStub(t)
	setCheckStub(t, stub)
	dir, _ := newGitHubLikeRepo(t)
	mgr := openCompareLike(t, dir)
	for _, bad := range []string{"", "https://github.com", "https://example.com/check/5"} {
		if _, err := mgr.CheckDetails(bad); err == nil {
			t.Fatalf("hata beklenirdi: %q", bad)
		}
	}
	if stub.called("run view") {
		t.Fatalf("geçersiz bağlantıda `gh run view` çağrılmamalı: %v", stub.calls())
	}
	if _, err := mgr.CheckDetails("https://github.com/o/r/actions/runs/12; rm -rf / #/job/34"); err != nil {
		t.Fatal(err)
	}
	for _, c := range stub.calls() {
		if strings.HasPrefix(c, "run view") && (strings.Contains(c, "rm") || strings.Contains(c, ";")) {
			t.Fatalf("URL metni gh'ye geçmemeli: %q", c)
		}
	}
}

func TestTailCheckLogKeepsTheEndAndMarksTruncation(t *testing.T) {
	var b strings.Builder
	for i := 0; i < checkLogMaxLines+50; i++ {
		fmt.Fprintf(&b, "job\tstep\t2026-12-22T08:30:57.1Z satir %d\n", i)
	}
	out, trunc := tailCheckLog(b.String())
	if !trunc || !strings.Contains(out, fmt.Sprintf("satir %d", checkLogMaxLines+49)) || strings.Contains(out, "satir 0\n") {
		t.Fatalf("sonu tutulmalı, başı kırpılmalı: trunc=%v", trunc)
	}
	if short, tr := tailCheckLog("a\tb\t2026-01-01T00:00:00Z merhaba"); tr || short != "b: merhaba" {
		t.Fatalf("kısa günlük bozulmamalı: %q %v", short, tr)
	}
}

func TestCheckDetailsSimulationNeverInventsLog(t *testing.T) {
	d, err := NewManager("").CheckDetails("https://github.com/o/r/actions/runs/5/job/6")
	if err != nil || d.Mode != "simulation" || d.Log != "" || len(d.Notes) == 0 {
		t.Fatalf("simülasyonda günlük uydurulmamalı: %+v %v", d, err)
	}
}

func openCompareLike(t *testing.T, dir string) *Manager {
	t.Helper()
	mgr := NewManager(dir)
	if _, err := mgr.SwitchRepo("live-custom"); err != nil {
		t.Fatal(err)
	}
	return mgr
}
