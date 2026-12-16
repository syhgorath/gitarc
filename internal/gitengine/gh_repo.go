package gitengine

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// isDisabledPushURL reports whether a git remote push URL was intentionally disabled
// (e.g., `DISABLED-no-push-to-base`, `no_push`, `none`).
func isDisabledPushURL(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return true
	}
	up := strings.ToUpper(s)
	return strings.HasPrefix(up, "DISABLED") || strings.EqualFold(s, "no_push") || strings.EqualFold(s, "none")
}

// parseGitHubOwnerRepo extracts "owner/name" from HTTPS, SSH, SCP-style, or local-test
// GitHub URLs (with or without a trailing ".git"). Returns an error for non-GitHub
// or disabled URLs.
func parseGitHubOwnerRepo(rawURL string) (string, error) {
	raw := strings.TrimSpace(rawURL)
	if isDisabledPushURL(raw) {
		return "", fmt.Errorf("uzak depo push URL'si devre dışı: %q", raw)
	}

	var pathPart string
	switch {
	case strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "ssh://") || strings.HasPrefix(raw, "git://"):
		u, err := url.Parse(raw)
		if err != nil {
			return "", fmt.Errorf("geçersiz uzak depo URL'si: %q", raw)
		}
		if !strings.EqualFold(u.Hostname(), "github.com") {
			return "", fmt.Errorf("uzak depo GitHub değil (%s): %q", u.Hostname(), raw)
		}
		pathPart = u.Path
	case strings.Contains(raw, "@") && strings.Contains(raw, ":"):
		// SCP-style SSH: git@github.com:owner/repo.git
		at := strings.Index(raw, "@")
		colon := strings.Index(raw[at+1:], ":")
		if colon < 0 {
			return "", fmt.Errorf("geçersiz SSH uzak depo URL'si: %q", raw)
		}
		host := raw[at+1 : at+1+colon]
		if !strings.EqualFold(host, "github.com") {
			return "", fmt.Errorf("uzak depo GitHub değil (%s): %q", host, raw)
		}
		pathPart = raw[at+1+colon+1:]
	default:
		// Local test bare repos in tests use paths containing `/github.com/<owner>/<repo>(.git)?`.
		slashed := filepath.ToSlash(raw)
		idx := strings.Index(strings.ToLower(slashed), "/github.com/")
		if idx < 0 {
			return "", fmt.Errorf("uzak depo GitHub değil: %q", raw)
		}
		pathPart = slashed[idx+len("/github.com/"):]
	}

	pathPart = strings.Trim(pathPart, "/")
	pathPart = strings.TrimSuffix(pathPart, ".git")
	pathPart = strings.Trim(pathPart, "/")
	parts := strings.Split(pathPart, "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("GitHub depo adı (owner/name) çıkarılamadı: %q", raw)
	}
	return parts[0] + "/" + parts[1], nil
}

// pushRemoteFor selects the git remote for pushing a branch using Git's precedence:
// 1. branch.<branch>.pushRemote
// 2. remote.pushDefault
// 3. branch.<branch>.remote
// 4. "origin"
func pushRemoteFor(ctx context.Context, repoPath, branch string) string {
	getCfg := func(key string) string {
		out, _, err := runCmd(ctx, repoPath, "git", "config", "--get", key)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}
	if branch != "" {
		if r := getCfg("branch." + branch + ".pushRemote"); r != "" {
			return r
		}
	}
	if r := getCfg("remote.pushDefault"); r != "" {
		return r
	}
	if branch != "" {
		if r := getCfg("branch." + branch + ".remote"); r != "" {
			return r
		}
	}
	return "origin"
}

// checkPushRemote validates that the remote exists and its push URL is not disabled.
func checkPushRemote(ctx context.Context, repoPath, remote string) (string, error) {
	if remote == "" {
		remote = "origin"
	}
	pushURL, _, err := runCmd(ctx, repoPath, "git", "remote", "get-url", "--push", remote)
	if err != nil {
		return "", fmt.Errorf("'%s' uzak deposu bulunamadı", remote)
	}
	pushURL = strings.TrimSpace(pushURL)
	if isDisabledPushURL(pushURL) {
		return "", fmt.Errorf("'%s' uzak deposuna push devre dışı bırakılmış (%s); başka bir uzak depo seçin veya remote ayarını kontrol edin", remote, pushURL)
	}
	return pushURL, nil
}

// ghRepoFor returns "owner/name" for the given git remote (or pushRemoteFor if empty).
// Fails if the remote is missing, its push URL is disabled, or it is not a GitHub repo.
func ghRepoFor(ctx context.Context, repoPath, remote string) (string, error) {
	if remote == "" {
		remote = pushRemoteFor(ctx, repoPath, "")
	}
	pushURL, err := checkPushRemote(ctx, repoPath, remote)
	if err != nil {
		return "", err
	}
	return parseGitHubOwnerRepo(pushURL)
}

// prepareGHArgs injects `--repo <owner/name>` into gh CLI subcommands, or expands
// `:owner/:repo` / `{owner}/{repo}` placeholders for `gh api` calls.
func prepareGHArgs(ownerRepo string, args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	if len(out) > 0 && out[0] == "api" {
		for i := 1; i < len(out); i++ {
			out[i] = strings.ReplaceAll(out[i], ":owner/:repo", ownerRepo)
			out[i] = strings.ReplaceAll(out[i], "{owner}/{repo}", ownerRepo)
		}
		return out
	}
	for _, a := range out {
		if a == "--repo" || a == "-R" || strings.HasPrefix(a, "--repo=") {
			return out
		}
	}
	return append(out, "--repo", ownerRepo)
}

// runGH is the single wrapper for all `gh` CLI calls under internal/.
// It always pins the target GitHub repository from the git remote URL so `gh`
// never falls back to an unrelated default/upstream repository.
func runGH(ctx context.Context, repoPath, remote string, args ...string) (string, int, error) {
	ownerRepo, err := ghRepoFor(ctx, repoPath, remote)
	if err != nil {
		return "", -1, err
	}
	return runCmd(ctx, repoPath, "gh", prepareGHArgs(ownerRepo, args)...)
}

// runGHStdin is the stdin-enabled counterpart of runGH (e.g. `gh api -X PUT --input -`).
func runGHStdin(ctx context.Context, repoPath, remote, stdin string, args ...string) (string, int, error) {
	ownerRepo, err := ghRepoFor(ctx, repoPath, remote)
	if err != nil {
		return "", -1, err
	}
	return runCmdStdin(ctx, repoPath, stdin, "gh", prepareGHArgs(ownerRepo, args)...)
}
