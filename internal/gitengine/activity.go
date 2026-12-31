package gitengine

import (
	"math"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"gitarc/internal/model"
)

const (
	maxActivityEvents      = 150
	slowCommandThresholdMs = 500
	maxActivityCmdRunes    = 96
	maxActivityErrRunes    = 120
)

type activeTaskEntry struct {
	id        uint64
	kind      string
	command   string
	repo      string
	startedAt time.Time
}

type activityStore struct {
	mu             sync.Mutex
	startedAt      time.Time
	nextID         uint64
	active         map[uint64]activeTaskEntry
	recent         []model.ActivityEvent
	totalCalls     int64
	gitCalls       int64
	ghCalls        int64
	scriptCalls    int64
	errorCalls     int64
	slowCalls      int64
	totalDurMs     int64
	maxMs          int64
	peakAllocBytes uint64
	lastCPUTime    time.Time
	lastSelfMs     int64
	lastChildMs    int64
	hasCPUSample   bool
}

var globalActivity = &activityStore{
	startedAt: time.Now(),
	active:    map[uint64]activeTaskEntry{},
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

func bytesToMB(b uint64) float64 {
	return round1(float64(b) / (1024 * 1024))
}

func classifyActivityKind(bin string) string {
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(strings.TrimSpace(bin)), ".exe"))
	switch base {
	case "gh":
		return "gh"
	case "git":
		return "git"
	default:
		return "script"
	}
}

func activityRepoLabel(dir string) string {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." || clean == string(filepath.Separator) {
		return ""
	}
	return filepath.Base(clean)
}

var redactedValueFlags = map[string]bool{
	"-m":          true,
	"--message":   true,
	"--body":      true,
	"--title":     true,
	"--notes":     true,
	"--input":     true,
	"--token":     true,
	"--password":  true,
	"-p":          true,
	"--raw-field": true,
	"-f":          true,
}

var sensitiveKeyPrefixes = []string{
	"token", "secret", "password", "passwd", "key", "auth",
}

func isSensitiveKey(k string) bool {
	low := strings.ToLower(strings.TrimSpace(k))
	for _, p := range sensitiveKeyPrefixes {
		if strings.Contains(low, p) {
			return true
		}
	}
	return false
}

// formatActivityCmd builds a concise, secret-safe command preview for the Activity Monitor.
func formatActivityCmd(bin string, args []string) string {
	base := filepath.Base(strings.TrimSpace(bin))
	if base == "" || base == "." {
		base = "cmd"
	}
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, base)
	redactNext := false
	for _, raw := range args {
		if redactNext {
			parts = append(parts, "***")
			redactNext = false
			continue
		}
		if redactedValueFlags[raw] {
			parts = append(parts, raw)
			redactNext = true
			continue
		}
		if idx := strings.IndexByte(raw, '='); idx > 0 {
			flag := raw[:idx]
			if redactedValueFlags[flag] || isSensitiveKey(flag) {
				parts = append(parts, flag+"=***")
				continue
			}
		}
		if strings.ContainsAny(raw, "\r\n") {
			parts = append(parts, "***")
			continue
		}
		parts = append(parts, raw)
	}
	return truncateRunes(strings.Join(parts, " "), maxActivityCmdRunes)
}

func singleLineErr(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	msg = strings.ReplaceAll(msg, "\r\n", " ")
	msg = strings.ReplaceAll(msg, "\n", " ")
	return truncateRunes(msg, maxActivityErrRunes)
}

