package model

// DashboardSummary: tüm projeler üzerinden özet metrikler.
type DashboardSummary struct {
	TotalRepos       int `json:"totalRepos"`
	HealthyRepos     int `json:"healthyRepos"`
	AttentionRepos   int `json:"attentionRepos"`
	TotalOpenPRs     int `json:"totalOpenPrs"`
	ReadyPRs         int `json:"readyPrs"`
	PendingCIPRs     int `json:"pendingCiPrs"`
	FailedCIPRs      int `json:"failedCiPrs"`
	ConflictingPRs   int `json:"conflictingPrs"`
	ActiveQueues     int `json:"activeQueues"`
	DirtyRepos       int `json:"dirtyRepos"`
	TotalDirtyFiles  int `json:"totalDirtyFiles"`
	UnpushedRepos    int `json:"unpushedRepos"`
	Commits7d        int `json:"commits7d"`
	PendingProposals int `json:"pendingProposals"`
}

// DashboardPRBrief: dashboard kartlarında ve operasyon listesinde gösterilen kısa açık PR özeti.
type DashboardPRBrief struct {
	RepoID      string `json:"repoId"`
	RepoName    string `json:"repoName"`
	Number      int    `json:"number"`
	Branch      string `json:"branch"`
	Title       string `json:"title"`
	URL         string `json:"url,omitempty"`
	CIState     string `json:"ciState,omitempty"`
	ReviewState string `json:"reviewState,omitempty"`
	Mergeable   string `json:"mergeable,omitempty"`
	HasConflict bool   `json:"hasConflict,omitempty"`
}

// DashboardOperation: tüm projelerden toplanan canlı operasyon ve ilgi bekleyen kalemler.
type DashboardOperation struct {
	Kind     string `json:"kind"`     // queue_running | queue_stopped | main_ci_failed | ci_failed | conflict | proposal | dirty
	Severity string `json:"severity"` // danger | warn | info
	RepoID   string `json:"repoId"`
	RepoName string `json:"repoName"`
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	Action   string `json:"action"` // open_repo | open_queue
}

// DashboardRepoCard: tek bir projenin dashboard kart özeti.
type DashboardRepoCard struct {
	ID                  string             `json:"id"`
	Name                string             `json:"name"`
	Path                string             `json:"path,omitempty"`
	Mode                string             `json:"mode"`
	Active              bool               `json:"active"`
	DefaultBranch       string             `json:"defaultBranch"`
	CurrentBranch       string             `json:"currentBranch,omitempty"`
	Ahead               int                `json:"ahead"`
	Behind              int                `json:"behind"`
	DirtyCount          int                `json:"dirtyCount"`
	StashCount          int                `json:"stashCount"`
	LocalBranchCount    int                `json:"localBranchCount"`
	Commits7d           int                `json:"commits7d"`
	GitHubLoaded        bool               `json:"githubLoaded"`
	OpenPRCount         int                `json:"openPrCount"`
	ReadyPRCount        int                `json:"readyPrCount"`
	PendingPRCount      int                `json:"pendingPrCount"`
	FailedPRCount       int                `json:"failedPrCount"`
	ConflictPRCount     int                `json:"conflictPrCount"`
	OpenPRs             []DashboardPRBrief `json:"openPrs,omitempty"`
	MainCIState         string             `json:"mainCiState,omitempty"`
	MainCIWorkflow      string             `json:"mainCiWorkflow,omitempty"`
	MainCIURL           string             `json:"mainCiUrl,omitempty"`
	ProtectionState     string             `json:"protectionState"`
	LatestReleaseTag    string             `json:"latestReleaseTag,omitempty"`
	LatestReleaseState  string             `json:"latestReleaseState,omitempty"`
	QueueRun            *QueueRunBrief     `json:"queueRun,omitempty"`
	LastQueueStatus     string             `json:"lastQueueStatus,omitempty"`
	LastQueueStopReason string             `json:"lastQueueStopReason,omitempty"`
	PendingProposal     bool               `json:"pendingProposal,omitempty"`
	Health              string             `json:"health"` // healthy | running | warn | danger
	Error               string             `json:"error,omitempty"`
}

// DashboardSnapshot: tüm projeleri, canlı operasyonları ve özet metrikleri taşıyan genel bakış anlık görüntüsü.
type DashboardSnapshot struct {
	GeneratedAt  string               `json:"generatedAt"`
	ActiveRepoID string               `json:"activeRepoId"`
	Summary      DashboardSummary     `json:"summary"`
	Operations   []DashboardOperation `json:"operations"`
	Repos        []DashboardRepoCard  `json:"repos"`
}
