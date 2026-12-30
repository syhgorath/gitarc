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

// ReleaseChannel is one release channel (an environment rail such as main/beta/staging).
// The stable channel produces plain versions (v1.2.3); every other channel produces
// pre-releases named after the channel (v1.2.3-beta.1).
type ReleaseChannel struct {
	Name   string `json:"name"`
	Stable bool   `json:"stable,omitempty"`
	Suffix string `json:"suffix,omitempty"` // pre-release identifier (channel name, sanitised); empty for stable
	Tip    string `json:"tip,omitempty"`    // short SHA of the channel tip a release would tag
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
	// Channel mode: Channels lists every channel (stable first) when the repository has two or more.
	// Channel is the selected one ("" = legacy: release the current HEAD). TipSHA is the full commit
	// the release is cut from; Prerelease is true for every non-stable channel.
	Channels      []ReleaseChannel `json:"channels,omitempty"`
	StableChannel string           `json:"stableChannel,omitempty"`
	Channel       string           `json:"channel,omitempty"`
	TipSHA        string           `json:"tipSha,omitempty"`
	Prerelease    bool             `json:"prerelease,omitempty"`
	// Kesilecek commit: konusu ve (varsa) üstündeki mevcut etiketler. Etiketli bir commit'ten yeni sürüm kesmek hiçbir şey eklemez.
	TipSubject string   `json:"tipSubject,omitempty"`
	TipTags    []string `json:"tipTags,omitempty"`
	// AlreadyCut: sürüm etiketi kesilecek commit'in üstünde (sürüm az önce kesildi). CutNotes, Blockers içinde duran
	// ama gerçek hata olmayan bu sonucun metinleridir; düğme yine kilitli kalır, arayüz bunları sakin bir bilgi olarak gösterir.
	AlreadyCut bool     `json:"alreadyCut,omitempty"`
	CutNotes   []string `json:"cutNotes,omitempty"`
	// TipAlreadyTagged: kesilecek commit zaten başka bir sürüm etiketini taşıyor (örn. son sürüm az önce kesildi).
	// TipTaggedNote, Blockers içinde duran bu metni taşır; arayüz bunu kırmızı hata yerine sakin bilgi olarak gösterir.
	TipAlreadyTagged bool   `json:"tipAlreadyTagged,omitempty"`
	TipTaggedNote    string `json:"tipTaggedNote,omitempty"`
}

// ReleaseProgressStep represents one live step displayed during Release execution.
type ReleaseProgressStep struct {
	Time  string `json:"time"`
	Text  string `json:"text"`
	State string `json:"state"` // "running" | "ok" | "error"
}

// ReleaseProgress is returned by GET /api/release/progress while a release is executing or just finished.
type ReleaseProgress struct {
	Running  bool                  `json:"running"`
	Version  string                `json:"version,omitempty"`
	Action   string                `json:"action,omitempty"`
	DryRun   bool                  `json:"dryRun,omitempty"`
	Steps    []ReleaseProgressStep `json:"steps,omitempty"`
	LogLines []string              `json:"logLines,omitempty"`
	Done     bool                  `json:"done,omitempty"`
	Error    string                `json:"error,omitempty"`
}

// ReleaseResult is returned by POST /api/release/apply.
type ReleaseResult struct {
	OK          bool            `json:"ok"`
	Version     string          `json:"version"`
	Action      string          `json:"action"`
	DryRun      bool            `json:"dryRun,omitempty"`
	Tag         string          `json:"tag,omitempty"`
	Branch      string          `json:"branch,omitempty"`
	URL         string          `json:"url,omitempty"`
	Output      string          `json:"output,omitempty"`
	ParsedSteps []string        `json:"parsedSteps,omitempty"`
	Message     string          `json:"message"`
	Snapshot    CockpitSnapshot `json:"snapshot"`
}
