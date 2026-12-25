package gitengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"gitarc/internal/model"
)

const (
	fastMergeWarningText = "Birleşmiş hâlin testi yapılmadı, main CI'ını izleyin."
	fastMergeTimeout     = 120 * time.Second
)

// fastMergePause: her başarılı birleşme sonrası GitHub'ın mergeability'yi yeniden hesaplaması için kısa bekleme.
// Testlerde 0 yapılır.
var fastMergePause = 2 * time.Second

type ghFastMergeCheck struct {
	Name         string `json:"name"`
	Context      string `json:"context"`
	Status       string `json:"status"`
	State        string `json:"state"`
	Conclusion   string `json:"conclusion"`
	DetailsURL   string `json:"detailsUrl"`
	TargetURL    string `json:"targetUrl"`
	StartedAt    string `json:"startedAt"`
	CompletedAt  string `json:"completedAt"`
	WorkflowName string `json:"workflowName"`
}

type ghFastMergePR struct {
	Number            int                `json:"number"`
	HeadRefName       string             `json:"headRefName"`
	BaseRefName       string             `json:"baseRefName"`
	HeadRefOid        string             `json:"headRefOid"`
	Title             string             `json:"title"`
	URL               string             `json:"url"`
	IsDraft           bool               `json:"isDraft"`
	ReviewDecision    string             `json:"reviewDecision"`
	Mergeable         string             `json:"mergeable"`
	StatusCheckRollup []ghFastMergeCheck `json:"statusCheckRollup"`
}

