package gitengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"gitarc/internal/model"
)

// Merge kuyruğu 3a: ADIM ADIM mod. Kuyruğun bir dalı için "sıradaki adım" planlanır ve onaylanınca TEK adım uygulanır:
//
//	geride mi? → dalı main'e göre güncelle (2. aşama) → CI yeşil mi? bekle → PR'ı birleştir.
//
// Güvenlik kuralları:
//   - Plan salt okunurdur; uygulama yalnızca planın Fingerprint'i (dal ucu + ana dal ucu + eylem + CI durumu) ile çalışır.
//   - Uygulamadan önce `git fetch` + yeniden hesap; durum değiştiyse hiçbir şey yapılmaz.
//   - Birleştirme `gh pr merge --merge --match-head-commit <SHA>` ile yapılır: dala bu arada biri push ederse GitHub reddeder.
//     `--admin` ya da koruma atlatma YOKTUR.
//   - CI bilinmiyorsa yeşil varsayılmaz (UNKNOWN → bekle); çakışma, kırmızı CI, inceleme engeli, taslak PR → "blocked".
//   - Çakışmayı kuyruk çözmez (Çakışma Stüdyosu); tek seferde tek adım (3b döngüsü sonraki aşamadır).

const queueStepTimeout = 120 * time.Second

