package main

import (
	"net/http"
)

func (a *App) handleDiscardWorkingTree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	snap, err := a.mgr.DiscardWorkingTree()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleCreateBranch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		Hemisphere string `json:"hemisphere"`
		FromSHA    string `json:"fromSha"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.CreateBranch(req.Name, req.Hemisphere, req.FromSHA)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleCheckoutBranch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.CheckoutBranch(req.BranchID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleMergeBranch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
		Strategy string `json:"strategy"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.MergeBranch(req.BranchID, req.Strategy)
	if err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleEditPR(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
		Title    string `json:"title"`
		Body     string `json:"body"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.UpdatePRMeta(req.BranchID, req.Title, req.Body)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleAmendCommit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
		Message  string `json:"message"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.AmendLastCommit(req.BranchID, req.Message)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleRerunFailedCI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RunID    string `json:"runId"`
		URL      string `json:"url"`
		BranchID string `json:"branchId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	target := req.RunID
	if target == "" {
		target = req.URL
	}
	snap, err := a.mgr.RerunFailedCI(target, req.BranchID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handlePromoteBranch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
		Title    string `json:"title"`
		Body     string `json:"body"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.PromoteBranchWithMeta(req.BranchID, req.Title, req.Body)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleCommitWorkingTree(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchName string   `json:"branchName"`
		CommitMsg  string   `json:"commitMsg"`
		PRTitle    string   `json:"prTitle"`
		PRBody     string   `json:"prBody"`
		PushAndPR  bool     `json:"pushAndPr"`
		Files      []string `json:"files,omitempty"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.CommitWorkingTree(req.BranchName, req.CommitMsg, req.PRTitle, req.PRBody, req.PushAndPR, req.Files)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleDiffStat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "yalnızca GET veya POST desteklenir")
		return
	}
	stat, err := a.mgr.GetDiffStat()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stat)
}

func (a *App) handleGetDiff(w http.ResponseWriter, r *http.Request) {
	var target, diffType string
	if r.Method == http.MethodPost {
		var req struct {
			Target string `json:"target"`
			Type   string `json:"type"`
		}
		if !decodePOST(w, r, &req) {
			return
		}
		target = req.Target
		diffType = req.Type
	} else {
		target = r.URL.Query().Get("target")
		diffType = r.URL.Query().Get("type")
	}
	diff, err := a.mgr.GetDiff(target, diffType)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (a *App) handleDropStash(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ref string `json:"ref"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.DropStash(req.Ref)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleDismissProposal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	snap, err := a.mgr.DismissProposal()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleApproveProposal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProposalID string `json:"proposalId"`
		BranchName string `json:"branchName"`
		Message    string `json:"message"`
		PRTitle    string `json:"prTitle"`
		PRBody     string `json:"prBody"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.ApproveProposal(req.ProposalID, req.BranchName, req.Message, req.PRTitle, req.PRBody)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleInspectConflict(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID       string   `json:"branchId"`
		PriorBranchIDs []string `json:"priorBranchIds"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	payload, err := a.mgr.InspectConflictStudioWithPriors(req.BranchID, req.PriorBranchIDs)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (a *App) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID    string            `json:"branchId"`
		Strategy    string            `json:"strategy"`
		CustomFiles map[string]string `json:"customFiles"`
		// FileStrategies: dosya yolu → union|ours|theirs|custom. Listede olmayan dosyalar Strategy'yi kullanır.
		FileStrategies map[string]string `json:"fileStrategies"`
		RunVet         *bool             `json:"runVet"`
		PriorBranchIDs []string          `json:"priorBranchIds"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	runVet := true
	if req.RunVet != nil {
		runVet = *req.RunVet
	}
	snap, err := a.mgr.ResolveBranchConflictFilesWithPriors(req.BranchID, req.Strategy, req.FileStrategies, req.CustomFiles, runVet, req.PriorBranchIDs)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleFixCI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.FixCI(req.BranchID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handleDeleteBranch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BranchID string `json:"branchId"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	snap, err := a.mgr.DeleteBranch(req.BranchID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (a *App) handlePruneGone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "POST bekleniyor")
		return
	}
	snap, removed, err := a.mgr.PruneGone()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"snapshot": snap,
		"removed":  removed,
	})
}

// handleCheckDetails: tek bir CI kontrolünün adımları ve günlüğü (SALT OKUNUR); GitHub'a gitmeden uygulamada gösterilir.
func (a *App) handleCheckDetails(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL string `json:"url"`
	}
	if !decodePOST(w, r, &req) {
		return
	}
	res, err := a.mgr.CheckDetails(req.URL)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
