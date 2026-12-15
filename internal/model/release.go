package model

// ReleaseParam describes one visual input rendered in Release Studio for a custom release script.
// Only keys declared here are forwarded as environment variables to the script.
type ReleaseParam struct {
	Key     string `json:"key"`               // e.g. "SIGN_KEY_PATH", "GENERATE_KEY"
	Label   string `json:"label"`             // human-readable label
	Type    string `json:"type,omitempty"`    // "text" (default) | "boolean"
	Default string `json:"default,omitempty"` // default value ("true"/"false" for boolean)
}

// ReleaseConfig is optionally loaded from `.gitarc.json` in a repository root.
// It lets any repository declare its own release script and defaults without hardcoding.
type ReleaseConfig struct {
	Mode      string         `json:"mode,omitempty"`      // "tag_release" | "release_pr" | "run_script"
	Script    string         `json:"script,omitempty"`    // e.g. "./scripts/create-release.sh"
	Changelog string         `json:"changelog,omitempty"` // default: "CHANGELOG.md"
	PreCheck  string         `json:"preCheck,omitempty"`  // informational command note
	Params    []ReleaseParam `json:"params,omitempty"`    // visual parameters passed as env vars
}

// ReleasePlan is the read-only preview returned by POST /api/release/plan.
// Applying a release requires echoing back its Fingerprint as `confirm`.
type ReleasePlan struct {
	Mode              string        `json:"mode"`
	DefaultBranch     string        `json:"defaultBranch"`
	CurrentBranch     string        `json:"currentBranch"`
	HeadSHA           string        `json:"headSha"`
	HeadClean         bool          `json:"headClean"`
	MainCIState       string        `json:"mainCiState,omitempty"`
	LatestTag         string        `json:"latestTag"`
	SuggestedPatch    string        `json:"suggestedPatch"`
	SuggestedMinor    string        `json:"suggestedMinor"`
	SuggestedMajor    string        `json:"suggestedMajor"`
	Version           string        `json:"version"`
	Action            string        `json:"action"` // "tag_release" | "release_pr" | "run_script"
	Notes             string        `json:"notes"`
	Config            ReleaseConfig `json:"config"`
	DiscoveredScripts []string      `json:"discoveredScripts,omitempty"`
	Steps             []string      `json:"steps"`
	Blockers          []string      `json:"blockers,omitempty"`
	Warnings          []string      `json:"warnings,omitempty"`
	Ready             bool          `json:"ready"`
	Fingerprint       string        `json:"fingerprint"`
}

// ReleaseResult is returned by POST /api/release/apply.
type ReleaseResult struct {
	OK          bool            `json:"ok"`
	Version     string          `json:"version"`
	Action      string          `json:"action"`
	Tag         string          `json:"tag,omitempty"`
	Branch      string          `json:"branch,omitempty"`
	URL         string          `json:"url,omitempty"`
	Output      string          `json:"output,omitempty"`
	ParsedSteps []string        `json:"parsedSteps,omitempty"`
	Message     string          `json:"message"`
	Snapshot    CockpitSnapshot `json:"snapshot"`
}
