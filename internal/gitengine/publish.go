package gitengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"gitarc/internal/model"
)

// "Toplu yayınla": yerel dalları TEK onayla yayınlar: her dal için pushla (+ PR yoksa PR aç), sonra PR'ları sırayla kuyruk koşusuna sokar.
// Amaç, kullanıcının her dalda elle Push & PR / kuyruk planı / koşu başlat tıklamaları yapmak zorunda kalmamasıdır.
//
// Güvenlik (mevcut kurallar aynen sürer): plan SALT OKUNURDUR; yürütme yalnızca plan parmak iziyle çalışır (dal ucu değiştiyse reddedilir);
// bir adım patlarsa ilk sorunda DURUR; kuyruk koşusu kendi planını/parmak izini ve "temiz önek" kuralını uygular (çakışma/CI sorununda başlamaz);
// hiçbir yerde zorla push (--force) yok; kaydedilmemiş dosya olan aktif dal yayınlanmaz (önce commit).

// isPublishCompanion: "(yerel)" eşlik kartı = açık PR'ı olan dalda pushlanmamış commit'ler.
func isPublishCompanion(b model.BranchArc) bool { return b.ParentBranch != "" }

// publishItemFor: bir dalın yayın planı satırı; yayınlanamıyorsa Action "blocked".
func publishItemFor(b model.BranchArc, defaultBranch string) model.PublishItem {
	it := model.PublishItem{BranchID: b.ID, Branch: realBranchName(b)}
	block := func(reason string) model.PublishItem {
		it.Action, it.Reason = "blocked", reason
		return it
	}
	switch {
	case b.ID == "local-spine-unpushed":
		return block("ana daldaki yerel commit'ler Push main ile gönderilir")
	case b.ID == "local-wip-working-tree" || (strings.HasPrefix(b.ID, "local-wip-") && !isPublishCompanion(b)):
		return block("kaydedilmemiş dosyalar: önce commit edin (Çalışma Alanı)")
	case it.Branch == defaultBranch || b.LongLived:
		return block("ana/uzun ömürlü dal yayınlanmaz")
	case b.State != "open" || b.OriginGone || b.HistoryOnly:
		return block("dal birleşmiş ya da uzakta silinmiş; yeni bir dal açın")
	case !b.HasLocal:
		return block("yerel kopyası yok (zaten yalnızca uzakta)")
	case b.IsHEAD && b.UncommittedCount > 0:
		return block(fmt.Sprintf("aktif dalda %d kaydedilmemiş dosya var: önce commit edin", b.UncommittedCount))
	case b.Conflict != nil && b.Conflict.HasConflict && !b.Conflict.Resolved:
		return block("ana dalla çakışıyor; önce Çakışma Stüdyosu'ndan çözün")
	}
	if isPublishCompanion(b) {
		if b.RemoteAhead <= 0 {
			return block("pushlanacak yerel commit yok")
		}
		it.Action, it.Commits = "push", b.RemoteAhead
		if b.PR != nil {
			it.PR = b.PR.Number
		}
		return it
	}
	if b.PR != nil && b.PR.Number > 0 {
		if b.RemoteAhead <= 0 {
			return block(fmt.Sprintf("PR #%d zaten güncel (pushlanacak commit yok)", b.PR.Number))
		}
		it.Action, it.PR, it.Commits = "push", b.PR.Number, b.RemoteAhead
		return it
	}
	if b.AheadMain <= 0 {
		return block("ana dala göre yeni commit yok; yayınlanacak bir şey yok")
	}
	title := strings.TrimSpace(b.DraftPRTitle)
	if title == "" {
		title = strings.TrimSpace(b.LastCommitMsg)
	}
	if title == "" {
		title = "feat: " + it.Branch
	}
	it.Action, it.Title, it.Body, it.Commits = "push_pr", title, strings.TrimSpace(b.DraftPRBody), b.AheadMain
	return it
}

type publishCand struct {
	id         string
	name       string
	sha        string
	aheadMain  int
	commitUnix int64
}

func publishCandLess(a, b publishCand) bool {
	if a.commitUnix > 0 && b.commitUnix > 0 && a.commitUnix != b.commitUnix {
		return a.commitUnix < b.commitUnix
	}
	if (a.commitUnix > 0) != (b.commitUnix > 0) {
		return a.commitUnix > 0
	}
	if a.aheadMain != b.aheadMain {
		return a.aheadMain < b.aheadMain
	}
	return a.name < b.name
}