// beginActivity registers an in-flight subprocess and returns a completion callback.
func beginActivity(dir, bin string, args []string) func(exitCode int, err error) {
	now := time.Now()
	kind := classifyActivityKind(bin)
	cmdText := formatActivityCmd(bin, args)
	repo := activityRepoLabel(dir)

	globalActivity.mu.Lock()
	globalActivity.nextID++
	id := globalActivity.nextID
	globalActivity.active[id] = activeTaskEntry{
		id:        id,
		kind:      kind,
		command:   cmdText,
		repo:      repo,
		startedAt: now,
	}
	globalActivity.mu.Unlock()

	var once sync.Once
	return func(exitCode int, err error) {
		once.Do(func() {
			durMs := time.Since(now).Milliseconds()
			if durMs < 0 {
				durMs = 0
			}
			ev := model.ActivityEvent{
				ID:         id,
				Timestamp:  now.Format("15:04:05"),
				Kind:       kind,
				Command:    cmdText,
				Repo:       repo,
				DurationMs: durMs,
				ExitCode:   exitCode,
				Error:      singleLineErr(err),
			}
			globalActivity.mu.Lock()
			delete(globalActivity.active, id)
			globalActivity.totalCalls++
			switch kind {
			case "gh":
				globalActivity.ghCalls++
			case "git":
				globalActivity.gitCalls++
			default:
				globalActivity.scriptCalls++
			}
			if exitCode != 0 || err != nil {
				globalActivity.errorCalls++
			}
			if durMs >= slowCommandThresholdMs {
				globalActivity.slowCalls++
			}
			globalActivity.totalDurMs += durMs
			if durMs > globalActivity.maxMs {
				globalActivity.maxMs = durMs
			}
			globalActivity.recent = append([]model.ActivityEvent{ev}, globalActivity.recent...)
			if len(globalActivity.recent) > maxActivityEvents {
				globalActivity.recent = globalActivity.recent[:maxActivityEvents]
			}
			globalActivity.mu.Unlock()
		})
	}
}

