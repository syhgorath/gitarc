package gitengine

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gitarc/internal/model"
)

func (m *Manager) recordLogLocked(level, action, branch, message, detail string) {
	if m.parent != nil { // sabitlenmiş kopya: kaydı ana Yönetici'ye, KENDİ projesinin kimliğiyle ilet (ana etkin proje başka olabilir)
		m.parent.recordLogFor(m.activeRepoID, level, action, branch, message, detail)
		return
	}
	m.recordLogForLocked(m.activeRepoID, level, action, branch, message, detail)
}

// recordLogForLocked: kaydı BELİRLİ bir projeye yazar (arka plan işleri etkin proje değiştikten sonra da kendi projesine yazsın).
func (m *Manager) recordLogForLocked(repoID, level, action, branch, message, detail string) {
	m.logSeq++
	entry := model.ActionLogEntry{
		ID:        fmt.Sprintf("log-%d", m.logSeq),
		Timestamp: time.Now().Format("15:04:05"),
		Level:     level,
		Action:    action,
		Branch:    branch,
		Message:   strings.TrimSpace(message),
		Detail:    strings.TrimSpace(detail),
		RepoID:    repoID,
	}
	m.logs = append([]model.ActionLogEntry{entry}, m.logs...)
	m.logs = trimLogs(m.logs)
	_ = persistSavedLogs(m.logs)
}

func (m *Manager) recordLogFor(repoID, level, action, branch, message, detail string) {
	m.mu.Lock()
	m.recordLogForLocked(repoID, level, action, branch, message, detail)
	m.mu.Unlock()
}

func (m *Manager) recordLog(level, action, branch, message, detail string) {
	m.mu.Lock()
	m.recordLogLocked(level, action, branch, message, detail)
	m.mu.Unlock()
}

func (m *Manager) logLiveOutcome(action, branch, okMsg string, snap model.CockpitSnapshot, err error) (model.CockpitSnapshot, error) {
	if err != nil {
		level := "error"
		if errors.Is(err, errMergePolicyBlocked) || errors.Is(err, errBranchGone) {
			level = "info" // beklenen ön koşul (CI bitmedi): hata kartı çıkarma
		}
		m.recordLog(level, action, branch, err.Error(), "")
		return snap, err
	}
	m.recordLog("ok", action, branch, okMsg, "")
	snap.Logs = m.recentLogs()
	return snap, nil
}

// visibleLogLocked: kayıt etkin projeye mi ait (ya da eski, projesiz bir kayıt mı).
func (m *Manager) visibleLogLocked(e model.ActionLogEntry) bool {
	return e.RepoID == "" || e.RepoID == m.activeRepoID
}

// recentLogsLocked: etkin projenin (ve eski projesiz) en yeni kayıtları; her proje için en fazla maxVisibleLogs.
func (m *Manager) recentLogsLocked() []model.ActionLogEntry {
	var out []model.ActionLogEntry
	for _, e := range m.logs {
		if !m.visibleLogLocked(e) {
			continue
		}
		out = append(out, e)
		if len(out) >= maxVisibleLogs {
			break
		}
	}
	return out
}

func (m *Manager) recentLogs() []model.ActionLogEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.recentLogsLocked()
}

// AuditLogs: denetim günlüğü (MCP). repoID: "" = etkin proje, "all" = tüm projeler, aksi halde o proje. Her kayıt proje kimliği VE adıyla
// döner. repoID'si olmayan eski kayıtlar ("bilinmiyor": hangi projeye ait olduğu bilinmez) varsayılanda (yalnızca etkin proje) ve belirli bir
// projede GİZLENİR ve sayısı döner; yalnızca "all" ile görünür (RepoID "bilinmiyor" yazılır). limit<=0: 25.
func (m *Manager) AuditLogs(repoID string, limit int) (logs []model.ActionLogEntry, scopeID string, hiddenUnknown int) {
	if limit <= 0 {
		limit = 25
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := map[string]string{}
	for _, o := range m.repoOptionsLocked() {
		names[o.ID] = o.Name
	}
	scopeID = strings.TrimSpace(repoID)
	if scopeID == "" {
		scopeID = m.activeRepoID
	}
	out := []model.ActionLogEntry{}
	for _, e := range m.logs {
		if e.RepoID == "" {
			if scopeID == "all" && len(out) < limit {
				e.RepoID, e.RepoName = "bilinmiyor", "bilinmiyor"
				out = append(out, e)
			} else if scopeID != "all" {
				hiddenUnknown++
			}
			continue
		}
		if scopeID != "all" && e.RepoID != scopeID {
			continue
		}
		if len(out) >= limit {
			continue
		}
		if n, ok := names[e.RepoID]; ok {
			e.RepoName = n
		} else {
			e.RepoName = e.RepoID // proje artık listede değil: kimliği göster
		}
		out = append(out, e)
	}
	return out, scopeID, hiddenUnknown
}

// ClearLogs empties the in-memory cockpit operation/error log buffer and clears the persistent file.
func (m *Manager) ClearLogs() (model.CockpitSnapshot, error) {
	m.mu.Lock()
	// Yalnızca görünen (etkin projenin) kayıtlar silinir; başka projelerin günlüğüne dokunulmaz.
	kept := m.logs[:0:0]
	for _, e := range m.logs {
		if !m.visibleLogLocked(e) {
			kept = append(kept, e)
		}
	}
	m.logs = kept
	_ = persistSavedLogs(m.logs)
	m.mu.Unlock()
	return m.Snapshot()
}
