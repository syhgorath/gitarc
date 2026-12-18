package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// mergeDesktopPATH appends standard user/package-manager tool directories (Homebrew, /usr/local/bin,
// ~/.local/bin, Go on Unix; Git for Windows, GitHub CLI, Scoop on Windows) when missing.
// Finder-launched macOS .app bundles, Linux desktop launchers, and Windows Start Menu launchers
// often inherit a minimal or stale PATH that omits `git` or `gh`.
func mergeDesktopPATH(current, goos, home string) string {
	var extras []string
	sep := string(os.PathListSeparator)
	if goos == "windows" {
		sep = ";"
		extras = append(extras,
			`C:\Program Files\Git\cmd`,
			`C:\Program Files\Git\bin`,
			`C:\Program Files (x86)\Git\cmd`,
			`C:\Program Files\GitHub CLI`,
		)
		if home != "" {
			localApp := os.Getenv("LOCALAPPDATA")
			if localApp == "" {
				localApp = strings.TrimRight(home, `\/`) + `\AppData\Local`
			}
			extras = append(extras,
				localApp+`\Programs\Git\cmd`,
				localApp+`\Programs\GitHub CLI`,
				strings.TrimRight(home, `\/`)+`\scoop\shims`,
			)
		}
	} else {
		sep = ":"
		if goos == "darwin" {
			extras = append(extras, "/opt/homebrew/bin", "/opt/homebrew/sbin")
		}
		extras = append(extras, "/usr/local/bin", "/usr/local/go/bin")
		if home != "" {
			extras = append(extras, filepath.Join(home, ".local", "bin"), filepath.Join(home, "go", "bin"))
		}
	}

	seen := map[string]bool{}
	norm := func(p string) string {
		if goos == "windows" {
			return strings.ToLower(strings.TrimRight(p, `\/`))
		}
		return p
	}
	var parts []string
	for _, p := range strings.Split(current, sep) {
		if p == "" {
			continue
		}
		k := norm(p)
		if !seen[k] {
			seen[k] = true
			parts = append(parts, p)
		}
	}
	for _, p := range extras {
		k := norm(p)
		if !seen[k] {
			seen[k] = true
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, sep)
}

func ensureDesktopPATH() {
	home, _ := os.UserHomeDir()
	cur := os.Getenv("PATH")
	merged := mergeDesktopPATH(cur, runtime.GOOS, home)
	if merged != cur {
		_ = os.Setenv("PATH", merged)
	}
}
