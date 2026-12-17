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
	if win := mergeDesktopPATH(`C:\Windows\System32`, "windows", `C:\Users\alice`); win != `C:\Windows\System32` {
		t.Errorf("windows PATH should remain untouched, got %q", win)
	}
}
