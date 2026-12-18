package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gitarc/internal/gitengine"
)

func (a *App) handleChooseFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}

	var selectedPath string
	var err error

	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("osascript", "-e", `POSIX path of (choose folder with prompt "GitArc için Git Deposu / Proje Klasörünü Seçin:")`)
		out, e := cmd.Output()
		if e == nil {
			selectedPath = strings.TrimSpace(string(out))
		} else {
			err = e
		}
	case "linux":
		cmd := exec.Command("zenity", "--file-selection", "--directory", "--title=GitArc için Git Proje Klasörünü Seçin")
		out, e := cmd.Output()
		if e == nil {
			selectedPath = strings.TrimSpace(string(out))
		} else {
			err = e
		}
	case "windows":
		psScript := `Add-Type -AssemblyName System.Windows.Forms; $f = New-Object System.Windows.Forms.FolderBrowserDialog; $f.Description = 'GitArc proje klasorunu secin'; if($f.ShowDialog() -eq 'OK'){ $f.SelectedPath }`
		cmd := exec.Command("powershell", "-NoProfile", "-STA", "-Command", psScript)
		out, e := cmd.Output()
		if e == nil {
			selectedPath = strings.TrimSpace(string(out))
		} else {
			err = e
		}
	default:
		err = fmt.Errorf("otomatik klasör seçici bu işletim sisteminde desteklenmiyor")
	}

	if err != nil || selectedPath == "" {
		writeJSONError(w, http.StatusBadRequest, "Klasör seçimi iptal edildi")
		return
	}

	name := filepath.Base(selectedPath)
	writeJSON(w, http.StatusOK, map[string]string{
		"path": selectedPath,
		"name": name,
	})
}

func (a *App) handleGitStatusPing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET bekleniyor")
		return
	}
	sig := a.mgr.QuickRepoSignature()
	writeJSON(w, http.StatusOK, map[string]any{
		"sig": sig,
		"bg":  a.mgr.BackgroundVersion(),
	})
}

func (a *App) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	snap, err := a.mgr.ClearLogs()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	res, err := a.mgr.CheckForUpdates()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleUpdateApply: GitArc'ı İMZALI yeni sürüme günceller (indir → SSHSIG doğrula → ikiliyi değiştir). Yeniden başlatma kullanıcıdadır.
// POST {version: "X.Y.Z"}. Takım modunda kapalı. Koruma: guard (Host, oturum çerezi, X-Requested-With, Origin) + sürüm biçimi + imza.
func (a *App) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	ver := strings.TrimSpace(req.Version)
	if os.Getenv("GITARC_DESKTOP") == "1" && !a.mgr.IsTeamMode() && ver != "" {
		// Masaüstü (Tauri) uygulamasında yalnızca Go sidecar'ını değiştirmek .app paketini eski sürümde bırakır ve
		// açılışta ikinci kez güncelleme sorar. Doğrudan Tauri imzalı güncelleyiciyi tetikle (indir → kur → otomatik yeniden başlat).
		fmt.Println("::GITARC_TAURI_UPDATE::")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":             true,
			"desktopRestart": true,
			"from":           gitengine.AppVersion,
			"to":             ver,
		})
		return
	}
	res, err := a.mgr.ApplyUpdate(ver)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleSkills: GitArc'ın getirdiği Claude Code skill'leri ve kurulum durumu (salt okunur).
func (a *App) handleSkills(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET bekleniyor")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": a.mgr.SkillsStatus(), "teamMode": a.mgr.IsTeamMode()})
}

// handleSkillInstall: skill'i ~/.claude/skills altına yazar. Yalnızca ad alınır; hedef yol sunucuda sabittir.
func (a *App) handleSkillInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Overwrite bool   `json:"overwrite"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	info, err := a.mgr.InstallSkill(req.Name, req.Overwrite)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (a *App) handleRunLocalTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cmd string `json:"cmd"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.Snapshot()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if snap.Repo.Mode == "live" && strings.HasPrefix(strings.TrimSpace(req.Cmd), "go test ") {
		fields := strings.Fields(req.Cmd)
		if len(fields) >= 2 && len(fields) <= 8 {
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, fields[0], fields[1:]...)
			cmd.Dir = snap.Repo.Path
			var buf bytes.Buffer
			cmd.Stdout = &buf
			cmd.Stderr = &buf
			runErr := cmd.Run()
			out := fmt.Sprintf("$ %s\n%s", req.Cmd, buf.String())
			if runErr != nil {
				out += fmt.Sprintf("\nexit: %v", runErr)
			}
			writeJSON(w, http.StatusOK, map[string]string{"output": out})
			return
		}
	}

	simOut := fmt.Sprintf("$ %s\n=== RUN   TestShellGoldCompare\n    compare_test.go:118: golden output mismatch on key 'hardening_pve_apply': got \"true\", want \"false\"\n--- FAIL: TestShellGoldCompare (0.41s)\nFAIL\tkeylab/internal/shellgold\t0.431s", req.Cmd)
	writeJSON(w, http.StatusOK, map[string]string{"output": simOut})
}