// escapeRefSegments: dal adındaki "/" ayraçlarını koruyarak her parçayı URL-kaçırır (GitHub git/refs/heads/...).
func escapeRefSegments(branch string) string {
	parts := strings.Split(branch, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func fastMergePlanFingerprint(plan model.FastMergePlan) string {
	req := append([]string(nil), plan.RequiredChecks...)
	sort.Strings(req)
	var b strings.Builder
	b.WriteString(plan.BaseBranch)
	b.WriteByte('\x00')
	b.WriteString(plan.MergeMethod)
	b.WriteByte('\x00')
	b.WriteString(strings.Join(req, ","))
	for _, it := range plan.Items {
		b.WriteByte('\n')
		fmt.Fprintf(&b, "%d\x00%s\x00%s\x00%s\x00", it.Number, it.HeadSHA, it.Decision, it.Mergeable)
		checks := make([]string, 0, len(it.RequiredChecks))
		for _, c := range it.RequiredChecks {
			checks = append(checks, c.Name+"="+c.Status)
		}
		sort.Strings(checks)
		b.WriteString(strings.Join(checks, ","))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:8])
}

func classifyFastMergeCheck(c ghFastMergeCheck) (name, status, conclusion, detailsURL string) {
	name = strings.TrimSpace(c.Name)
	if name == "" {
		name = strings.TrimSpace(c.Context)
	}
	status, conclusion = classifyCheckStatus(c.Status, c.State, c.Conclusion)
	detailsURL = strings.TrimSpace(c.DetailsURL)
	if detailsURL == "" {
		detailsURL = strings.TrimSpace(c.TargetURL)
	}
	return name, status, conclusion, detailsURL
}

func checkTimestamp(c ghFastMergeCheck) string {
	if t := strings.TrimSpace(c.CompletedAt); t != "" {
		return t
	}
	return strings.TrimSpace(c.StartedAt)
}

func evaluateFastMergePR(pr ghFastMergePR, requiredChecks []string) model.FastMergeItem {
	type indexedCheck struct {
		check ghFastMergeCheck
		res   model.FastMergeCheckResult
		ts    string
		idx   int
	}
	byName := map[string]indexedCheck{}
	for i, raw := range pr.StatusCheckRollup {
		name, status, conc, detURL := classifyFastMergeCheck(raw)
		if name == "" {
			continue
		}
		ts := checkTimestamp(raw)
		cand := indexedCheck{
			check: raw,
			res: model.FastMergeCheckResult{
				Name:       name,
				Status:     status,
				Conclusion: conc,
				DetailsURL: detURL,
			},
			ts:  ts,
			idx: i,
		}
		if prev, exists := byName[name]; exists {
			if ts != "" && prev.ts != "" {
				if ts < prev.ts {
					continue
				}
			} else if ts == "" && prev.ts != "" {
				continue
			}
		}
		byName[name] = cand
	}

	reqSet := map[string]bool{}
	sortedReq := append([]string(nil), requiredChecks...)
	sort.Strings(sortedReq)
	reqResults := make([]model.FastMergeCheckResult, 0, len(sortedReq))
	for _, rName := range sortedReq {
		reqSet[rName] = true
		if got, ok := byName[rName]; ok {
			r := got.res
			r.Required = true
			reqResults = append(reqResults, r)
		} else {
			reqResults = append(reqResults, model.FastMergeCheckResult{
				Name:     rName,
				Status:   "MISSING",
				Required: true,
			})
		}
	}

	infoResults := []model.FastMergeCheckResult{}
	for name, got := range byName {
		if reqSet[name] || got.res.Status == "SUCCESS" {
			continue
		}
		r := got.res
		r.Required = false
		infoResults = append(infoResults, r)
	}
	sort.Slice(infoResults, func(i, j int) bool { return infoResults[i].Name < infoResults[j].Name })

	mergeable := strings.ToUpper(strings.TrimSpace(pr.Mergeable))
	if mergeable == "" {
		mergeable = "UNKNOWN"
	}

	item := model.FastMergeItem{
		Number:         pr.Number,
		Branch:         pr.HeadRefName,
		Title:          pr.Title,
		URL:            pr.URL,
		HeadSHA:        pr.HeadRefOid,
		Mergeable:      mergeable,
		Draft:          pr.IsDraft,
		ReviewDecision: strings.ToUpper(strings.TrimSpace(pr.ReviewDecision)),
		RequiredChecks: reqResults,
		InfoChecks:     infoResults,
	}

	skip := func(reason string) model.FastMergeItem {
		item.Decision = "skipped"
		item.Reason = reason
		return item
	}

	switch {
	case item.Draft:
		return skip("PR taslak (draft)")
	case item.Mergeable == "CONFLICTING":
		return skip("çakışma var (CONFLICTING)")
	case item.Mergeable == "UNKNOWN":
		return skip("GitHub mergeability henüz hesaplanmadı (UNKNOWN); biraz sonra planı yenileyin")
	case item.ReviewDecision == "CHANGES_REQUESTED":
		return skip("incelemede değişiklik istendi (CHANGES_REQUESTED)")
	case item.ReviewDecision == "REVIEW_REQUIRED":
		return skip("inceleme onayı gerekli (REVIEW_REQUIRED)")
	}

	var bad []string
	for _, rc := range reqResults {
		if rc.Status != "SUCCESS" {
			bad = append(bad, fmt.Sprintf("%s: %s", rc.Name, rc.Status))
		}
	}
	if len(bad) > 0 {
		return skip("zorunlu kontrol hazır değil: " + strings.Join(bad, "; "))
	}

	item.Decision = "mergeable"
	item.Reason = "tüm zorunlu kontroller başarılı, çakışma yok"
	if len(infoResults) > 0 {
		notes := make([]string, 0, len(infoResults))
		for _, ic := range infoResults {
			notes = append(notes, fmt.Sprintf("%s=%s", ic.Name, ic.Status))
		}
		item.Reason += "; bilgi (engellemez): " + strings.Join(notes, ", ")
	}
	return item
}

func fetchRepoMergeMethod(ctx context.Context, repoPath string) string {
	out, _, err := runGH(ctx, repoPath, "", "api", "repos/:owner/:repo")
	if err != nil {
		return "merge"
	}
	var meta struct {
		AllowMergeCommit *bool `json:"allow_merge_commit"`
		AllowSquashMerge *bool `json:"allow_squash_merge"`
		AllowRebaseMerge *bool `json:"allow_rebase_merge"`
	}
	if json.Unmarshal([]byte(out), &meta) != nil {
		return "merge"
	}
	if meta.AllowMergeCommit != nil && *meta.AllowMergeCommit {
		return "merge"
	}
	if meta.AllowSquashMerge != nil && *meta.AllowSquashMerge {
		return "squash"
	}
	if meta.AllowRebaseMerge != nil && *meta.AllowRebaseMerge {
		return "rebase"
	}
	return "merge"
}

// FastMergePlan: salt okunur hızlı birleştirme planı üretir.
// Mevcut Merge Kuyruğu'na dokunmaz; yalnızca zorunlu kontrolleri (ruleset + klasik koruma) değerlendirir.
func (m *Manager) FastMergePlan(opts model.FastMergeOptions) (model.FastMergePlan, error) {
	if m.NoProject() {
		return model.FastMergePlan{}, fmt.Errorf("açık bir Git deposu yok")
	}
	if entry, isLive := m.activeLiveRepo(); isLive {
		return m.fastMergePlanLive(entry.path, opts)
	}
	return m.fastMergePlanSim(opts)
}

// FastMergeRun: doğrulanmış plan parmak iziyle birleştirilebilir PR'ları dal güncellemeden ve CI beklemeden sırayla birleştirir.
func (m *Manager) FastMergeRun(opts model.FastMergeOptions, confirmFingerprint string) (model.FastMergeResult, error) {
	if m.NoProject() {
		return model.FastMergeResult{}, fmt.Errorf("açık bir Git deposu yok")
	}
	if strings.TrimSpace(confirmFingerprint) == "" {
		return model.FastMergeResult{}, fmt.Errorf("plan parmak izi (confirm) zorunludur")
	}
	if entry, isLive := m.activeLiveRepo(); isLive {
		return m.fastMergeRunLive(entry.path, opts, confirmFingerprint)
	}
	return m.fastMergeRunSim(opts, confirmFingerprint)
}

func (m *Manager) fastMergePlanLive(repoPath string, opts model.FastMergeOptions) (model.FastMergePlan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), fastMergeTimeout)
	defer cancel()

	baseBranch := strings.TrimSpace(opts.BaseBranch)
	if baseBranch != "" {
		if err := validateBranchName(baseBranch); err != nil {
			return model.FastMergePlan{}, err
		}
	} else {
		baseBranch = detectDefaultBranch(ctx, repoPath)
		if baseBranch == "" {
			baseBranch = "main"
		}
	}

	reqChecks, strict, rulesKnown := fetchRequiredChecks(ctx, repoPath, baseBranch)
	sort.Strings(reqChecks)
	mergeMethod := fetchRepoMergeMethod(ctx, repoPath)

	out, _, err := runGH(ctx, repoPath, "", "pr", "list", "--state", "open", "--base", baseBranch, "--limit", "100",
		"--json", "number,headRefName,baseRefName,headRefOid,title,url,isDraft,reviewDecision,mergeable,statusCheckRollup")
	if err != nil {
		return model.FastMergePlan{}, fmt.Errorf("açık PR'lar okunamadı: %s", shortErr(out, err))
	}
	var prs []ghFastMergePR
	if strings.TrimSpace(out) != "" {
		if err := json.Unmarshal([]byte(out), &prs); err != nil {
			return model.FastMergePlan{}, fmt.Errorf("açık PR listesi çözümlenemedi: %v", err)
		}
	}

	wantNums := map[int]bool{}
	for _, n := range opts.PRNumbers {
		if n > 0 {
			wantNums[n] = true
		}
	}

	filtered := make([]ghFastMergePR, 0, len(prs))
	for _, pr := range prs {
		if pr.BaseRefName != "" && pr.BaseRefName != baseBranch {
			continue
		}
		if len(wantNums) > 0 && !wantNums[pr.Number] {
			continue
		}
		filtered = append(filtered, pr)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Number < filtered[j].Number })

	plan := model.FastMergePlan{
		Mode:           "live",
		BaseBranch:     baseBranch,
		MergeMethod:    mergeMethod,
		RequiredChecks: reqChecks,
		StrictUpToDate: strict,
		RulesKnown:     rulesKnown,
		Items:          make([]model.FastMergeItem, 0, len(filtered)),
		Warnings:       []string{fastMergeWarningText},
	}
	if plan.RequiredChecks == nil {
		plan.RequiredChecks = []string{}
	}

	for _, pr := range filtered {
		it := evaluateFastMergePR(pr, reqChecks)
		if it.Decision == "mergeable" {
			plan.MergeableCount++
		} else {
			plan.SkippedCount++
		}
		plan.Items = append(plan.Items, it)
	}

	if !rulesKnown {
		plan.Blockers = append(plan.Blockers, "Zorunlu kontrol kuralları (ruleset / dal koruması) okunamadı; hızlı birleştirme güvenlik için engellendi.")
	} else if len(reqChecks) == 0 {
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("'%s' dalında tanımlı zorunlu kontrol (required status check) yok; hızlı birleştirme yalnızca zorunlu kontrolleri tanımlı dallarda çalışır.", baseBranch))
	}
	if strict && plan.MergeableCount > 1 {
		plan.Warnings = append(plan.Warnings, "Hedef dalda 'dal güncel olmalı' (strict) kuralı açık: ilk PR birleştikten sonra diğer PR'lar GitHub tarafından 405/409 ile reddedilebilir.")
	}

	if len(plan.Blockers) == 0 {
		plan.Fingerprint = fastMergePlanFingerprint(plan)
		plan.Runnable = plan.MergeableCount > 0
	}
	return plan, nil
}

