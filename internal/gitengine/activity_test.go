package gitengine

import (
	"errors"
	"strings"
	"testing"
)

func TestFormatActivityCmdRedactsSecrets(t *testing.T) {
	got := formatActivityCmd("/usr/bin/git", []string{"commit", "-m", "secret commit text", "--author", "alice"})
	if strings.Contains(got, "secret commit text") || !strings.Contains(got, "-m ***") {
		t.Fatalf("expected -m value to be redacted, got %q", got)
	}
	gotGH := formatActivityCmd("gh", []string{"pr", "create", "--title", "My PR", "--body", "Private body", "--token=abc123", "--password", "pw"})
	for _, secret := range []string{"My PR", "Private body", "abc123", "pw"} {
		if strings.Contains(gotGH, secret) {
			t.Fatalf("expected %q to be redacted in %q", secret, gotGH)
		}
	}
	longCmd := formatActivityCmd("git", []string{"log", "--grep", strings.Repeat("a", 150)})
	if !strings.HasSuffix(longCmd, "…") || len([]rune(longCmd)) > maxActivityCmdRunes+1 {
		t.Fatalf("expected long command truncated to %d runes with ellipsis, got len=%d %q", maxActivityCmdRunes+1, len([]rune(longCmd)), longCmd)
	}
}

func TestActivityTrackerLifecycleAndRingCap(t *testing.T) {
	mgr := NewManager("")
	mgr.ResetActivity()

	done := beginActivity("/tmp/sample-repo", "gh", []string{"pr", "list", "--limit", "20"})
	mid := mgr.ActivitySnapshot()
	if len(mid.Active) != 1 || mid.Active[0].Kind != "gh" || mid.Active[0].Repo != "sample-repo" {
		t.Fatalf("expected 1 active gh task for sample-repo, got %+v", mid.Active)
	}
	if mid.Memory.AllocMB <= 0 || mid.Goroutines <= 0 {
		t.Fatalf("expected positive memory and goroutines, got mem=%+v g=%d", mid.Memory, mid.Goroutines)
	}
	done(0, nil)

	after := mgr.ActivitySnapshot()
	if len(after.Active) != 0 {
		t.Fatalf("expected no active tasks after done, got %+v", after.Active)
	}
	if after.Summary.TotalCalls != 1 || after.Summary.GHCalls != 1 {
		t.Fatalf("expected total=1 gh=1, got %+v", after.Summary)
	}

	// Verify ring cap (maxActivityEvents = 150) and newest-first order + error count.
	for i := 0; i < maxActivityEvents+10; i++ {
		d := beginActivity("/tmp/demo", "git", []string{"status"})
		if i == maxActivityEvents+9 {
			d(1, errors.New("boom\nsecond line"))
		} else {
			d(0, nil)
		}
	}
	capped := mgr.ActivitySnapshot()
	if len(capped.Recent) != maxActivityEvents {
		t.Fatalf("expected ring capped at %d, got %d", maxActivityEvents, len(capped.Recent))
	}
	if capped.Recent[0].ExitCode != 1 || strings.Contains(capped.Recent[0].Error, "\n") {
		t.Fatalf("expected newest event to carry single-line error, got %+v", capped.Recent[0])
	}
	if capped.Summary.ErrorCalls != 1 || capped.Summary.GitCalls != int64(maxActivityEvents+10) {
		t.Fatalf("unexpected summary counters: %+v", capped.Summary)
	}

	cleared := mgr.ResetActivity()
	if cleared.Summary.TotalCalls != 0 || len(cleared.Recent) != 0 {
		t.Fatalf("expected cleared activity, got summary=%+v recent=%d", cleared.Summary, len(cleared.Recent))
	}
}