// queueStepFingerprint: "update" adımında CI durumu parmak izine GİRMEZ (ci boş verilir): güncelleme CI'a bakmadan karar verilir,
// plan ile uygulama arasında CI'ın RUNNING→SUCCESS dönmesi (yavaş makinede olur) güvenli bir adımı boşuna reddettirirdi.
// Güvenlik dal ucu + ana dal ucu ile korunur; "merge" adımında CI hâlâ parmak izindedir (yeşil varsayılmaz).
func queueStepFingerprint(action, branch, headSHA, baseSHA, ci string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{action, branch, headSHA, baseSHA, ci}, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// queueStepInput: karar için gereken ham veriler (canlı: gh + git, simülasyon: bellek).
type queueStepInput struct {
	PRState   string // "OPEN" bekleniyor; boşsa bilinmiyor
	Draft     bool
	GHHeadSHA string // GitHub'ın bildirdiği dal ucu (boşsa karşılaştırılmaz)
	CI        string // SUCCESS | FAILURE | CANCELLED | RUNNING | UNKNOWN
	// CancelledChecks: iptal edilen kontrollerin adları (yalnız CI=="CANCELLED" iken mesajda gösterilir; boş olabilir).
	CancelledChecks []string
	CancelledRunIDs []string
	Review          string
	Update          model.BranchUpdatePlan
	// StrictKnown/Strict: "dal güncel olmalı" kuralının durumu. Kural KAPALIYSA (bilinen) dalı main'e göre güncellemek zorunlu
	// değildir; güncelleme yalnızca CI'ı boşuna yeniden koşturur. Bilinmiyorsa (okunamadı) güvenli yol: güncelle.
	StrictKnown bool
	Strict      bool
	// GHMergeable: GitHub'ın PR için hesabı. Güncellemeyi atlamak yalnızca "" (GitHub yok: simülasyon) ya da MERGEABLE iken
	// güvenlidir; CONFLICTING/UNKNOWN iken yerel plan temiz görünse de önce güncelle (yerel birleştirme sürücüleriyle çözülür).
	GHMergeable string
}

// decideQueueStep: saf karar mantığı (testlenebilir). plan.Mode/Branch/PR dolu gelir.
func decideQueueStep(plan model.QueueStepPlan, in queueStepInput) model.QueueStepPlan {
	up := in.Update
	plan.BaseRef, plan.HeadSHA, plan.BaseSHA, plan.Behind = up.BaseRef, up.HeadSHA, up.BaseSHA, up.Behind
	plan.CI, plan.Review = in.CI, in.Review
	if plan.CI == "" {
		plan.CI = "UNKNOWN"
	}
	block := func(reason string) model.QueueStepPlan {
		plan.Action, plan.Reason, plan.Fingerprint = "blocked", reason, ""
		return plan
	}
	switch {
	case in.PRState != "" && in.PRState != "OPEN":
		return block("PR açık değil (" + in.PRState + ")")
	case in.Draft:
		return block("PR taslak (draft); önce \"Ready for review\" yapın")
	case up.Status == "conflict":
		plan.ConflictFiles = append([]string(nil), up.ConflictFiles...)
		return block(fmt.Sprintf("ana dalla çakışıyor (%s); önce Çakışma Stüdyosu'ndan çözün", strings.Join(up.ConflictFiles, ", ")))
	case up.Status == "blocked":
		return block(up.Reason)
	case in.GHHeadSHA != "" && up.HeadSHA != "" && in.GHHeadSHA != up.HeadSHA:
		return block("GitHub'daki dal ucu yerel uzak kaydından farklı; yenileyip (git fetch) planı yeniden hesaplayın")
	case in.Review == "CHANGES_REQUESTED":
		return block("incelemede değişiklik istendi")
	case in.Review == "REVIEW_REQUIRED":
		return block("inceleme onayı gerekli")
	case plan.CI == "FAILURE":
		return block("CI başarısız; kuyruk durur, önce testleri düzeltin")
	case plan.CI == "CANCELLED":
		// İptal edilmiş CI yeşil sayılmaz (kuyruk yine durur) ama test hatası da değildir: GitHub çoğu kez runner bulamayıp işi iptal eder.
		plan.CancelledRunIDs = append([]string(nil), in.CancelledRunIDs...)
		return block(cancelledCIReason(in.CancelledChecks))
	}
	skipUpdate := false
	if up.Status == "ready" {
		if in.StrictKnown && !in.Strict && (in.GHMergeable == "" || in.GHMergeable == "MERGEABLE") {
			skipUpdate = true
		} else {
			plan.Action = "update"
			plan.Reason = fmt.Sprintf("main'in %d yeni commit'i dalın içine merge edilip uzak PR dalına push edilir; CI yeniden başlar", up.Behind)
			if in.StrictKnown && !in.Strict && in.GHMergeable != "" {
				plan.Reason += fmt.Sprintf(" (GitHub bu PR'ı olduğu gibi birleştiremiyor: mergeable=%s)", in.GHMergeable)
			}
			plan.Fingerprint = queueStepFingerprint("update", plan.Branch, up.HeadSHA, up.BaseSHA, "")
			return plan
		}
	}
	if up.Status != "up_to_date" && !skipUpdate {
		return block("dal durumu belirlenemedi: " + up.Reason)
	}
	switch plan.CI {
	case "SUCCESS":
		plan.Action = "merge"
		plan.Reason = "dal main'e göre güncel ve CI yeşil; PR birleştirilebilir (merge commit)"
		if skipUpdate {
			plan.Reason = fmt.Sprintf("dal main'in %d commit'i gerisinde ama \"dal güncel olmalı\" kuralı kapalı: güncellenmeden birleştirilir (CI boşuna yeniden koşmaz); CI yeşil", up.Behind)
		}
		plan.Fingerprint = queueStepFingerprint("merge", plan.Branch, up.HeadSHA, up.BaseSHA, plan.CI)
	case "RUNNING":
		plan.Action, plan.Reason = "wait", "CI sürüyor; bitince bu adım yeniden planlanır"
	default:
		plan.Action, plan.Reason = "wait", "CI durumu bilinmiyor (kontrol yok ya da henüz başlamadı); yeşil varsayılmaz"
	}
	return plan
}

// cancelledCIReason: CI iptal edildiğinde kuyruğun durma gerekçesi. web/fallback.js `queueStepDecide` ile AYNI metin.
func cancelledCIReason(names []string) string {
	msg := "CI iptal edildi (çoğu kez GitHub runner kapasitesi; test hatası değil)"
	if len(names) > 0 {
		msg += " — iptal olan: " + strings.Join(names, ", ")
	}
	return msg + ". İptal olan işi yeniden koşturun (gh run rerun <koşu> --failed) ve kuyruğu yeniden başlatın"
}

// rollupConclusion: bir kontrolün (CheckRun ya da StatusContext) büyük harfli sonucu; tamamlanmış ama sonucu yoksa ok=false.
func rollupConclusion(c ghRollupCheck) (conc, st string, ok bool) {
	conc = strings.ToUpper(c.Conclusion)
	st = strings.ToUpper(c.Status)
	state := strings.ToUpper(c.State)
	if conc == "" && state != "" {
		conc = state
	}
	if conc == "" && st == "COMPLETED" {
		return "", st, false
	}
	return conc, st, true
}

// cancelledCheckNames: iptal edilen kontrollerin adları (iş akışı adıyla birlikte, yinelenmeden).
func cancelledCheckNames(checks []ghRollupCheck) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range checks {
		conc, _, ok := rollupConclusion(c)
		if !ok || conc != "CANCELLED" {
			continue
		}
		name := strings.TrimSpace(c.Name)
		if name == "" {
			name = strings.TrimSpace(c.Context)
		}
		if name == "" {
			continue
		}
		if wf := strings.TrimSpace(c.WorkflowName); wf != "" && wf != name {
			name = wf + " / " + name
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// cancelledRunIDs: iptal edilen kontrollerin detailsUrl alanından benzersiz sayısal Actions koşu kimliklerini çıkarır.
func cancelledRunIDs(checks []ghRollupCheck) []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range checks {
		conc, _, ok := rollupConclusion(c)
		if !ok || conc != "CANCELLED" {
			continue
		}
		id := extractActionsRunID(c.DetailsURL)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// rollupCIState: gh `statusCheckRollup` → SUCCESS | FAILURE | CANCELLED | RUNNING | UNKNOWN (tanınmayan/boş = UNKNOWN, asla SUCCESS değil).
// Gerçek hata (failure/timed_out/error/startup_failure/action_required) hemen FAILURE verir. İptal edilmiş kontrol (CANCELLED) test hatası
// değildir (çoğu kez GitHub runner bulamadı): gerçek hata yoksa, hâlâ bekleyen kontrol varsa RUNNING (iptal edilen yeniden koşturulmuş
// olabilir; beklemek güvenli), bekleyen yoksa CANCELLED. İptal edilmiş CI hiçbir zaman SUCCESS sayılmaz.
func rollupCIState(checks []ghRollupCheck) string {
	succeeded, pending, unrecognised, cancelled := 0, 0, 0, 0
	for _, c := range checks {
		conc, st, ok := rollupConclusion(c)
		if !ok {
			unrecognised++ // tamamlanmış ama sonucu yok: başarı sayılmaz
			continue
		}
		norm, _ := classifyCheckStatus(st, "", conc)
		switch norm {
		case "FAILURE":
			return "FAILURE"
		case "CANCELLED":
			cancelled++
		case "SUCCESS":
			succeeded++
		case "SKIPPED":
			// Atlama/nötr tek başına gerçek yeşil kontrol sayılmaz; en az bir SUCCESS gerekir.
		case "PENDING":
			pending++
		default:
			unrecognised++
		}
	}
	switch {
	case pending > 0:
		return "RUNNING"
	case cancelled > 0:
		return "CANCELLED"
	case unrecognised > 0 || succeeded == 0:
		return "UNKNOWN"
	}
	return "SUCCESS"
}

type ghRollupCheck struct {
	Status     string `json:"status"`
	State      string `json:"state"`
	Conclusion string `json:"conclusion"`
	// Ad alanları yalnızca iptal mesajında kullanılır: CheckRun `name`+`workflowName`, StatusContext `context`.
	Name         string `json:"name"`
	WorkflowName string `json:"workflowName"`
	Context      string `json:"context"`
	DetailsURL   string `json:"detailsUrl"`
}

type ghPRStepView struct {
	State             string          `json:"state"`
	IsDraft           bool            `json:"isDraft"`
	HeadRefOid        string          `json:"headRefOid"`
	ReviewDecision    string          `json:"reviewDecision"`
	StatusCheckRollup []ghRollupCheck `json:"statusCheckRollup"`
	// Mergeable: GitHub'ın kendi hesabı (MERGEABLE | CONFLICTING | UNKNOWN). GitHub `merge=union` gibi git birleştirme sürücülerini
	// UYGULAMAZ: yerelde temiz görünen birleşme GitHub'da çakışan olabilir (örn. CHANGELOG.md).
	Mergeable string `json:"mergeable"`
}

// readPRStepView: PR'ın GÜNCEL durumunu `gh pr view` ile okur (önbelleksiz). ok=false: okunamadı.
func readPRStepView(ctx context.Context, repoPath string, pr int) (ghPRStepView, bool) {
	var v ghPRStepView
	if _, err := exec.LookPath("gh"); err != nil {
		return v, false
	}
	out, _, err := runGH(ctx, repoPath, "", "pr", "view", fmt.Sprint(pr), "--json", "state,isDraft,headRefOid,reviewDecision,statusCheckRollup,mergeable")
	if err != nil || json.Unmarshal([]byte(strings.TrimSpace(out)), &v) != nil {
		return v, false
	}
	return v, true
}

// isNonGitHubLiveRepo: geçerli bir uzak deposu (origin vb.) olan ama GitHub olmayan yerel/self-hosted depo mu?
func isNonGitHubLiveRepo(ctx context.Context, repoPath, remote string) bool {
	if remote == "" {
		remote = pushRemoteFor(ctx, repoPath, "")
	}
	pushURL, err := checkPushRemote(ctx, repoPath, remote)
	if err != nil {
		return false
	}
	_, ghErr := parseGitHubOwnerRepo(pushURL)
	return ghErr != nil
}

func decideLocalQueueStep(plan model.QueueStepPlan, up model.BranchUpdatePlan) model.QueueStepPlan {
	plan.BaseRef, plan.HeadSHA, plan.BaseSHA, plan.Behind = up.BaseRef, up.HeadSHA, up.BaseSHA, up.Behind
	plan.CI = "LOCAL"
	switch up.Status {
	case "conflict":
		plan.ConflictFiles = append([]string(nil), up.ConflictFiles...)
		plan.Action = "blocked"
		plan.Reason = fmt.Sprintf("ana dalla çakışıyor (%s); önce Çakışma Stüdyosu'ndan çözün", strings.Join(up.ConflictFiles, ", "))
	case "blocked":
		plan.Action, plan.Reason = "blocked", up.Reason
	case "ready":
		plan.Action = "update"
		plan.Reason = fmt.Sprintf("ana dalın %d yeni commit'i dalın içine merge edilip uzak dala push edilir", up.Behind)
		plan.Fingerprint = queueStepFingerprint("update", plan.Branch, up.HeadSHA, up.BaseSHA, "")
	case "up_to_date":
		plan.Action = "merge"
		plan.Reason = "yerel/GitHub-dışı depo: dal ana dala göre güncel ve temiz; izole worktree ile birleştirilebilir"
		plan.Fingerprint = queueStepFingerprint("merge", plan.Branch, up.HeadSHA, up.BaseSHA, "LOCAL")
	default:
		plan.Action, plan.Reason = "blocked", "dal durumu belirlenemedi: "+up.Reason
	}
	return plan
}

// lookupOpenPRNumberForBranch queries GitHub directly when snapshot cache temporarily lacks b.PR.
// Returns (0, false) on gh/network failure so transient errors are never misreported as "no open PR".
func lookupOpenPRNumberForBranch(ctx context.Context, repoPath, branchName string) (prNum int, checked bool) {
	if _, err := exec.LookPath("gh"); err != nil {
		return 0, false
	}
	out, _, err := runGH(ctx, repoPath, "", "pr", "list", "--head", branchName, "--state", "open", "--limit", "1", "--json", "number")
	if err != nil {
		return 0, false
	}
	var prs []struct {
		Number int `json:"number"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &prs) != nil {
		return 0, false
	}
	if len(prs) > 0 && prs[0].Number > 0 {
		return prs[0].Number, true
	}
	return 0, true
}

func buildLiveQueueStepPlan(ctx context.Context, repoPath, defBranch, remoteName string, b model.BranchArc) model.QueueStepPlan {
	return buildLiveQueueStepPlanWithPR(ctx, repoPath, defBranch, remoteName, b, 0)
}

func buildLiveQueueStepPlanWithPR(ctx context.Context, repoPath, defBranch, remoteName string, b model.BranchArc, knownPR int) model.QueueStepPlan {
	up := buildLiveBranchUpdatePlan(ctx, repoPath, defBranch, remoteName, b)
	plan := model.QueueStepPlan{Mode: "live", Branch: b.Name, BranchID: b.ID}
	if b.PR != nil && b.PR.Number > 0 {
		plan.PR = b.PR.Number
	} else if knownPR > 0 {
		plan.PR = knownPR
	}
	if plan.PR <= 0 {
		if isNonGitHubLiveRepo(ctx, repoPath, remoteName) {
			return decideLocalQueueStep(plan, up)
		}
		if num, checked := lookupOpenPRNumberForBranch(ctx, repoPath, b.Name); num > 0 {
			plan.PR = num
		} else if !checked {
			plan.Action, plan.Reason, plan.CI = "wait", "PR bilgisi GitHub'dan şu an okunamadı; birazdan yeniden denenecek", "UNKNOWN"
			plan.BaseRef = up.BaseRef
			return plan
		} else {
			plan.Action, plan.Reason, plan.CI = "blocked", "bu dalın açık bir PR'ı yok", "UNKNOWN"
			plan.BaseRef = up.BaseRef
			return plan
		}
	}
	view, ok := readPRStepView(ctx, repoPath, plan.PR)
	if !ok {
		plan.Action, plan.CI = "blocked", "UNKNOWN"
		plan.Reason = "PR durumu GitHub'dan okunamadı (gh); yeşil varsayılmaz"
		plan.BaseRef = up.BaseRef
		return plan
	}
	in := queueStepInput{
		PRState: strings.ToUpper(view.State), Draft: view.IsDraft, GHHeadSHA: view.HeadRefOid,
		CI: rollupCIState(view.StatusCheckRollup), CancelledChecks: cancelledCheckNames(view.StatusCheckRollup), CancelledRunIDs: cancelledRunIDs(view.StatusCheckRollup), Review: strings.ToUpper(view.ReviewDecision), Update: up,
	}
	in.GHMergeable = strings.ToUpper(strings.TrimSpace(view.Mergeable))
	if in.GHMergeable == "" {
		in.GHMergeable = "UNKNOWN" // GitHub söylemediyse atlama: güvenli yol güncellemektir
	}
	if up.Status == "ready" { // koruma yalnızca güncelleme kararı için gerekir (gereksiz gh çağrısı yok)
		in.Strict, in.StrictKnown = liveStrictUpToDate(ctx, repoPath, defBranch)
	}
	return decideQueueStep(plan, in)
}

func checkQueueStepApplicable(plan model.QueueStepPlan, confirm string) error {
	switch plan.Action {
	case "update", "merge":
	case "wait":
		return fmt.Errorf("%s için şimdilik yapılacak bir şey yok: %s", plan.Branch, plan.Reason)
	default:
		return fmt.Errorf("%s için adım uygulanamaz: %s", plan.Branch, plan.Reason)
	}
	if confirm == "" || confirm != plan.Fingerprint {
		return fmt.Errorf("kuyruk adımı planı değişti veya onaylanmadı (dal, main ya da CI durumu ilerlemiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey değiştirilmedi")
	}
	return nil
}

// QueueStepPlan: SALT OKUNUR. Kuyruğun bu dalı için sıradaki adımı.
func (m *Manager) QueueStepPlan(branchID string) (model.QueueStepPlan, error) {
	return m.queueStepPlanWithKnownPR(branchID, "", 0)
}

func (m *Manager) queueStepPlanWithKnownPR(branchID, branchName string, knownPR int) (model.QueueStepPlan, error) {
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.Snapshot()
		if err != nil {
			return model.QueueStepPlan{}, err
		}
		b := pickOpenBranch(snap.Branches, branchID)
		if b == nil && branchName != "" {
			b = pickOpenBranch(snap.Branches, branchName)
		}
		if b == nil {
			return model.QueueStepPlan{}, fmt.Errorf("dal bulunamadı: %s", branchID)
		}
		if err := validateBranchName(b.Name); err != nil {
			return model.QueueStepPlan{}, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), queueStepTimeout)
		defer cancel()
		return buildLiveQueueStepPlanWithPR(ctx, live.path, snap.Repo.DefaultBranch, snap.Repo.RemoteName, *b, knownPR), nil
	}
	if m.NoProject() {
		return model.QueueStepPlan{}, fmt.Errorf("henüz açık bir proje yok")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return simQueueStepPlanLocked(&m.simRepo, branchID)
}

func pickOpenBranch(branches []model.BranchArc, branchID string) *model.BranchArc {
	var b *model.BranchArc
	score := func(x model.BranchArc) int {
		s := 0
		if x.State == "open" {
			s += 4
		}
		if x.ParentBranch == "" {
			s += 2
		}
		if x.PR != nil && x.PR.Number > 0 {
			s += 1
		}
		return s
	}
	for i := range branches {
		if branches[i].ID == branchID || branches[i].Name == branchID {
			if b == nil || score(branches[i]) > score(*b) {
				b = &branches[i]
			}
		}
	}
	return b
}

// QueueStepApply: planın TEK adımını uygular (güncelle: uzak PR dalına push; birleştir: PR'ı main'e merge eder).
// confirm, QueueStepPlan'ın Fingerprint'i olmalıdır.
func (m *Manager) QueueStepApply(branchID, confirm string) (model.CockpitSnapshot, error) {
	return m.queueStepApplyWithKnownPR(branchID, "", confirm, 0)
}

func (m *Manager) queueStepApplyWithKnownPR(branchID, branchName, confirm string, knownPR int) (model.CockpitSnapshot, error) {
	if live, ok := m.activeLiveRepo(); ok {
		return m.queueStepApplyLive(live, branchID, branchName, confirm, knownPR)
	}
	if m.NoProject() {
		return model.CockpitSnapshot{}, fmt.Errorf("henüz açık bir proje yok")
	}
	m.mu.RLock()
	plan, err := simQueueStepPlanLocked(&m.simRepo, branchID)
	var upd model.BranchUpdatePlan
	if err == nil {
		err = checkQueueStepApplicable(plan, confirm)
		upd, _ = simBranchUpdatePlanLocked(&m.simRepo, branchID)
	}
	m.mu.RUnlock()
	if err != nil {
		m.recordLog("error", "Kuyruk Adımı", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	if plan.Action == "update" {
		return m.UpdateBranchFromBase(plan.BranchID, upd.Fingerprint)
	}
	snap, err := m.MergeBranch(plan.BranchID, "merge")
	if err != nil {
		return snap, err
	}
	// Gerçek GitHub gibi: bir PR birleşince diğer açık PR'lar main'in gerisinde kalır.
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.simRepo.branches {
		if o := &m.simRepo.branches[i]; o.State == "open" && o.ID != plan.BranchID {
			o.BehindMain++
		}
	}
	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
}

func simQueueStepPlanLocked(ws *simWorkspace, branchID string) (model.QueueStepPlan, error) {
	up, err := simBranchUpdatePlanLocked(ws, branchID)
	if err != nil {
		return model.QueueStepPlan{}, err
	}
	plan := model.QueueStepPlan{Mode: "simulation", Branch: up.Branch, BranchID: up.BranchID, PR: up.PR}
	if up.PR == 0 {
		plan.Action, plan.Reason, plan.CI, plan.BaseRef = "blocked", "bu dalın açık bir PR'ı yok", "UNKNOWN", up.BaseRef
		return plan, nil
	}
	ci := "UNKNOWN"
	for _, b := range ws.branches {
		if b.ID == up.BranchID && b.PR != nil && b.PR.CI != nil {
			switch b.PR.CI.State {
			case "SUCCESS", "FAILURE", "CANCELLED":
				ci = b.PR.CI.State
			default:
				ci = "RUNNING"
			}
		}
	}
	// Simülasyondaki PR'lar inceleme durumunu sabit taşır (gerçek inceleme akışı yok): inceleme engeli uygulanmaz.
	in := queueStepInput{PRState: "OPEN", CI: ci, Update: up}
	if ws.protection != nil { // açık bir koruma tanımı yoksa bilinmiyor sayılır (demo davranışı: güncelle)
		in.StrictKnown, in.Strict = true, ws.protection.StrictUpToDate
	}
	plan = decideQueueStep(plan, in)
	plan.Notes = append(plan.Notes, "Simülasyon: inceleme durumu değerlendirilmez.")
	return plan, nil
}

func (m *Manager) queueStepApplyLive(live *repoEntry, branchID, branchName, confirm string, knownPR int) (model.CockpitSnapshot, error) {
	fail := func(branch string, err error) (model.CockpitSnapshot, error) {
		m.recordLog("error", "Kuyruk Adımı", branch, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	snap, err := m.Snapshot()
	if err != nil {
		return fail(branchID, err)
	}
	b := pickOpenBranch(snap.Branches, branchID)
	if b == nil && branchName != "" {
		b = pickOpenBranch(snap.Branches, branchName)
	}
	if b == nil {
		return fail(branchID, fmt.Errorf("dal bulunamadı: %s", branchID))
	}
	if err := validateBranchName(b.Name); err != nil {
		return fail(b.Name, err)
	}
	remoteName := snap.Repo.RemoteName
	if remoteName == "" {
		remoteName = "origin"
	}
	ctx, cancel := context.WithTimeout(context.Background(), queueStepTimeout)
	defer cancel()

	// Uzak referansları tazele ve planı GÜNCEL duruma göre yeniden hesapla; durum değiştiyse parmak izi tutmaz.
	if out, err := gitFetchRetry(ctx, live.path, remoteName); err != nil {
		return fail(b.Name, fmt.Errorf("uzak depo okunamadı (git fetch): %s", shortErr(out, err)))
	}
	plan := buildLiveQueueStepPlanWithPR(ctx, live.path, snap.Repo.DefaultBranch, snap.Repo.RemoteName, *b, knownPR)
	if err := checkQueueStepApplicable(plan, confirm); err != nil {
		return fail(b.Name, err)
	}

	if plan.Action == "update" {
		up := buildLiveBranchUpdatePlan(ctx, live.path, snap.Repo.DefaultBranch, snap.Repo.RemoteName, *b)
		out, err := m.updateBranchLive(live, b.ID, up.Fingerprint)
		if err != nil {
			return model.CockpitSnapshot{}, err
		}
		m.recordLog("ok", "Kuyruk Adımı", b.Name, fmt.Sprintf("#%d güncellendi; CI yeniden başladı, bitince sıradaki adım birleştirmedir", plan.PR), "")
		return out, nil
	}

	defBranch := snap.Repo.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}
	if plan.PR <= 0 && isNonGitHubLiveRepo(ctx, live.path, remoteName) {
		if err := mergeNonGitHubBranchIsolated(ctx, live.path, remoteName, defBranch, b.Name, plan.HeadSHA); err != nil {
			return fail(b.Name, err)
		}
		_ = syncDefaultBranchNonDestructive(ctx, live.path, defBranch, m.IsTeamMode())
		m.recordLog("ok", "Kuyruk Adımı", b.Name, fmt.Sprintf("%s → %s birleştirildi (izole worktree, dal ucu %s)", b.Name, defBranch, shortSHA(plan.HeadSHA)), "")
		return m.Snapshot()
	}

	// merge: dalın ucu planla AYNI olmalı (--match-head-commit), koruma atlatma yok.
	out, _, err := runGH(ctx, live.path, pushRemoteFor(ctx, live.path, b.Name), "pr", "merge", fmt.Sprint(plan.PR), "--merge", "--match-head-commit", plan.HeadSHA)
	if err != nil {
		return fail(b.Name, fmt.Errorf("PR #%d birleştirilemedi, hiçbir şey değiştirilmedi: %s", plan.PR, shortErr(out, err)))
	}
	_ = syncDefaultBranchNonDestructive(ctx, live.path, defBranch, m.IsTeamMode())
	InvalidateGHCache(live.path)
	m.recordLog("ok", "Kuyruk Adımı", b.Name, fmt.Sprintf("PR #%d birleştirildi (merge commit, dal ucu %s)", plan.PR, shortSHA(plan.HeadSHA)), "")
	return m.Snapshot()
}

// mergeNonGitHubBranchIsolated: GitHub-dışı (yerel bare / self-hosted) depolarda çalışma ağacına dokunmadan
// izole geçici worktree içinde branchHeadSHA'yı remote/defBranch üzerine birleştirir ve pushlar.
func mergeNonGitHubBranchIsolated(ctx context.Context, repoPath, remoteName, defBranch, branchName, branchHeadSHA string) error {
	baseRef := remoteName + "/" + defBranch
	wtDir, wtCleanup, err := openTempWorktree(ctx, repoPath, "gitarc-local-merge-*", baseRef, "")
	if err != nil {
		return fmt.Errorf("izole worktree açılamadı (%s): %v", baseRef, err)
	}
	defer wtCleanup()
	idArgs := buildGitIdentityArgs(ctx, repoPath)
	mArgs := append([]string{}, idArgs...)
	mArgs = append(mArgs, "merge", "--no-ff", "-m", fmt.Sprintf("Merge branch '%s' into %s (GitArc Queue)", branchName, defBranch), branchHeadSHA)
	if _, errOut, _, err := runCmdStdout(ctx, wtDir, "git", mArgs...); err != nil {
		return fmt.Errorf("%s birleştirilemedi: %s", branchName, strings.TrimSpace(errOut))
	}
	if _, errOut, _, err := runCmdStdout(ctx, wtDir, "git", "push", remoteName, "HEAD:refs/heads/"+defBranch); err != nil {
		return fmt.Errorf("%s → %s pushlanamadı: %s", branchName, defBranch, strings.TrimSpace(errOut))
	}
	// Birleşen uzak dalı da temizle (silinemezse kritik değil) ve uzak izleri tazele.
	_, _, _, _ = runCmdStdout(ctx, wtDir, "git", "push", remoteName, ":refs/heads/"+branchName)
	_, _, _, _ = runCmdStdout(ctx, repoPath, "git", "fetch", "--prune", remoteName)
	return nil
}

// gitFetchRetry: `git fetch` aynı depoda eşzamanlı çalışan başka bir fetch'le (arka plan senkronu, kullanıcının kendi fetch'i)
// uzak-izleme ref kilidi yüzünden geçici olarak başarısız olabilir ("cannot lock ref"). Otomatik koşu bu yüzden DURMAMALI:
// kısa aralıklarla birkaç kez yeniden dener; kalıcı hata (ağ, yetki) yine de ilk denemenin çıktısıyla bildirilir.
func gitFetchRetry(ctx context.Context, dir, remote string) (string, error) {
	var out string
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if out, _, err = runCmd(ctx, dir, "git", "fetch", remote); err == nil {
			return out, nil
		}
		select {
		case <-ctx.Done():
			return out, err
		case <-time.After(time.Duration(attempt+1) * 250 * time.Millisecond):
		}
	}
	return out, err
}

func shortSHA(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}

// liveStrictUpToDate: ana dalın "dal güncel olmalı" kuralı. known=false: koruma okunamadı (güvenli yol: dalı güncelle).
// Koruma yoksa ("none") kural da yoktur → known=true, strict=false.
func liveStrictUpToDate(ctx context.Context, repoPath, defBranch string) (strict, known bool) {
	if defBranch == "" {
		defBranch = "main"
	}
	read, state := readLiveProtection(ctx, repoPath, defBranch)
	switch state {
	case "active":
		return read.settings.StrictUpToDate, true
	case "none":
		return false, true
	}
	return false, false
}
