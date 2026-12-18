package gitengine

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"gitarc/internal/model"
)

var (
	releaseProgMu    sync.RWMutex
	releaseProgState = map[string]*model.ReleaseProgress{}
)

func (m *Manager) releaseProgressKey() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.activeRepoID != "" {
		return m.activeRepoID
	}
	return "default"
}

// ReleaseProgress returns a snapshot of the active project's live release execution progress.
func (m *Manager) ReleaseProgress() model.ReleaseProgress {
	key := m.releaseProgressKey()
	releaseProgMu.RLock()
	defer releaseProgMu.RUnlock()
	p, ok := releaseProgState[key]
	if !ok || p == nil {
		return model.ReleaseProgress{}
	}
	cp := *p
	cp.Steps = append([]model.ReleaseProgressStep(nil), p.Steps...)
	cp.LogLines = append([]string(nil), p.LogLines...)
	return cp
}

func (m *Manager) beginReleaseProgress(version, action string, dryRun bool) {
	key := m.releaseProgressKey()
	releaseProgMu.Lock()
	releaseProgState[key] = &model.ReleaseProgress{
		Running: true,
		Version: version,
		Action:  action,
		DryRun:  dryRun,
	}
	releaseProgMu.Unlock()
}

func (m *Manager) addReleaseStep(text, state string) {
	key := m.releaseProgressKey()
	now := time.Now().Format("15:04:05")
	releaseProgMu.Lock()
	p := releaseProgState[key]
	if p != nil {
		// Mark any previous "running" step as "ok" when advancing to the next step
		if state == "running" || state == "ok" {
			for i := range p.Steps {
				if p.Steps[i].State == "running" {
					p.Steps[i].State = "ok"
				}
			}
		}
		p.Steps = append(p.Steps, model.ReleaseProgressStep{
			Time:  now,
			Text:  strings.TrimSpace(text),
			State: state,
		})
	}
	releaseProgMu.Unlock()
}

func (m *Manager) appendReleaseLogLine(line string) {
	key := m.releaseProgressKey()
	trimmed := strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(trimmed) == "" {
		return
	}
	releaseProgMu.Lock()
	p := releaseProgState[key]
	if p != nil {
		p.LogLines = append(p.LogLines, trimmed)
		if len(p.LogLines) > 250 {
			p.LogLines = p.LogLines[len(p.LogLines)-250:]
		}
	}
	releaseProgMu.Unlock()

	// Promote notable progress lines into live checklist steps
	clean := strings.TrimSpace(trimmed)
	if strings.HasPrefix(clean, "::step::") {
		if stepText := strings.TrimSpace(strings.TrimPrefix(clean, "::step::")); stepText != "" {
			m.addReleaseStep(stepText, "running")
		}
		return
	}
	for _, prefix := range []string{"==> ", "=== ", "✓ ", "✔ ", "[dry-run]", "[DRY_RUN]"} {
		if strings.HasPrefix(clean, prefix) {
			st := "running"
			if strings.HasPrefix(clean, "✓ ") || strings.HasPrefix(clean, "✔ ") {
				st = "ok"
			}
			m.addReleaseStep(strings.TrimSpace(strings.TrimPrefix(clean, "==> ")), st)
			return
		}
	}
	if strings.HasPrefix(clean, "[") && strings.Contains(clean, "/") && strings.Index(clean, "]") > 2 && strings.Index(clean, "]") <= 8 {
		m.addReleaseStep(clean, "running")
	}
}

func (m *Manager) finishReleaseProgress(err error) {
	key := m.releaseProgressKey()
	releaseProgMu.Lock()
	p := releaseProgState[key]
	if p != nil {
		p.Running = false
		p.Done = true
		if err != nil {
			p.Error = err.Error()
			for i := range p.Steps {
				if p.Steps[i].State == "running" {
					p.Steps[i].State = "error"
				}
			}
		} else {
			for i := range p.Steps {
				if p.Steps[i].State == "running" {
					p.Steps[i].State = "ok"
				}
			}
		}
	}
	releaseProgMu.Unlock()
}

// runCmdStreaming executes cmd while forwarding stdout+stderr lines to onLine in real time.
func runCmdStreaming(ctx context.Context, cmd *exec.Cmd, onLine func(string)) (string, error) {
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw

	var buf bytes.Buffer
	var scanWG sync.WaitGroup
	scanWG.Add(1)
	go func() {
		defer scanWG.Done()
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 0, 16*1024), 512*1024)
		for sc.Scan() {
			line := sc.Text()
			buf.WriteString(line)
			buf.WriteByte('\n')
			if onLine != nil {
				onLine(line)
			}
		}
		_, _ = io.Copy(&buf, pr)
	}()

	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		scanWG.Wait()
		return "", err
	}
	waitErr := cmd.Wait()
	_ = pw.Close()
	scanWG.Wait()
	_ = pr.Close()
	return buf.String(), waitErr
}