func (m *Manager) fastMergeRunLive(repoPath string, opts model.FastMergeOptions, confirmFingerprint string) (model.FastMergeResult, error) {
	plan, err := m.fastMergePlanLive(repoPath, opts)
	if err != nil {
		return model.FastMergeResult{}, err
	}
	if len(plan.Blockers) > 0 {
		return model.FastMergeResult{}, fmt.Errorf("hızlı birleştirme engellendi: %s", strings.Join(plan.Blockers, "; "))
	}
	if !plan.Runnable || plan.Fingerprint == "" {
		return model.FastMergeResult{}, fmt.Errorf("birleştirilebilir PR yok")
	}
	if strings.TrimSpace(confirmFingerprint) != plan.Fingerprint {
		return model.FastMergeResult{}, fmt.Errorf("plan parmak izi uyuşmuyor (PR listesi, head SHA veya zorunlu kontrol sonuçları değişti); gitarc_fast_merge_plan'ı yeniden çağırın")
	}

	ctx, cancel := context.WithTimeout(context.Background(), fastMergeTimeout)
	defer cancel()

	res := model.FastMergeResult{
		Mode:        "live",
		BaseBranch:  plan.BaseBranch,
		MergeMethod: plan.MergeMethod,
		Merged:      []model.FastMergeRunItem{},
		Skipped:     []model.FastMergeRunItem{},
		Warning:     fastMergeWarningText,
	}

	var mergeables []model.FastMergeItem
	for _, it := range plan.Items {
		if it.Decision == "mergeable" {
			mergeables = append(mergeables, it)
		} else {
			res.Skipped = append(res.Skipped, model.FastMergeRunItem{
				Number:     it.Number,
				Branch:     it.Branch,
				Title:      it.Title,
				HeadSHA:    it.HeadSHA,
				Status:     "skipped",
				Reason:     it.Reason,
				InfoChecks: it.InfoChecks,
			})
		}
	}

	lastMergeSHA := ""
	for i, it := range mergeables {
		payload := map[string]string{
			"merge_method": plan.MergeMethod,
			"sha":          it.HeadSHA,
		}
		bodyBytes, _ := json.Marshal(payload)
		endpoint := fmt.Sprintf("repos/:owner/:repo/pulls/%d/merge", it.Number)
		out, _, err := runGHStdin(ctx, repoPath, "", string(bodyBytes), "api", "-X", "PUT", endpoint, "--input", "-")
		if err != nil {
			res.StoppedEarly = true
			res.StopReason = fmt.Sprintf("PR #%d (%s) birleştirilemedi: %s", it.Number, it.Branch, shortErr(out, err))
			res.Skipped = append(res.Skipped, model.FastMergeRunItem{
				Number:     it.Number,
				Branch:     it.Branch,
				Title:      it.Title,
				HeadSHA:    it.HeadSHA,
				Status:     "failed",
				Reason:     res.StopReason,
				InfoChecks: it.InfoChecks,
			})
			for _, rem := range mergeables[i+1:] {
				res.Remaining = append(res.Remaining, rem.Number)
			}
			break
		}

		mergeSHA := ""
		var mResp struct {
			SHA string `json:"sha"`
		}
		if json.Unmarshal([]byte(out), &mResp) == nil {
			mergeSHA = strings.TrimSpace(mResp.SHA)
		}
		if mergeSHA != "" {
			lastMergeSHA = mergeSHA
		}

		runItem := model.FastMergeRunItem{
			Number:     it.Number,
			Branch:     it.Branch,
			Title:      it.Title,
			HeadSHA:    it.HeadSHA,
			MergeSHA:   mergeSHA,
			Status:     "merged",
			InfoChecks: it.InfoChecks,
		}

		if opts.DeleteBranch && !IsLongLivedBranch(it.Branch, plan.BaseBranch) && it.Branch != plan.BaseBranch {
			delEndpoint := "repos/:owner/:repo/git/refs/heads/" + escapeRefSegments(it.Branch)
			if delOut, _, delErr := runGH(ctx, repoPath, "", "api", "-X", "DELETE", delEndpoint); delErr != nil {
				runItem.DeleteError = shortErr(delOut, delErr)
			} else {
				runItem.RemoteDeleted = true
			}
		}

		res.Merged = append(res.Merged, runItem)
		if i < len(mergeables)-1 && fastMergePause > 0 {
			time.Sleep(fastMergePause)
		}
	}

	if len(res.Merged) > 0 {
		InvalidateGHCache(repoPath)
	}

	// Base dalın yeni HEAD SHA'sını oku (yalnızca salt okunur tek çağrı).
	refOut, _, refErr := runGH(ctx, repoPath, "", "api", "repos/:owner/:repo/git/ref/heads/"+escapeRefSegments(plan.BaseBranch))
	if refErr == nil {
		var refResp struct {
			Object struct {
				SHA string `json:"sha"`
			} `json:"object"`
		}
		if json.Unmarshal([]byte(refOut), &refResp) == nil && strings.TrimSpace(refResp.Object.SHA) != "" {
			res.MainHeadSHA = strings.TrimSpace(refResp.Object.SHA)
		}
	}
	if res.MainHeadSHA == "" {
		res.MainHeadSHA = lastMergeSHA
	}

	// Tek bir salt okunur sorgu ile main CI bağlantısını al (bekleme / poll YOK).
	if ciOut, _, ciErr := runGH(ctx, repoPath, "", "run", "list", "--branch", plan.BaseBranch, "--event", "push", "--limit", "5",
		"--json", "status,conclusion,headSha,url,workflowName"); ciErr == nil && strings.TrimSpace(ciOut) != "" {
		var runs []ghRunItem
		if json.Unmarshal([]byte(ciOut), &runs) == nil && len(runs) > 0 {
			pick := runs[0]
			if res.MainHeadSHA != "" {
				for _, r := range runs {
					if r.HeadSHA == res.MainHeadSHA {
						pick = r
						break
					}
				}
			}
			res.MainCIURL = strings.TrimSpace(pick.URL)
			st := strings.ToUpper(strings.TrimSpace(pick.Status))
			conc := strings.ToUpper(strings.TrimSpace(pick.Conclusion))
			if conc != "" {
				res.MainCIState = conc
			} else if st != "" {
				res.MainCIState = st
			}
		}
	}
	if res.MainCIURL == "" {
		if ownerRepo, err := ghRepoFor(ctx, repoPath, ""); err == nil && ownerRepo != "" {
			res.MainCIURL = "https://github.com/" + ownerRepo + "/actions"
		}
	}

	level := "ok"
	if res.StoppedEarly {
		level = "warn"
	}
	m.recordLog(level, "Hızlı Birleştirme", plan.BaseBranch,
		fmt.Sprintf("%d PR birleşti, %d atlandı", len(res.Merged), len(res.Skipped)),
		res.StopReason)

	return res, nil
}

