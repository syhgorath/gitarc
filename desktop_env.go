package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// mergeDesktopPATH appends standard user/package-manager tool directories (Homebrew, /usr/local/bin,
// ~/.local/bin, Go) when missing. Finder-launched macOS .app bundles and some Linux desktop launchers
// inherit a minimal PATH (/usr/bin:/bin:/usr/sbin:/sbin) that omits `gh`, newer `git`, and `go`.
func mergeDesktopPATH(current, goos, home string) string {
	if goos == "windows" {
		return current
	}
	var extras []string
	if goos == "darwin" {
		extras = append(extras, "/opt/homebrew/bin", "/opt/homebrew/sbin")
	}
	extras = append(extras, "/usr/local/bin", "/usr/local/go/bin")
	if home != "" {
		extras = append(extras, filepath.Join(home, ".local", "bin"), filepath.Join(home, "go", "bin"))
	}
	seen := map[string]bool{}
	var parts []string
	for _, p := range filepath.SplitList(current) {
		if p == "" {
			continue
		}
		if !seen[p] {
			seen[p] = true
			parts = append(parts, p)
		}
	}
	for _, p := range extras {
		if !seen[p] {
			seen[p] = true
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, string(os.PathListSeparator))
}

func ensureDesktopPATH() {
	home, _ := os.UserHomeDir()
	cur := os.Getenv("PATH")
	merged := mergeDesktopPATH(cur, runtime.GOOS, home)
	if merged != cur {
		_ = os.Setenv("PATH", merged)
	}
}
