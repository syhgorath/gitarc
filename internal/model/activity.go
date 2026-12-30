package model

// ActivityMemory reports Go runtime heap/sys usage and peak allocation observed since start.
type ActivityMemory struct {
	AllocMB     float64 `json:"allocMb"`
	PeakAllocMB float64 `json:"peakAllocMb"`
	SysMB       float64 `json:"sysMb"`
	NumGC       uint32  `json:"numGc"`
}

// ActivityCPU reports cumulative and sampled CPU usage for the server and its subprocess children.
type ActivityCPU struct {
	Supported   bool    `json:"supported"`
	SelfMs      int64   `json:"selfMs"`
	ChildrenMs  int64   `json:"childrenMs"`
	SelfPct     float64 `json:"selfPct"`
	ChildrenPct float64 `json:"childrenPct"`
}

// ActivityTask represents a subprocess currently executing on the server.
type ActivityTask struct {
	ID        uint64 `json:"id"`
	Kind      string `json:"kind"` // "git" | "gh" | "script"
	Command   string `json:"command"`
	Repo      string `json:"repo,omitempty"`
	ElapsedMs int64  `json:"elapsedMs"`
	StartedAt string `json:"startedAt"`
}

// ActivityQueueSummary reports active or recently updated merge queue runs across projects.
type ActivityQueueSummary struct {
	Repo    string `json:"repo"`
	Status  string `json:"status"`
	Merged  int    `json:"merged"`
	Total   int    `json:"total"`
	Current string `json:"current,omitempty"`
	Phase   string `json:"phase,omitempty"`
}

// ActivitySummary aggregates command counters, durations, and cache sizes.
type ActivitySummary struct {
	TotalCalls    int64 `json:"totalCalls"`
	GitCalls      int64 `json:"gitCalls"`
	GHCalls       int64 `json:"ghCalls"`
	ScriptCalls   int64 `json:"scriptCalls"`
	ErrorCalls    int64 `json:"errorCalls"`
	SlowCalls     int64 `json:"slowCalls"`
	AvgMs         int64 `json:"avgMs"`
	MaxMs         int64 `json:"maxMs"`
	EvalCacheSize int   `json:"evalCacheSize"`
	GHCacheRepos  int   `json:"ghCacheRepos"`
}

// ActivityEvent records a completed subprocess invocation in the bounded ring buffer.
type ActivityEvent struct {
	ID         uint64 `json:"id"`
	Timestamp  string `json:"timestamp"`
	Kind       string `json:"kind"` // "git" | "gh" | "script"
	Command    string `json:"command"`
	Repo       string `json:"repo,omitempty"`
	DurationMs int64  `json:"durationMs"`
	ExitCode   int    `json:"exitCode"`
	Error      string `json:"error,omitempty"`
}

// ActivitySnapshot is returned by GET /api/system/activity.
type ActivitySnapshot struct {
	Timestamp  string                 `json:"timestamp"`
	UptimeSec  int64                  `json:"uptimeSec"`
	Mode       string                 `json:"mode"` // "live" | "sim" | "browser"
	Memory     ActivityMemory         `json:"memory"`
	Goroutines int                    `json:"goroutines"`
	CPU        ActivityCPU            `json:"cpu"`
	Active     []ActivityTask         `json:"active"`
	QueueRuns  []ActivityQueueSummary `json:"queueRuns"`
	Summary    ActivitySummary        `json:"summary"`
	Recent     []ActivityEvent        `json:"recent"`
}