func (m *Manager) fastMergePlanSim(opts model.FastMergeOptions) (model.FastMergePlan, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	baseBranch := strings.TrimSpace(opts.BaseBranch)
	if baseBranch == "" {
		baseBranch = m.simRepo.repo.DefaultBranch
	}
	if baseBranch == "" {
		baseBranch = "main"
	}

	var reqChecks []string
	strict := false
	rulesKnown := false
	if m.simRepo.protection != nil {
		rulesKnown = true
		reqChecks = append(reqChecks, m.simRepo.protection.Checks...)
		strict = m.simRepo.protection.StrictUpToDate
	}
	sort.Strings(reqChecks)

	wantNums := map[int]bool{}
	for _, n := range opts.PRNumbers {
		if n > 0 {
			wantNums[n] = true
		}
	}

	prs := []ghFastMergePR{}
	for _, b := range m.simRepo.branches {
		if b.State != "open" || b.PR == nil || b.PR.Number <= 0 || b.PR.ReviewState == "MERGED" {
			continue
		}
		if len(wantNums) > 0 && !wantNums[b.PR.Number] {
			continue
		}
		mergeable := "MERGEABLE"
		if b.Conflict != nil && b.Conflict.HasConflict && !b.Conflict.Resolved {
			mergeable = "CONFLICTING"
		}
		var rollup []ghFastMergeCheck
		if b.PR.CI != nil {
			for _, chk := range b.PR.CI.Checks {
				rollup = append(rollup, ghFastMergeCheck{
					Name:       chk.Name,
					Status:     chk.Status,
					Conclusion: chk.Conclusion,
					DetailsURL: chk.DetailsURL,
				})
			}
			if len(rollup) == 0 && b.PR.CI.State != "" && len(reqChecks) > 0 {
				conc := strings.ToUpper(b.PR.CI.State)
				st := "COMPLETED"
				if conc == "RUNNING" || conc == "PENDING" {
					st = "IN_PROGRESS"
					conc = ""
				}
				for _, rName := range reqChecks {
					rollup = append(rollup, ghFastMergeCheck{
						Name:       rName,
						Status:     st,
						Conclusion: conc,
					})
				}
			}
		}
		headSHA := b.LocalSHA
		if headSHA == "" {
			headSHA = b.BaseSHA
		}
		prs = append(prs, ghFastMergePR{
			Number:            b.PR.Number,
			HeadRefName:       b.Name,
			BaseRefName:       baseBranch,
			HeadRefOid:        headSHA,
			Title:             b.PR.Title,
			URL:               b.PR.URL,
			ReviewDecision:    b.PR.ReviewState,
			Mergeable:         mergeable,
			StatusCheckRollup: rollup,
		})
	}
	sort.Slice(prs, func(i, j int) bool { return prs[i].Number < prs[j].Number })

	plan := model.FastMergePlan{
		Mode:           "simulation",
		BaseBranch:     baseBranch,
		MergeMethod:    "merge",
		RequiredChecks: reqChecks,
		StrictUpToDate: strict,
		RulesKnown:     rulesKnown,
		Items:          make([]model.FastMergeItem, 0, len(prs)),
		Warnings:       []string{fastMergeWarningText},
	}
	if plan.RequiredChecks == nil {
		plan.RequiredChecks = []string{}
	}
	for _, pr := range prs {
		it := evaluateFastMergePR(pr, reqChecks)
		if it.Decision == "mergeable" {
			plan.MergeableCount++
		} else {
			plan.SkippedCount++
		}
		plan.Items = append(plan.Items, it)
	}
	if !rulesKnown {
		plan.Blockers = append(plan.Blockers, "Zorunlu kontrol kuralları (ruleset / dal koruması) okunamadı; hızlı birleştirme güvenlik için engellendi.")
	} else if len(reqChecks) == 0 {
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("'%s' dalında tanımlı zorunlu kontrol (required status check) yok; hızlı birleştirme yalnızca zorunlu kontrolleri tanımlı dallarda çalışır.", baseBranch))
	}
	if strict && plan.MergeableCount > 1 {
		plan.Warnings = append(plan.Warnings, "Hedef dalda 'dal güncel olmalı' (strict) kuralı açık: ilk PR birleştikten sonra diğer PR'lar GitHub tarafından 405/409 ile reddedilebilir.")
	}
	if len(plan.Blockers) == 0 {
		plan.Fingerprint = fastMergePlanFingerprint(plan)
		plan.Runnable = plan.MergeableCount > 0
	}
	return plan, nil
}