// sortPublishCandidates: zincirli (stacked) dalları topolojik olarak (tabandaki dal önce),
// bağımsız dalları FIFO (en eski commit önce, eşitlikte aheadMain ve ad) sıralar.
func sortPublishCandidates(cands []publishCand, isAncestor func(a, b publishCand) bool) []publishCand {
	n := len(cands)
	out := make([]publishCand, 0, n)
	if n <= 1 {
		return append(out, cands...)
	}

	inDeg := make([]int, n)
	adj := make([][]int, n)
	if isAncestor != nil {
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				if i == j {
					continue
				}
				if cands[i].sha == "" || cands[j].sha == "" || cands[i].sha == cands[j].sha {
					continue
				}
				if cands[i].aheadMain > cands[j].aheadMain {
					continue
				}
				if isAncestor(cands[i], cands[j]) {
					adj[i] = append(adj[i], j)
					inDeg[j]++
				}
			}
		}
	}

	used := make([]bool, n)
	for len(out) < n {
		best := -1
		for i := 0; i < n; i++ {
			if used[i] || inDeg[i] != 0 {
				continue
			}
			if best == -1 || publishCandLess(cands[i], cands[best]) {
				best = i
			}
		}
		if best == -1 {
			// Döngü veya beklenmeyen graf durumunda kalanları deterministik olarak ekle.
			var rest []publishCand
			for i := 0; i < n; i++ {
				if !used[i] {
					rest = append(rest, cands[i])
				}
			}
			sort.SliceStable(rest, func(i, j int) bool { return publishCandLess(rest[i], rest[j]) })
			return append(out, rest...)
		}
		used[best] = true
		out = append(out, cands[best])
		for _, nxt := range adj[best] {
			inDeg[nxt]--
		}
	}
	return out
}

func publishBranchCommitTimes(ctx context.Context, repoPath string) map[string]int64 {
	res := map[string]int64{}
	out, code, err := runCmd(ctx, repoPath, "git", "for-each-ref", "--format=%(refname:short)\t%(committerdate:unix)", "refs/heads")
	if err != nil || code != 0 {
		return res
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		name, ts, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		if unix, parseErr := strconv.ParseInt(strings.TrimSpace(ts), 10, 64); parseErr == nil && unix > 0 {
			res[strings.TrimSpace(name)] = unix
		}
	}
	return res
}

// publishCandidateIDs: varsayılan aday listesi — yayınlanabilecek (blocked olmayan) yerel dallar.
// Eşlik kartı varsa gerçek dalın kendisi (PR'lı üst kart) aday olmaz; tekrar saymamak için yalnızca eşlik kartı alınır.
// Sıralama: zincirli dallarda topolojik (tabandaki dal önce), bağımsız dallarda FIFO (eski commit önce → aheadMain → ad).
func publishCandidateIDs(snap model.CockpitSnapshot) []string {
	hasCompanion := map[string]bool{}
	for _, b := range snap.Branches {
		if isPublishCompanion(b) {
			hasCompanion[b.ParentBranch] = true
		}
	}
	var cands []publishCand
	for _, b := range snap.Branches {
		if !isPublishCompanion(b) && hasCompanion[b.Name] {
			continue
		}
		if publishItemFor(b, snap.Repo.DefaultBranch).Action != "blocked" {
			cands = append(cands, publishCand{
				id:        b.ID,
				name:      realBranchName(b),
				sha:       b.LocalSHA,
				aheadMain: b.AheadMain,
			})
		}
	}

	var isAncestor func(a, b publishCand) bool
	if snap.Repo.Mode == "live" && snap.Repo.Path != "" && len(cands) > 1 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		times := publishBranchCommitTimes(ctx, snap.Repo.Path)
		for i := range cands {
			if ts, ok := times[cands[i].name]; ok {
				cands[i].commitUnix = ts
			}
		}
		if len(cands) <= 30 {
			isAncestor = func(a, b publishCand) bool {
				_, code, _ := runCmd(ctx, snap.Repo.Path, "git", "merge-base", "--is-ancestor", a.sha, b.sha)
				return code == 0
			}
		}
	}

	sorted := sortPublishCandidates(cands, isAncestor)
	ids := make([]string, 0, len(sorted))
	for _, c := range sorted {
		ids = append(ids, c.id)
	}
	return ids
}

