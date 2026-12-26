package main

import (
	"net/http"

	"gitarc/internal/model"
)

func (a *App) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET bekleniyor")
		return
	}
	snap, err := a.mgr.Snapshot()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleSwitchRepo(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RepoID string `json:"repoId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.SwitchRepo(req.RepoID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleAddProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.AddProject(req.Path, req.Name)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleRemoveProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RepoID string `json:"repoId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.RemoveProject(req.RepoID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleSetBaseBranch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Branch string `json:"branch"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.SetBaseBranch(req.Branch)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleSyncSpine(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	snap, err := a.mgr.SyncSpine()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handlePushSpine(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	snap, err := a.mgr.PushSpine()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleProtectBranch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profile string   `json:"profile"`
		Checks  []string `json:"checks"`
		Confirm string   `json:"confirm"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.ApplyProtection(req.Profile, req.Checks, req.Confirm)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// handleProtectionPlan: koruma profilinin ne değiştireceğini döndürür; hiçbir şey uygulamaz.
func (a *App) handleProtectionPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Profile string   `json:"profile"`
		Checks  []string `json:"checks"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.ProtectionPlan(req.Profile, req.Checks)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (a *App) handleResetSimulation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	writeJSON(w, http.StatusOK, a.mgr.ResetSimulation())
}

func (a *App) handleReleasePlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
		Action  string `json:"action"`
		Channel string `json:"channel"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.ReleasePlanChannel(req.Version, req.Action, req.Channel)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (a *App) handleReleaseApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string            `json:"version"`
		Action  string            `json:"action"`
		Notes   string            `json:"notes"`
		Confirm string            `json:"confirm"`
		Channel string            `json:"channel"`
		Params  map[string]string `json:"params"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	res, err := a.mgr.ApplyReleaseChannel(req.Version, req.Action, req.Notes, req.Confirm, req.Channel, req.Params)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleReleaseConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config model.ReleaseConfig `json:"config"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.SaveReleaseConfig(req.Config)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (a *App) handleReleaseProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET bekleniyor")
		return
	}
	writeJSON(w, http.StatusOK, a.mgr.ReleaseProgress())
}

// handleReleaseSetupPlan: aktif repo için salt okunur Release kurulum planı (şablon dosyaları + AI promptu).
func (a *App) handleReleaseSetupPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Stack string `json:"stack"`
		Style string `json:"style"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.ReleaseSetupPlan(req.Stack, req.Style)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleReleaseSetupApply: parmak iziyle doğrulanan Release şablon dosyalarını oluşturur/günceller.
func (a *App) handleReleaseSetupApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Stack   string `json:"stack"`
		Style   string `json:"style"`
		Confirm string `json:"confirm"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	res, err := a.mgr.ApplyReleaseSetup(req.Stack, req.Style, req.Confirm)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleLocalTestPlan: aktif repo için salt okunur yerel test & kurulum planı.
func (a *App) handleLocalTestPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Stack  string `json:"stack"`
		Preset string `json:"preset"`
		Branch string `json:"branch"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.LocalTestPlan(req.Stack, req.Preset, req.Branch)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleLocalTestConfig: .gitarc.json içindeki yalnızca localTest bölümünü günceller.
func (a *App) handleLocalTestConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config model.LocalTestConfig `json:"config"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.SaveLocalTestConfig(req.Config)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleLocalTestSetupApply: parmak iziyle doğrulanan localTest şablon dosyalarını oluşturur.
func (a *App) handleLocalTestSetupApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Stack   string `json:"stack"`
		Confirm string `json:"confirm"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	res, err := a.mgr.ApplyLocalTestSetup(req.Stack, req.Confirm)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleLocalTestStart: parmak izi doğrulanan yerel test / canlı deneme betiğini başlatır.
func (a *App) handleLocalTestStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Preset  string            `json:"preset"`
		Branch  string            `json:"branch"`
		Confirm string            `json:"confirm"`
		Params  map[string]string `json:"params"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	prog, err := a.mgr.StartLocalTest(req.Preset, req.Branch, req.Confirm, req.Params)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, prog)
}

// handleLocalTestStop: aktif projede çalışan yerel test betiğini durdurur.
func (a *App) handleLocalTestStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	prog, err := a.mgr.StopLocalTest()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, prog)
}

// handleLocalTestProgress: aktif projenin canlı yerel test ilerleme/log özetini döner.
func (a *App) handleLocalTestProgress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET bekleniyor")
		return
	}
	writeJSON(w, http.StatusOK, a.mgr.LocalTestProgress())
}

func (a *App) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.CreateChannel(req.Name)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// handleReleaseRollbackPlan: "Durdur & Sil" planı (SALT OKUNUR): etiket, taslak sürüm ve süren koşular.
func (a *App) handleReleaseRollbackPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.ReleaseRollbackPlan(req.Version)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleReleaseRollback: planı uygular (süren koşuları durdurur; taslak sürüm ve etiketi siler). Yalnızca planın parmak iziyle (confirm).
func (a *App) handleReleaseRollback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
		Confirm string `json:"confirm"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	res, err := a.mgr.ReleaseRollback(req.Version, req.Confirm)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleDashboard: tüm kayıtlı projelerin hızlı özet panosu (GET; yerel git + önbellekli GitHub verisi).
func (a *App) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET bekleniyor")
		return
	}
	snap, err := a.mgr.DashboardOverview()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// handleDashboardRefresh: tek bir projenin GitHub önbelleğini etkin projeyi değiştirmeden tazeler (POST).
func (a *App) handleDashboardRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RepoID string `json:"repoId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.RefreshDashboardRepo(req.RepoID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}
