package gitengine

import (
	"strings"
	"testing"

	"gitarc/internal/model"
)

func TestParseGitVersion(t *testing.T) {
	cases := []struct {
		in      string
		maj     int
		min     int
		wantOK  bool
	}{
		{"git version 2.45.2\n", 2, 45, true},
		{"git version 2.39.3 (Apple Git-146)", 2, 39, true},
		{"git version 2.34.1.windows.1", 2, 34, true},
		{"not a version", 0, 0, false},
	}
	for _, tc := range cases {
		maj, min, ok := parseGitVersion(tc.in)
		if ok != tc.wantOK || maj != tc.maj || min != tc.min {
			t.Errorf("parseGitVersion(%q) = (%d,%d,%v), want (%d,%d,%v)", tc.in, maj, min, ok, tc.maj, tc.min, tc.wantOK)
		}
	}
}

func TestBuildPrereqDiagnosticsReportsMissingGHAuthAndOldGit(t *testing.T) {
	// 1. Old git + missing gh -> 2 diagnostics with OS-specific commands
	diags := buildPrereqDiagnostics(2, 34, true, false, nil, "darwin")
	if len(diags) != 2 {
		t.Fatalf("expected 2 prereq diagnostics, got %+v", diags)
	}
	if diags[0].ID != "prereq-git-version" || !strings.Contains(diags[0].ActionHint, "brew install git") {
		t.Errorf("unexpected git prereq diag: %+v", diags[0])
	}
	if diags[1].ID != "prereq-gh-missing" || !strings.Contains(diags[1].ActionHint, "brew install gh") {
		t.Errorf("unexpected gh missing diag: %+v", diags[1])
	}

	// 2. Modern git + gh installed + auth error in syncSteps -> gh auth diag
	steps := []model.SyncStep{
		{ID: "prs", State: "failed", Detail: "To get started with GitHub CLI, please run:  gh auth login"},
	}
	authDiags := buildPrereqDiagnostics(2, 45, true, true, steps, "windows")
	if len(authDiags) != 1 || authDiags[0].ID != "prereq-gh-auth" || authDiags[0].ActionHint != "gh auth login" {
		t.Fatalf("expected prereq-gh-auth diag, got %+v", authDiags)
	}

	// 3. Modern git + gh installed + healthy syncSteps -> zero prereq diagnostics
	clean := buildPrereqDiagnostics(2, 45, true, true, []model.SyncStep{{ID: "gh_prs", State: "ok"}}, "linux")
	if len(clean) != 0 {
		t.Fatalf("expected no prereq diagnostics when environment is ready, got %+v", clean)
	}
}