func (m *Manager) fastMergeRunSim(opts model.FastMergeOptions, confirmFingerprint string) (model.FastMergeResult, error) {
	plan, err := m.fastMergePlanSim(opts)
	if err != nil {
		return model.FastMergeResult{}, err
	}
	if len(plan.Blockers) > 0 {
		return model.FastMergeResult{}, fmt.Errorf("hızlı birleştirme engellendi: %s", strings.Join(plan.Blockers, "; "))
	}
	if !plan.Runnable || plan.Fingerprint == "" {
		return model.FastMergeResult{}, fmt.Errorf("birleştirilebilir PR yok")
	}
	if strings.TrimSpace(confirmFingerprint) != plan.Fingerprint {
		return model.FastMergeResult{}, fmt.Errorf("plan parmak izi uyuşmuyor (PR listesi, head SHA veya zorunlu kontrol sonuçları değişti); gitarc_fast_merge_plan'ı yeniden çağırın")
	}

	res := model.FastMergeResult{
		Mode:        "simulation",
		BaseBranch:  plan.BaseBranch,
		MergeMethod: plan.MergeMethod,
		Merged:      []model.FastMergeRunItem{},
		Skipped:     []model.FastMergeRunItem{},
		Warning:     fastMergeWarningText,
	}

	m.mu.Lock()
	for _, it := range plan.Items {
		if it.Decision != "mergeable" {
			res.Skipped = append(res.Skipped, model.FastMergeRunItem{
				Number:     it.Number,
				Branch:     it.Branch,
				Title:      it.Title,
				HeadSHA:    it.HeadSHA,
				Status:     "skipped",
				Reason:     it.Reason,
				InfoChecks: it.InfoChecks,
			})
			continue
		}
		for i := range m.simRepo.branches {
			b := &m.simRepo.branches[i]
			if b.PR != nil && b.PR.Number == it.Number {
				b.State = "merged"
				b.PR.ReviewState = "MERGED"
				if opts.DeleteBranch && !IsLongLivedBranch(b.Name, plan.BaseBranch) && b.Name != plan.BaseBranch {
					b.HasRemote = false
					b.OriginGone = true
				}
				break
			}
		}
		res.Merged = append(res.Merged, model.FastMergeRunItem{
			Number:        it.Number,
			Branch:        it.Branch,
			Title:         it.Title,
			HeadSHA:       it.HeadSHA,
			Status:        "merged",
			RemoteDeleted: opts.DeleteBranch && !IsLongLivedBranch(it.Branch, plan.BaseBranch) && it.Branch != plan.BaseBranch,
			InfoChecks:    it.InfoChecks,
		})
	}
	if n := len(m.simRepo.nodes); n > 0 {
		res.MainHeadSHA = m.simRepo.nodes[n-1].SHA
	}
	m.mu.Unlock()

	m.recordLog("ok", "Hızlı Birleştirme", plan.BaseBranch,
		fmt.Sprintf("[sim] %d PR birleşti, %d atlandı", len(res.Merged), len(res.Skipped)), "")
	return res, nil
}
