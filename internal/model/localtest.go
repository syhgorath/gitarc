package model

// LocalTestPreset describes one runnable test or live-preview mode in Local Test Studio.
type LocalTestPreset struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Args        []string `json:"args,omitempty"`
	LongRunning bool     `json:"longRunning,omitempty"`
}

// LocalTestConfig is optionally loaded from `.gitarc.json` under the `localTest` key.
type LocalTestConfig struct {
	Script  string            `json:"script,omitempty"`
	Presets []LocalTestPreset `json:"presets,omitempty"`
	Params  []ReleaseParam    `json:"params,omitempty"`
}

// LocalTestPlan is the read-only preview returned by POST /api/local-test/plan.
type LocalTestPlan struct {
	Mode              string             `json:"mode"`
	RepoName          string             `json:"repoName"`
	DefaultBranch     string             `json:"defaultBranch"`
	CurrentBranch     string             `json:"currentBranch"`
	HeadSHA           string             `json:"headSha"`
	DetectedStack     string             `json:"detectedStack"`
	Stack             string             `json:"stack"`
	HasConfig         bool               `json:"hasConfig"`
	HasScript         bool               `json:"hasScript"`
	Config            LocalTestConfig    `json:"config"`
	DiscoveredScripts []string           `json:"discoveredScripts,omitempty"`
	AvailableBranches []string           `json:"availableBranches,omitempty"`
	SelectedPreset    string             `json:"selectedPreset"`
	SelectedBranch    string             `json:"selectedBranch,omitempty"`
	CommandPreview    string             `json:"commandPreview,omitempty"`
	CanRun            bool               `json:"canRun"`
	Blockers          []string           `json:"blockers,omitempty"`
	Fingerprint       string             `json:"fingerprint,omitempty"`
	SetupFiles        []ReleaseSetupFile `json:"setupFiles,omitempty"`
	SetupReady        bool               `json:"setupReady"`
	SetupFingerprint  string             `json:"setupFingerprint,omitempty"`
	AIPrompt          string             `json:"aiPrompt"`
}

// LocalTestProgress is returned by GET /api/local-test/progress and start/stop endpoints.
type LocalTestProgress struct {
	Running     bool                  `json:"running"`
	Preset      string                `json:"preset,omitempty"`
	Branch      string                `json:"branch,omitempty"`
	Script      string                `json:"script,omitempty"`
	LongRunning bool                  `json:"longRunning,omitempty"`
	StartedAt   string                `json:"startedAt,omitempty"`
	Steps       []ReleaseProgressStep `json:"steps,omitempty"`
	LogLines    []string              `json:"logLines,omitempty"`
	Done        bool                  `json:"done,omitempty"`
	Stopped     bool                  `json:"stopped,omitempty"`
	ExitCode    int                   `json:"exitCode,omitempty"`
	Error       string                `json:"error,omitempty"`
}

// LocalTestSetupResult is returned by POST /api/local-test/setup/apply.
type LocalTestSetupResult struct {
	OK           bool            `json:"ok"`
	WrittenFiles []string        `json:"writtenFiles,omitempty"`
	SkippedFiles []string        `json:"skippedFiles,omitempty"`
	Message      string          `json:"message"`
	Plan         LocalTestPlan   `json:"plan"`
	Snapshot     CockpitSnapshot `json:"snapshot"`
}
