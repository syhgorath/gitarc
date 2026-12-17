package gitengine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractActionsRunID(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"50149175799", "50149175799"},
		{"https://github.com/syhgorath/gitarc/actions/runs/50149175799", "50149175799"},
		{"https://github.com/syhgorath/gitarc/actions/runs/50149175799/job/154641881415", "50149175799"},
		{"", ""},
		{"not-a-run-id", ""},
		{"50149175799; rm -rf /", ""},
	}
	for _, tc := range cases {
		if got := extractActionsRunID(tc.in); got != tc.want {
			t.Errorf("extractActionsRunID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRerunFailedCILiveCallsGHRunRerunWithRepo(t *testing.T) {
	isoHome(t)
	logFile := filepath.Join(t.TempDir(), "gh.log")
	ghDir := t.TempDir()
	ghScript := filepath.Join(ghDir, "gh")
	if err := os.WriteFile(ghScript, []byte("#!/bin/sh\necho \"$*\" >> \""+logFile+"\"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	dir, _ := newGitHubLikeRepo(t)
	mgr := switchLive(t, dir)

	// Invalid run ID must be rejected before calling gh
	if _, err := mgr.RerunFailedCI("not-a-run", ""); err == nil {
		t.Fatal("invalid run ID must fail")
	}

	// Valid URL must invoke `gh run rerun <id> --failed --repo <owner/name>`
	if _, err := mgr.RerunFailedCI("https://github.com/syhgorath/gitarc/actions/runs/50149175799/job/123", ""); err != nil {
		t.Fatalf("RerunFailedCI failed: %v", err)
	}
	raw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatalf("read gh log: %v", err)
	}
	logged := string(raw)
	if !strings.Contains(logged, "run rerun 50149175799 --failed") || !strings.Contains(logged, "--repo ") {
		t.Fatalf("expected `run rerun 50149175799 --failed --repo ...`, got:\n%s", logged)
	}
}
