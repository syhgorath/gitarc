package main

import (
	"strings"
	"testing"
)

func TestMergeDesktopPATHAddsHomebrewOnDarwinWithoutDuplicates(t *testing.T) {
	got := mergeDesktopPATH("/usr/bin:/bin:/usr/local/bin", "darwin", "/Users/alice")
	for _, want := range []string{"/usr/bin", "/opt/homebrew/bin", "/usr/local/bin", "/Users/alice/.local/bin"} {
		if !strings.Contains(":"+got+":", ":"+want+":") {
			t.Errorf("expected %q in merged PATH %q", want, got)
		}
	}
	if strings.Count(got, "/usr/local/bin") != 1 {
		t.Errorf("duplicate /usr/local/bin in %q", got)
	}
	win := mergeDesktopPATH(`C:\Windows\System32;C:\Program Files\Git\cmd`, "windows", `C:\Users\alice`)
	for _, want := range []string{`C:\Windows\System32`, `C:\Program Files\Git\cmd`, `C:\Program Files\GitHub CLI`, `C:\Users\alice\scoop\shims`} {
		if !strings.Contains(";"+win+";", ";"+want+";") {
			t.Errorf("expected %q in merged Windows PATH %q", want, win)
		}
	}
	if strings.Count(strings.ToLower(win), strings.ToLower(`C:\Program Files\Git\cmd`)) != 1 {
		t.Errorf("duplicate Git\\cmd in Windows PATH %q", win)
	}
}
