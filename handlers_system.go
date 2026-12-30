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

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	switch runtime.GOOS {
	case "darwin":
		cmd := exec.CommandContext(ctx, "osascript", "-e", `POSIX path of (choose folder with prompt "GitArc için Git Deposu / Proje Klasörünü Seçin:")`)
		out, e := cmd.Output()
		if e == nil {
			selectedPath = strings.TrimSpace(string(out))
		} else {
			err = e
		}
	case "linux":
		cmd := exec.CommandContext(ctx, "zenity", "--file-selection", "--directory", "--title=GitArc için Git Proje Klasörünü Seçin")
		out, e := cmd.Output()
		if e == nil {
			selectedPath = strings.TrimSpace(string(out))
		} else {
			err = e
		}
	case "windows":
		psScript := `Add-Type -AssemblyName System.Windows.Forms; $f = New-Object System.Windows.Forms.FolderBrowserDialog; $f.Description = 'GitArc proje klasorunu secin'; if($f.ShowDialog() -eq 'OK'){ $f.SelectedPath }`
		cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-STA", "-Command", psScript)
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

func (a *App) handleSystemActivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET bekleniyor")
		return
	}
	writeJSON(w, http.StatusOK, a.mgr.ActivitySnapshot())
}

func (a *App) handleSystemActivityClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	writeJSON(w, http.StatusOK, a.mgr.ResetActivity())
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

func (a *App) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]string{"channel": a.mgr.UpdateChannel()})
		return
	}
	var req struct {
		Channel string `json:"channel"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	ch, err := a.mgr.SetUpdateChannel(req.Channel)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"channel": ch})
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
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	if target == "" {
		target = "claude"
	}
	writeJSON(w, http.StatusOK, map[string]any{"skills": a.mgr.SkillsStatusFor(target), "target": target, "teamMode": a.mgr.IsTeamMode()})
}

// handleSkillInstall: skill'i ~/.claude/skills altına yazar. Yalnızca ad alınır; hedef yol sunucuda sabittir.
func (a *App) handleSkillInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Target    string `json:"target"`
		Overwrite bool   `json:"overwrite"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	info, err := a.mgr.InstallSkillFor(req.Target, req.Name, req.Overwrite)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func validateSafeGoTestArgs(raw string) ([]string, error) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) < 2 || len(fields) > 8 || fields[0] != "go" || fields[1] != "test" {
		return nil, fmt.Errorf("yalnızca güvenli 'go test ...' komutlarına izin verilir")
	}
	safeNoVal := map[string]bool{"-v": true, "-race": true, "-short": true, "-cover": true, "-failfast": true}
	safeWithVal := map[string]bool{"-run": true, "-count": true, "-timeout": true}
	args := []string{"test"}
	for i := 2; i < len(fields); i++ {
		tok := fields[i]
		if strings.HasPrefix(tok, "-") {
			if safeNoVal[tok] {
				args = append(args, tok)
				continue
			}
			if eq := strings.IndexByte(tok, '='); eq > 0 {
				flagName := tok[:eq]
				val := tok[eq+1:]
				if !safeWithVal[flagName] || val == "" || strings.HasPrefix(val, "-") {
					return nil, fmt.Errorf("izin verilmeyen go test bayrağı: %s", tok)
				}
				args = append(args, tok)
				continue
			}
			if safeWithVal[tok] && i+1 < len(fields) && !strings.HasPrefix(fields[i+1], "-") {
				args = append(args, tok, fields[i+1])
				i++
				continue
			}
			return nil, fmt.Errorf("izin verilmeyen go test bayrağı: %s", tok)
		}
		if !isSafeGoTestPackageArg(tok) {
			return nil, fmt.Errorf("geçersiz paket yolu: %s", tok)
		}
		args = append(args, tok)
	}
	return args, nil
}

func isSafeGoTestPackageArg(tok string) bool {
	if tok == "" || tok == "..." {
		return false
	}
	if strings.HasPrefix(tok, "/") || strings.HasPrefix(tok, "\\") || strings.ContainsAny(tok, "\\:") {
		return false
	}
	for i := 0; i < len(tok); i++ {
		c := tok[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '/' || c == '-') {
			return false
		}
	}
	base := strings.TrimSuffix(tok, "/...")
	if base == "" {
		return false
	}
	for _, seg := range strings.Split(base, "/") {
		if seg == ".." || strings.Contains(seg, "..") {
			return false
		}
	}
	return true
}

func (a *App) handleRunLocalTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cmd string `json:"cmd"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	if a.mgr.IsTeamMode() {
		writeJSONError(w, http.StatusForbidden, "Team Server modunda yerel test komutu çalıştırılamaz")
		return
	}
	snap, err := a.mgr.Snapshot()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	if snap.Repo.Mode == "live" {
		args, valErr := validateSafeGoTestArgs(req.Cmd)
		if valErr != nil {
			writeJSONError(w, http.StatusBadRequest, valErr.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir = snap.Repo.Path
		var buf bytes.Buffer
		cmd.Stdout = &buf
		cmd.Stderr = &buf
		runErr := cmd.Run()
		out := fmt.Sprintf("$ go %s\n%s", strings.Join(args, " "), buf.String())
		if runErr != nil {
			out += fmt.Sprintf("\nexit: %v", runErr)
		}
		writeJSON(w, http.StatusOK, map[string]string{"output": out})
		return
	}

	simOut := fmt.Sprintf("$ %s\n=== RUN   TestShellGoldCompare\n    compare_test.go:118: golden output mismatch on key 'hardening_pve_apply': got \"true\", want \"false\"\n--- FAIL: TestShellGoldCompare (0.41s)\nFAIL\tkeylab/internal/shellgold\t0.431s", req.Cmd)
	writeJSON(w, http.StatusOK, map[string]string{"output": simOut})
}
