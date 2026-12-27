package gitengine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"gitarc/internal/model"
)

// Proje başına dinamik kuyruk limitleri (`~/.gitarc/queue-limits.json`).
// Varsayılan 20 / 20: mevcut davranış hiç değişmez; büyük depolarda kullanıcı proje başına artırabilir.
const (
	defaultQueueFetchLimit = 20
	defaultQueueBatchSize  = 20
)

var (
	allowedQueueFetchLimits = map[int]bool{20: true, 30: true, 50: true, 100: true}
	allowedQueueBatchSizes  = map[int]bool{10: true, 20: true, 30: true, 50: true, 100: true}
)

// QueueLimits holds per-project PR/branch fetch and queue batch planning limits.
type QueueLimits struct {
	FetchLimit int `json:"fetchLimit"`
	BatchSize  int `json:"batchSize"`
}

func defaultQueueLimits() QueueLimits {
	return QueueLimits{
		FetchLimit: defaultQueueFetchLimit,
		BatchSize:  defaultQueueBatchSize,
	}
}

func queueLimitsFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".gitarc")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "queue-limits.json"), nil
}

func loadAllQueueLimits() map[string]QueueLimits {
	out := map[string]QueueLimits{}
	p, err := queueLimitsFilePath()
	if err != nil {
		return out
	}
	if data, err := os.ReadFile(p); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

func normalizeQueueLimits(ql QueueLimits) QueueLimits {
	if !allowedQueueFetchLimits[ql.FetchLimit] {
		ql.FetchLimit = defaultQueueFetchLimit
	}
	if !allowedQueueBatchSizes[ql.BatchSize] {
		ql.BatchSize = defaultQueueBatchSize
	}
	if ql.BatchSize > ql.FetchLimit {
		ql.BatchSize = ql.FetchLimit
	}
	return ql
}

func savedQueueLimits(repoPath string) QueueLimits {
	if repoPath == "" {
		return defaultQueueLimits()
	}
	raw, ok := loadAllQueueLimits()[filepath.Clean(repoPath)]
	if !ok {
		return defaultQueueLimits()
	}
	return normalizeQueueLimits(raw)
}

func saveQueueLimits(repoPath string, ql QueueLimits) error {
	p, err := queueLimitsFilePath()
	if err != nil {
		return err
	}
	all := loadAllQueueLimits()
	key := filepath.Clean(repoPath)
	if ql.FetchLimit == defaultQueueFetchLimit && ql.BatchSize == defaultQueueBatchSize {
		delete(all, key)
	} else {
		all[key] = ql
	}
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// SetQueueLimits validates and persists per-project queue fetch/batch limits.
func (m *Manager) SetQueueLimits(fetchLimit, batchSize int) (model.CockpitSnapshot, error) {
	if m.NoProject() {
		return model.CockpitSnapshot{}, fmt.Errorf("henüz açık bir proje yok")
	}
	if !allowedQueueFetchLimits[fetchLimit] {
		return model.CockpitSnapshot{}, fmt.Errorf("geçersiz çekme limiti (%d); izin verilenler: 20, 30, 50, 100", fetchLimit)
	}
	if !allowedQueueBatchSizes[batchSize] {
		return model.CockpitSnapshot{}, fmt.Errorf("geçersiz kuyruk parti boyutu (%d); izin verilenler: 10, 20, 30, 50, 100", batchSize)
	}
	if batchSize > fetchLimit {
		batchSize = fetchLimit
	}
	ql := QueueLimits{FetchLimit: fetchLimit, BatchSize: batchSize}

	if live, ok := m.activeLiveRepo(); ok {
		if err := saveQueueLimits(live.path, ql); err != nil {
			return model.CockpitSnapshot{}, fmt.Errorf("kuyruk limitleri kaydedilemedi: %w", err)
		}
		InvalidateGHCache(live.path)
		m.recordLog("ok", "Kuyruk Limitleri", "", fmt.Sprintf("Çekme: %d · Planlama: %d", ql.FetchLimit, ql.BatchSize), "")
		return m.Snapshot()
	}

	m.mu.Lock()
	m.simRepo.queueLimits = ql
	m.recordLogLocked("ok", "Kuyruk Limitleri", "", fmt.Sprintf("Çekme: %d · Planlama: %d", ql.FetchLimit, ql.BatchSize), "")
	m.mu.Unlock()
	return m.Snapshot()
}