func (m *Manager) queueRunSummaries() []model.ActivityQueueSummary {
	if m == nil {
		return nil
	}
	store := m.qr()
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.state) == 0 {
		return nil
	}
	out := make([]model.ActivityQueueSummary, 0, len(store.state))
	for key, run := range store.state {
		if run == nil {
			continue
		}
		repo := strings.TrimSpace(key)
		if strings.ContainsAny(repo, `/\`) {
			repo = filepath.Base(filepath.Clean(repo))
		}
		if repo == "" {
			repo = "repo"
		}
		total := len(run.Items)
		merged := run.Merged
		if merged > total {
			merged = total
		}
		cur := ""
		phase := ""
		if run.Status == "running" && merged < total {
			cur = run.Items[merged].Branch
			phase = "planlanıyor"
			for i := len(run.Events) - 1; i >= 0; i-- {
				if ev := run.Events[i]; ev.Branch == cur && ev.Kind != "info" {
					if ev.Kind == "update" || ev.Kind == "wait" {
						phase = "CI bekleniyor"
					}
					break
				}
			}
		}
		out = append(out, model.ActivityQueueSummary{
			Repo:    repo,
			Status:  run.Status,
			Merged:  merged,
			Total:   total,
			Current: cur,
			Phase:   phase,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		ir := out[i].Status == "running"
		jr := out[j].Status == "running"
		if ir != jr {
			return ir
		}
		return out[i].Repo < out[j].Repo
	})
	return out
}

// ActivitySnapshot returns current server resource usage, active subprocesses, and command log history.
func (m *Manager) ActivitySnapshot() model.ActivitySnapshot {
	now := time.Now()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	goroutines := runtime.NumGoroutine()
	selfMs, childMs, cpuOK := readProcessCPUMs()

	evalCacheMu.RLock()
	evalSize := len(evalCache)
	evalCacheMu.RUnlock()

	bgMu.Lock()
	ghRepos := len(bgStates)
	bgMu.Unlock()

	mode := "live"
	if m != nil {
		m.mu.RLock()
		activeID := m.activeRepoID
		m.mu.RUnlock()
		if activeID == "sim-sandbox" || activeID == "sim-enterprise" {
			mode = "sim"
		}
	}

	globalActivity.mu.Lock()
	if ms.Alloc > globalActivity.peakAllocBytes {
		globalActivity.peakAllocBytes = ms.Alloc
	}
	peakBytes := globalActivity.peakAllocBytes

	cpu := model.ActivityCPU{Supported: cpuOK}
	if cpuOK {
		cpu.SelfMs = selfMs
		cpu.ChildrenMs = childMs
		if globalActivity.hasCPUSample {
			wallMs := now.Sub(globalActivity.lastCPUTime).Milliseconds()
			if wallMs > 0 {
				if dSelf := selfMs - globalActivity.lastSelfMs; dSelf > 0 {
					cpu.SelfPct = round1((float64(dSelf) / float64(wallMs)) * 100)
				}
				if dChild := childMs - globalActivity.lastChildMs; dChild > 0 {
					cpu.ChildrenPct = round1((float64(dChild) / float64(wallMs)) * 100)
				}
			}
		}
		globalActivity.lastCPUTime = now
		globalActivity.lastSelfMs = selfMs
		globalActivity.lastChildMs = childMs
		globalActivity.hasCPUSample = true
	}

	active := make([]model.ActivityTask, 0, len(globalActivity.active))
	for _, t := range globalActivity.active {
		elapsed := now.Sub(t.startedAt).Milliseconds()
		if elapsed < 0 {
			elapsed = 0
		}
		active = append(active, model.ActivityTask{
			ID:        t.id,
			Kind:      t.kind,
			Command:   t.command,
			Repo:      t.repo,
			ElapsedMs: elapsed,
			StartedAt: t.startedAt.Format("15:04:05"),
		})
	}
	sort.Slice(active, func(i, j int) bool {
		return active[i].ID < active[j].ID
	})

	recent := make([]model.ActivityEvent, len(globalActivity.recent))
	copy(recent, globalActivity.recent)

	var avgMs int64
	if globalActivity.totalCalls > 0 {
		avgMs = globalActivity.totalDurMs / globalActivity.totalCalls
	}
	summary := model.ActivitySummary{
		TotalCalls:    globalActivity.totalCalls,
		GitCalls:      globalActivity.gitCalls,
		GHCalls:       globalActivity.ghCalls,
		ScriptCalls:   globalActivity.scriptCalls,
		ErrorCalls:    globalActivity.errorCalls,
		SlowCalls:     globalActivity.slowCalls,
		AvgMs:         avgMs,
		MaxMs:         globalActivity.maxMs,
		EvalCacheSize: evalSize,
		GHCacheRepos:  ghRepos,
	}
	uptime := int64(now.Sub(globalActivity.startedAt).Seconds())
	if uptime < 0 {
		uptime = 0
	}
	globalActivity.mu.Unlock()

	return model.ActivitySnapshot{
		Timestamp:  now.Format("15:04:05"),
		UptimeSec:  uptime,
		Mode:       mode,
		Memory: model.ActivityMemory{
			AllocMB:     bytesToMB(ms.Alloc),
			PeakAllocMB: bytesToMB(peakBytes),
			SysMB:       bytesToMB(ms.Sys),
			NumGC:       ms.NumGC,
		},
		Goroutines: goroutines,
		CPU:        cpu,
		Active:     active,
		QueueRuns:  m.queueRunSummaries(),
		Summary:    summary,
		Recent:     recent,
	}
}

// ResetActivity clears recorded command history and counters while preserving active in-flight tasks.
func (m *Manager) ResetActivity() model.ActivitySnapshot {
	globalActivity.mu.Lock()
	globalActivity.recent = nil
	globalActivity.totalCalls = 0
	globalActivity.gitCalls = 0
	globalActivity.ghCalls = 0
	globalActivity.scriptCalls = 0
	globalActivity.errorCalls = 0
	globalActivity.slowCalls = 0
	globalActivity.totalDurMs = 0
	globalActivity.maxMs = 0
	globalActivity.mu.Unlock()
	return m.ActivitySnapshot()
}
