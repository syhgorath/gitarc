package model

// ReleaseSetupFile describes one template file proposed by the Release Setup Wizard.
type ReleaseSetupFile struct {
	Path       string `json:"path"`
	Action     string `json:"action"` // "create" | "update" | "keep"
	Summary    string `json:"summary"`
	Content    string `json:"content,omitempty"`
	Executable bool   `json:"executable,omitempty"`
}

// ReleaseSetupPlan is the read-only preview returned by POST /api/release/setup/plan.
// It inspects the active repository, proposes stack-appropriate release template files,
// and includes a repo-aware AI setup prompt covering GitArc's Release Studio contract.
type ReleaseSetupPlan struct {
	Mode               string             `json:"mode"`
	RepoName           string             `json:"repoName"`
	DefaultBranch      string             `json:"defaultBranch"`
	DetectedStack      string             `json:"detectedStack"` // "go" | "node" | "python" | "rust" | "generic"
	Stack              string             `json:"stack"`
	Style              string             `json:"style"` // "tag_workflow" | "custom_script"
	HasConfig          bool               `json:"hasConfig"`
	HasChangelog       bool               `json:"hasChangelog"`
	HasReleaseWorkflow bool               `json:"hasReleaseWorkflow"`
	HasReleaseScript   bool               `json:"hasReleaseScript"`
	ExistingWorkflows  []string           `json:"existingWorkflows,omitempty"`
	DiscoveredScripts  []string           `json:"discoveredScripts,omitempty"`
	LatestTag          string             `json:"latestTag,omitempty"`
	Files              []ReleaseSetupFile `json:"files"`
	AIPrompt           string             `json:"aiPrompt"`
	Ready              bool               `json:"ready"`
	Blockers           []string           `json:"blockers,omitempty"`
	Fingerprint        string             `json:"fingerprint,omitempty"`
}

// ReleaseSetupResult is returned by POST /api/release/setup/apply.
type ReleaseSetupResult struct {
	OK           bool            `json:"ok"`
	WrittenFiles []string        `json:"writtenFiles,omitempty"`
	SkippedFiles []string        `json:"skippedFiles,omitempty"`
	Message      string          `json:"message"`
	Plan         ReleasePlan     `json:"plan"`
	Snapshot     CockpitSnapshot `json:"snapshot"`
}
