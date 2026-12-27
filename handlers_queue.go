package main

import (
	"net/http"
	"strings"

	"gitarc/internal/model"
)

// handleBranchUpdatePlan: PR dalının ana dala göre güncellenmesinin SALT OKUNUR planı.
func (a *App) handleBranchUpdatePlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.BranchUpdatePlan(req.BranchID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleBranchUpdate: planı uygular (uzak PR dalına PUSH eder); yalnızca planın parmak iziyle (confirm) çalışır.
func (a *App) handleBranchUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
		Confirm  string `json:"confirm"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.UpdateBranchFromBase(req.BranchID, req.Confirm)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// handleQueueStepPlan: kuyruğun bir dalı için sıradaki adımın (güncelle / birleştir / bekle / engel) SALT OKUNUR planı.
func (a *App) handleQueueStepPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.QueueStepPlan(req.BranchID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleQueueStep: planın TEK adımını uygular (uzak PR dalına push ya da PR birleştirme); yalnızca planın parmak iziyle çalışır.
func (a *App) handleQueueStep(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
		Confirm  string `json:"confirm"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.QueueStepApply(req.BranchID, req.Confirm)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// handleQueueRunPlan: kuyruğu OTOMATİK çalıştırmanın SALT OKUNUR planı (yalnızca sorunsuz önek; ilk sorunda durur).
func (a *App) handleQueueRunPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchIDs []string `json:"branchIds"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.QueueRunPlan(req.BranchIDs)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleQueueRunStart: onaylanan planı arka planda çalıştırır; yalnızca planın parmak iziyle (confirm) başlar.
func (a *App) handleQueueRunStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchIDs []string `json:"branchIds"`
		Confirm   string   `json:"confirm"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	run, err := a.mgr.StartQueueRun(req.BranchIDs, req.Confirm)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run)
}

// handleQueueRunStop: çalışan koşuyu durdurur (güvenliği artırır; her zaman serbest).
func (a *App) handleQueueRunStop(w http.ResponseWriter, r *http.Request) {
	var req struct{}
	if !decodePOST(w, r, &req) {
		return
	}
	run, err := a.mgr.StopQueueRun()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run)
}

// handleQueueRunStatus: etkin projenin son koşusu (yoksa null).
func (a *App) handleQueueRunStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "GET bekleniyor")
		return
	}
	run, err := a.mgr.QueueRunStatus()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, run)
}

// handleQueuePlan: seçilen dalların sırayla main'e birleşmesinin SALT OKUNUR planı (boş liste = tüm açık PR'lar).
func (a *App) handleQueuePlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchIDs []string `json:"branchIds"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.QueuePlan(req.BranchIDs)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleSetQueueLimits: proje başına kuyruk çekme ve planlama parti boyutlarını günceller.
func (a *App) handleSetQueueLimits(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FetchLimit int `json:"fetchLimit"`
		BatchSize  int `json:"batchSize"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.SetQueueLimits(req.FetchLimit, req.BatchSize)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// handlePublishPlan: "Toplu yayınla" planı (SALT OKUNUR). branchIds boşsa tüm yayınlanabilir yerel dallar.
func (a *App) handlePublishPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchIDs []string `json:"branchIds"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.PublishPlan(req.BranchIDs)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handlePublishRun: planı yürütür (her dalı pushla, PR yoksa aç, istenirse kuyruk koşusunu başlat). confirm = planın parmak izi.
func (a *App) handlePublishRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchIDs  []string `json:"branchIds"`
		Confirm    string   `json:"confirm"`
		Mode       string   `json:"mode"`
		StartQueue bool     `json:"startQueue"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		if req.StartQueue {
			mode = "batch_queue"
		} else {
			mode = "pr_only"
		}
	}
	res, err := a.mgr.PublishRunWithMode(req.BranchIDs, req.Confirm, mode)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleFastMergePlan: yalnızca zorunlu kontrolleri denetleyen SALT OKUNUR hızlı birleştirme planı.
func (a *App) handleFastMergePlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BaseBranch string `json:"baseBranch"`
		PRNumbers  []int  `json:"prNumbers"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	plan, err := a.mgr.FastMergePlan(model.FastMergeOptions{
		BaseBranch: strings.TrimSpace(req.BaseBranch),
		PRNumbers:  req.PRNumbers,
	})
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

// handleFastMergeRun: plan parmak izi uyuşuyorsa birleştirilebilir PR'ları dal güncellemeden/CI beklemeden sırayla birleştirir.
func (a *App) handleFastMergeRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BaseBranch   string `json:"baseBranch"`
		PRNumbers    []int  `json:"prNumbers"`
		DeleteBranch bool   `json:"deleteBranch"`
		Confirm      string `json:"confirm"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	confirm := strings.TrimSpace(req.Confirm)
	if confirm == "" {
		writeJSONError(w, http.StatusBadRequest, "plan parmak izi (confirm) zorunludur")
		return
	}
	res, err := a.mgr.FastMergeRun(model.FastMergeOptions{
		BaseBranch:   strings.TrimSpace(req.BaseBranch),
		PRNumbers:    req.PRNumbers,
		DeleteBranch: req.DeleteBranch,
	}, confirm)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleBranchCompare: iki dalın (ray) SALT OKUNUR karşılaştırması: hangi commit'ler ve hangi içerik farklı.
func (a *App) handleBranchCompare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Base string `json:"base"`
		Head string `json:"head"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	res, err := a.mgr.CompareBranches(req.Base, req.Head)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
