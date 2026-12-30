package gitengine

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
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

// releaseCancels: çalışan release'in iptal işlevi (proje başına). releaseProgMu ile korunur.
var releaseCancels = map[string]context.CancelFunc{}

// tryBeginReleaseProgressFor starts progress tracking pinned to a specific project key,
// refusing a concurrent second release for that same project.
func (m *Manager) tryBeginReleaseProgressFor(key, version, action string, dryRun bool) error {
	if key == "" {
		key = m.releaseProgressKey()
	}
	releaseProgMu.Lock()
	defer releaseProgMu.Unlock()
	if p := releaseProgState[key]; p != nil && p.Running {
		return fmt.Errorf("bir release zaten çalışıyor (%s); bitmesini bekleyin ya da \"Durdur & Sil\" ile geri alın", p.Version)
	}
	releaseProgState[key] = &model.ReleaseProgress{
		Running: true,
		Version: version,
		Action:  action,
		DryRun:  dryRun,
	}
	return nil
}

// tryBeginReleaseProgress: aynı projede bir release zaten çalışıyorsa ikincisini REDDEDER (modalı kapatıp yeniden açınca düğmeye
// tekrar basılabiliyordu: iki betik aynı anda etiket/sürüm üretebilirdi). Başarılıysa ilerleme kaydı sıfırdan başlar.
func (m *Manager) tryBeginReleaseProgress(version, action string, dryRun bool) error {
	return m.tryBeginReleaseProgressFor(m.releaseProgressKey(), version, action, dryRun)
}

// setReleaseCancelFor registers the cancel function under a pinned project key.
func (m *Manager) setReleaseCancelFor(key string, cancel context.CancelFunc) {
	if key == "" {
		key = m.releaseProgressKey()
	}
	releaseProgMu.Lock()
	releaseCancels[key] = cancel
	releaseProgMu.Unlock()
}

// setReleaseCancel: çalışan release'in iptal işlevini kaydeder (finishReleaseProgress siler).
func (m *Manager) setReleaseCancel(cancel context.CancelFunc) {
	m.setReleaseCancelFor(m.releaseProgressKey(), cancel)
}

// cancelRunningRelease: çalışan release betiğini/işlemini iptal eder (bağlam iptali betik sürecini sonlandırır). Çalışan yoksa false.
func (m *Manager) cancelRunningRelease() (version string, was bool) {
	key := m.releaseProgressKey()
	releaseProgMu.Lock()
	p := releaseProgState[key]
	cancel := releaseCancels[key]
	releaseProgMu.Unlock()
	if p == nil || !p.Running {
		return "", false
	}
	if cancel != nil {
		cancel()
	}
	return p.Version, true
}

func (m *Manager) addReleaseStepFor(key, text, state string) {
	if key == "" {
		key = m.releaseProgressKey()
	}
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

func (m *Manager) addReleaseStep(text, state string) {
	m.addReleaseStepFor(m.releaseProgressKey(), text, state)
}

func (m *Manager) appendReleaseLogLineFor(key, line string) {
	if key == "" {
		key = m.releaseProgressKey()
	}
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
			m.addReleaseStepFor(key, stepText, "running")
		}
		return
	}
	for _, prefix := range []string{"==> ", "=== ", "✓ ", "✔ ", "[dry-run]", "[DRY_RUN]"} {
		if strings.HasPrefix(clean, prefix) {
			st := "running"
			if strings.HasPrefix(clean, "✓ ") || strings.HasPrefix(clean, "✔ ") {
				st = "ok"
			}
			m.addReleaseStepFor(key, strings.TrimSpace(strings.TrimPrefix(clean, "==> ")), st)
			return
		}
	}
	if strings.HasPrefix(clean, "[") && strings.Contains(clean, "/") && strings.Index(clean, "]") > 2 && strings.Index(clean, "]") <= 8 {
		m.addReleaseStepFor(key, clean, "running")
	}
}

func (m *Manager) appendReleaseLogLine(line string) {
	m.appendReleaseLogLineFor(m.releaseProgressKey(), line)
}

func (m *Manager) finishReleaseProgressFor(key string, err error) {
	if key == "" {
		key = m.releaseProgressKey()
	}
	releaseProgMu.Lock()
	delete(releaseCancels, key)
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

func (m *Manager) finishReleaseProgress(err error) {
	m.finishReleaseProgressFor(m.releaseProgressKey(), err)
}

// runCmdStreaming executes cmd while forwarding stdout+stderr lines to onLine in real time.
func runCmdStreaming(ctx context.Context, cmd *exec.Cmd, onLine func(string)) (string, error) {
	bin := filepath.Base(cmd.Path)
	var cmdArgs []string
	if len(cmd.Args) > 1 {
		cmdArgs = cmd.Args[1:]
	}
	done := beginActivity(cmd.Dir, bin, cmdArgs)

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
		done(1, err)
		return "", err
	}
	waitErr := cmd.Wait()
	_ = pw.Close()
	scanWG.Wait()
	_ = pr.Close()
	exitCode := 0
	if waitErr != nil {
		exitCode = 1
		if ee, ok := waitErr.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		}
	}
	done(exitCode, waitErr)
	return buf.String(), waitErr
}