func publishFingerprint(items []model.PublishItem, snap model.CockpitSnapshot) string {
	shaOf := map[string]string{}
	for _, b := range snap.Branches {
		shaOf[b.ID] = b.LocalSHA
	}
	parts := make([]string, 0, len(items)+1)
	for _, it := range items {
		parts = append(parts, it.BranchID+"|"+it.Action+"|"+shaOf[it.BranchID]+"|"+fmt.Sprint(it.Commits))
	}
	parts = append(parts, snap.Repo.DefaultBranch)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// PublishPlan: SALT OKUNUR. branchIDs boşsa tüm yayınlanabilir yerel dallar; doluysa o sırayla.
func (m *Manager) PublishPlan(branchIDs []string) (model.PublishPlan, error) {
	if m.NoProject() {
		return model.PublishPlan{}, fmt.Errorf("henüz açık bir proje yok")
	}
	snap, err := m.Snapshot()
	if err != nil {
		return model.PublishPlan{}, err
	}
	plan := model.PublishPlan{Mode: snap.Repo.Mode, Items: []model.PublishItem{}}
	ids := branchIDs
	if len(ids) == 0 {
		ids = publishCandidateIDs(snap)
	}
	byID := map[string]model.BranchArc{}
	for _, b := range snap.Branches {
		byID[b.ID] = b
	}
	seen := map[string]bool{}
	for _, id := range ids {
		b, ok := byID[id]
		if !ok {
			return model.PublishPlan{}, fmt.Errorf("dal bulunamadı: %s", id)
		}
		it := publishItemFor(b, snap.Repo.DefaultBranch)
		if seen[it.Branch] {
			continue // aynı gerçek dal iki kez seçilmesin (üst kart + eşlik kartı)
		}
		seen[it.Branch] = true
		it.Position = len(plan.Items) + 1
		plan.Items = append(plan.Items, it)
	}
	blocked := 0
	for _, it := range plan.Items {
		if it.Action == "blocked" {
			blocked++
		} else {
			plan.Candidates++
		}
	}
	switch {
	case len(plan.Items) == 0:
		plan.Reason = "yayınlanacak yerel dal yok"
	case blocked > 0:
		plan.Reason = fmt.Sprintf("%d dal yayınlanamıyor (aşağıdaki nedenlere bakın); onları listeden çıkarın", blocked)
	default:
		plan.Publishable = true
		plan.Fingerprint = publishFingerprint(plan.Items, snap)
	}
	plan.Notes = append(plan.Notes, "Sıra, kuyruğun birleştirme sırasıdır: çakışma ihtimali olan dalları sonraya koyun.")
	return plan, nil
}

// PublishRunWithMode: planı seçilen kipte yürütür ("serial" | "pr_only" | "batch_queue").
// confirm, PublishPlan'ın Fingerprint'i olmalıdır.
func (m *Manager) PublishRunWithMode(branchIDs []string, confirm, mode string) (model.PublishResult, error) {
	normMode := strings.ToLower(strings.TrimSpace(mode))
	if normMode == "" {
		normMode = "pr_only"
	}
	if normMode != "serial" && normMode != "pr_only" && normMode != "batch_queue" {
		return model.PublishResult{}, fmt.Errorf("geçersiz yayın kipi: %q (serial | pr_only | batch_queue)", mode)
	}
	plan, err := m.PublishPlan(branchIDs)
	if err != nil {
		return model.PublishResult{}, err
	}
	if !plan.Publishable {
		err := fmt.Errorf("yayınlanamaz: %s", plan.Reason)
		m.recordLog("error", "Toplu Yayınla", "", err.Error(), "")
		return model.PublishResult{}, err
	}
	if confirm == "" || confirm != plan.Fingerprint {
		err := fmt.Errorf("yayın planı değişti veya onaylanmadı (dal ucu ilerlemiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey yapılmadı")
		m.recordLog("error", "Toplu Yayınla", "", err.Error(), "")
		return model.PublishResult{}, err
	}

	if normMode == "serial" {
		run, err := m.StartSerialPublishQueueRun(plan)
		if err != nil {
			m.recordLog("error", "Tek-Tek Yayınla", "", err.Error(), "")
			return model.PublishResult{}, err
		}
		steps := make([]model.PublishStep, 0, len(plan.Items))
		for _, it := range plan.Items {
			steps = append(steps, model.PublishStep{
				Branch:  it.Branch,
				Action:  it.Action,
				OK:      true,
				PR:      it.PR,
				Message: "tek-tek boru hattına alındı (sırası gelince yayınlanıp birleştirilecek)",
			})
		}
		res := model.PublishResult{
			Steps:        steps,
			Completed:    true,
			QueueStarted: true,
			QueueNote:    fmt.Sprintf("Tek-tek boru hattı başladı (%d dal · aynı anda 1 PR/CI)", len(run.Items)),
		}
		if snap, err := m.Snapshot(); err == nil {
			res.Snapshot = &snap
		}
		return res, nil
	}

	startQueue := normMode == "batch_queue"
	res := model.PublishResult{Steps: []model.PublishStep{}}
	for _, it := range plan.Items {
		step := model.PublishStep{Branch: it.Branch, Action: it.Action, PR: it.PR}
		if _, err := m.PromoteBranchWithMeta(it.BranchID, it.Title, it.Body); err != nil {
			step.Message = err.Error()
			res.Steps = append(res.Steps, step)
			res.QueueNote = "Kuyruk başlatılmadı: ilk sorunda durdu."
			m.recordLog("error", "Toplu Yayınla", it.Branch, err.Error(), "")
			return res, nil // kısmi sonuç hata değil rapordur (önceki dallar yayınlandı)
		}
		step.OK = true
		if it.Action == "push_pr" {
			step.Message = "pushlandı, PR açıldı"
		} else {
			step.Message = "pushlandı; mevcut PR güncellendi"
		}
		res.Steps = append(res.Steps, step)
	}
	res.Completed = true
	m.recordLog("ok", "Toplu Yayınla", "", fmt.Sprintf("%d dal yayınlandı", len(plan.Items)), "")

	if !startQueue {
		res.QueueNote = "Kuyruk başlatılmadı (istenmedi)."
	} else {
		res.QueueStarted, res.QueueNote = m.publishStartQueue(plan.Items, &res)
	}
	if snap, err := m.Snapshot(); err == nil {
		res.Snapshot = &snap
	}
	return res, nil
}

// PublishRun: planı YÜRÜTÜR. confirm, PublishPlan'ın Fingerprint'i olmalıdır. startQueue ise PR'lar açıldıktan sonra kuyruk koşusu başlatılır.
func (m *Manager) PublishRun(branchIDs []string, confirm string, startQueue bool) (model.PublishResult, error) {
	mode := "pr_only"
	if startQueue {
		mode = "batch_queue"
	}
	return m.PublishRunWithMode(branchIDs, confirm, mode)
}

// publishWait: PR bilgisi anlık görüntüye gelene kadar (arka plan gh sorgusu) bekler.
var publishWait = 25 * time.Second

// publishStartQueue: PR'lar anlık görüntüde görününce kuyruk koşusunu planlayıp başlatır. Başlatamazsa nedenini döndürür (PR'lar yine de açıktır).
func (m *Manager) publishStartQueue(items []model.PublishItem, res *model.PublishResult) (bool, string) {
	deadline := time.Now().Add(publishWait)
	var ids []string
	for {
		snap, err := m.Snapshot()
		if err != nil {
			return false, "kuyruk başlatılamadı: " + err.Error()
		}
		ids = ids[:0]
		pr := map[string]int{}
		for _, it := range items {
			for _, b := range snap.Branches {
				if b.Name == it.Branch && !isPublishCompanion(b) && b.State == "open" && b.PR != nil && b.PR.Number > 0 {
					ids = append(ids, b.ID)
					pr[it.Branch] = b.PR.Number
				}
			}
		}
		if len(ids) == len(items) {
			for i := range res.Steps {
				if n := pr[res.Steps[i].Branch]; n > 0 {
					res.Steps[i].PR = n
				}
			}
			break
		}
		if time.Now().After(deadline) {
			return false, "kuyruk başlatılamadı: PR bilgisi GitHub'dan henüz gelmedi; birkaç saniye sonra 🚦 Kuyruk penceresinden başlatın"
		}
		time.Sleep(500 * time.Millisecond)
	}
	if live, ok := m.activeLiveRepo(); ok {
		if snap, err := m.Snapshot(); err == nil {
			remote := snap.Repo.RemoteName
			if remote == "" {
				remote = "origin"
			}
			ctxFetch, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			_, _ = gitFetchRetry(ctxFetch, live.path, remote)
			cancel()
		}
	}
	plan, err := m.QueueRunPlan(ids)
	if err != nil {
		return false, "kuyruk planı hesaplanamadı: " + err.Error()
	}
	if !plan.Startable {
		return false, "kuyruk başlatılmadı: " + plan.Reason
	}
	if _, err := m.StartQueueRun(ids, plan.Fingerprint); err != nil {
		return false, "kuyruk başlatılamadı: " + err.Error()
	}
	if len(plan.Excluded) > 0 {
		return true, fmt.Sprintf("kuyruk koşusu başladı (%d PR); %d PR sorunlu olduğu için dışarıda", len(plan.Items), len(plan.Excluded))
	}
	return true, fmt.Sprintf("kuyruk koşusu başladı (%d PR)", len(plan.Items))
}
