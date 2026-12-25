package gitengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gitarc/internal/model"
)

// Merge kuyruğu 3b: OTOMATİK DÖNGÜ ("ilk sorunda dur").
//
// Kullanıcı bir kez onaylar; sunucu, onaylanan PR'ları SIRAYLA işler: her PR için 3a adımlarını (güncelle → CI bekle →
// birleştir) kendisi uygular, sonra sıradakine geçer. Güvenlik çizgisi:
//   - Başlatmak plan parmak iziyle olur (sıralı dal + uç listesi + ana dal ucu); durum değiştiyse hiçbir şey başlamaz.
//   - Her adım 3a'nın kurallarıyla yapılır (parmak izi, `git fetch` + yeniden hesap, `--match-head-commit`, koruma atlatma yok).
//   - Koşu YALNIZCA planın sorunsuz önekini içerir; ilk sorunda (çakışma, kırmızı CI, inceleme engeli, dışarıdan değişen
//     dal ucu, kapanan PR, okunamayan durum, zaman aşımı, değişen proje) durur ve hiçbir şeyi zorlamaz.
//   - CI beklerken zaman aşımı vardır (varsayılan 30 dk); CI bilinmiyorsa yeşil varsayılmaz (3a: "wait").
//   - Uygulama kapanırsa koşu KENDİLİĞİNDEN devam etmez: açılışta "interrupted" görünür, kullanıcı yeniden planlayıp onaylar.
//   - Proje başına tek koşu; `.git/gitarc_queue_run.json` kalıcıdır. Durdurma her zaman serbesttir (güvenliği artırır).

var (
	queueRunPoll = 20 * time.Second
	queueRunWait = 30 * time.Minute
)

const maxQueueRunEvents = 200

// queueRunStaleAfter: dosyada "running" yazan ama bu süreçte çalışmayan bir koşu, bu süredir güncellenmemişse (kalp atışı
// her bekleme turunda yazılır) uygulama kapanmış sayılır. Süre dolmadıysa koşu BAŞKA bir süreçte (örn. MCP sunucusu) sürüyordur.
var queueRunStaleAfter = 5 * time.Minute

// ---- saf döngü çekirdeği (testlenebilir) ----

type queueRunDeps struct {
	plan           func(branchID string) (model.QueueStepPlan, error)
	apply          func(branchID, confirm string) error
	head           func(branchID string) string
	publish        func(it model.QueueRunItem) (resolvedBranchID string, prNumber int, headSHA string, err error)
	rerunCancelled func(branchID string, runIDs []string) error
	sameProject    func() bool
	now            func() time.Time
	sleep          func(ctx context.Context, d time.Duration) bool // false: iptal edildi
	poll, wait     time.Duration
	emit           func(model.QueueRunEvent)
	progress       func(current, merged int)
}

type queueRunOutcome struct{ Status, Reason string }

func runQueueLoop(ctx context.Context, items []model.QueueRunItem, d queueRunDeps) queueRunOutcome {
	expected := map[string]string{}
	cancelledRetries := map[string]int{}
	for _, it := range items {
		expected[it.BranchID] = it.HeadSHA
	}
	label := func(it model.QueueRunItem) string {
		if it.PR > 0 {
			return fmt.Sprintf("#%d %s", it.PR, it.Branch)
		}
		return it.Branch
	}
	stopped := queueRunOutcome{"stopped", "kullanıcı durdurdu"}
	merged := 0
outer:
	for idx, it := range items {
		d.progress(idx, merged)
		if it.PublishFirst {
			if ctx.Err() != nil {
				return stopped
			}
			if d.sameProject != nil && !d.sameProject() {
				return queueRunOutcome{"blocked", "etkin proje değişti; koşu durduruldu (başka projeye işlem gitmesin)"}
			}
			if d.publish == nil {
				return queueRunOutcome{"blocked", fmt.Sprintf("%s için tek-tek yayın desteği kullanılamıyor", label(it))}
			}
			resolvedID, prNum, headSHA, err := d.publish(it)
			if err != nil {
				return queueRunOutcome{"blocked", fmt.Sprintf("%s yayınlanamadı (tek-tek boru hattı): %v", label(it), err)}
			}
			if resolvedID != "" {
				it.BranchID = resolvedID
			}
			if prNum > 0 {
				it.PR = prNum
			}
			expected[it.BranchID] = headSHA
			it.PublishFirst = false
			d.emit(model.QueueRunEvent{Kind: "info", Branch: it.Branch, PR: it.PR, Message: fmt.Sprintf("%s yayınlandı (tek-tek); CI bekleniyor", label(it))})
		}
		waitStart := d.now()
		lastWait := ""
		for {
			if ctx.Err() != nil {
				return stopped
			}
			if d.sameProject != nil && !d.sameProject() {
				return queueRunOutcome{"blocked", "etkin proje değişti; koşu durduruldu (başka projeye işlem gitmesin)"}
			}
			plan, err := d.plan(it.BranchID)
			if err != nil {
				return queueRunOutcome{"blocked", fmt.Sprintf("%s için plan alınamadı: %v", label(it), err)}
			}
			if exp := expected[it.BranchID]; exp != "" && plan.HeadSHA != "" && plan.HeadSHA != exp {
				return queueRunOutcome{"blocked", fmt.Sprintf("%s dalının ucu onaylanandan farklı (beklenen %s, bulunan %s): biri dışarıdan push etmiş olabilir", label(it), shortSHA(exp), shortSHA(plan.HeadSHA))}
			}
			switch plan.Action {
			case "blocked":
				// Kuyruktaki önceki bir dalın birleşmesiyle bu dalın commit'leri zaten ana dala girdiyse durmadan atla;
				// kapatılmış/silinmiş belirsiz PR'larda ("birleşmiş ya da silinmiş") asla merged++ sayma.
				if isAlreadyMergedReason(plan.Reason) {
					merged++
					d.emit(model.QueueRunEvent{Kind: "merge", Branch: it.Branch, PR: it.PR, Message: fmt.Sprintf("%s zaten birleşmiş (atlandı)", label(it))})
					continue outer
				}
				// Yalnızca CANCELLED (runner kapasitesi iptali) için en fazla 1 otomatik yeniden tetikleme; gerçek FAILURE asla denenmez.
				if plan.CI == "CANCELLED" && d.rerunCancelled != nil && cancelledRetries[it.BranchID] < 1 {
					cancelledRetries[it.BranchID]++
					rerunErr := d.rerunCancelled(it.BranchID, plan.CancelledRunIDs)
					if rerunErr == nil {
						waitStart, lastWait = d.now(), ""
						d.emit(model.QueueRunEvent{Kind: "wait", Branch: it.Branch, PR: it.PR, Message: fmt.Sprintf("%s: CI iptal edildi (runner kapasitesi); 1 kez otomatik yeniden tetiklendi, bekleniyor", label(it))})
						if !d.sleep(ctx, d.poll) {
							return stopped
						}
						continue
					}
					return queueRunOutcome{"blocked", fmt.Sprintf("%s: %s (otomatik yeniden deneme başarısız: %v)", label(it), plan.Reason, rerunErr)}
				}
				return queueRunOutcome{"blocked", fmt.Sprintf("%s: %s", label(it), plan.Reason)}
			case "wait":
				if d.now().Sub(waitStart) > d.wait {
					return queueRunOutcome{"timeout", fmt.Sprintf("%s için CI %d dk içinde bitmedi (%s)", label(it), int(d.wait.Minutes()), plan.Reason)}
				}
				if plan.Reason != lastWait {
					lastWait = plan.Reason
					d.emit(model.QueueRunEvent{Kind: "wait", Branch: it.Branch, PR: it.PR, Message: fmt.Sprintf("%s: %s", label(it), plan.Reason)})
				}
				if !d.sleep(ctx, d.poll) {
					return stopped
				}
			case "update", "merge":
				if err := d.apply(it.BranchID, plan.Fingerprint); err != nil {
					return queueRunOutcome{"blocked", fmt.Sprintf("%s adımı uygulanamadı: %v", label(it), err)}
				}
				waitStart, lastWait = d.now(), ""
				if plan.Action == "update" {
					nextHead := d.head(it.BranchID)
					if expected[it.BranchID] != "" && nextHead == "" {
						return queueRunOutcome{"blocked", fmt.Sprintf("%s güncellendi ancak yeni dal ucu okunamadı; güvenlik için durduruldu", label(it))}
					}
					expected[it.BranchID] = nextHead
					d.emit(model.QueueRunEvent{Kind: "update", Branch: it.Branch, PR: it.PR, Message: fmt.Sprintf("%s main'e göre güncellendi; CI yeniden başladı", label(it))})
					continue
				}
				merged++
				d.emit(model.QueueRunEvent{Kind: "merge", Branch: it.Branch, PR: it.PR, Message: fmt.Sprintf("%s birleştirildi", label(it))})
				continue outer
			default:
				return queueRunOutcome{"blocked", fmt.Sprintf("%s için bilinmeyen adım: %q", label(it), plan.Action)}
			}
		}
	}
	d.progress(len(items), merged)
	return queueRunOutcome{"completed", ""}
}

// ---- plan ----

func queueRunFingerprint(items []model.QueueRunItem, baseSHA string) string {
	parts := []string{baseSHA}
	for _, it := range items {
		parts = append(parts, it.BranchID+"|"+it.HeadSHA)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// QueueRunPlan: SALT OKUNUR. Verilen sırayla (boşsa tüm açık PR'lar) otomatik koşunun planı.
func (m *Manager) QueueRunPlan(branchIDs []string) (model.QueueRunPlan, error) {
	qp, err := m.QueuePlan(branchIDs)
	if err != nil {
		return model.QueueRunPlan{}, err
	}
	plan := model.QueueRunPlan{
		Mode: qp.Mode, BaseBranch: qp.BaseBranch,
		PollSeconds: int(queueRunPoll / time.Second), TimeoutMinutes: int(queueRunWait / time.Minute),
		Items: []model.QueueRunItem{},
	}
	limit := len(qp.Items)
	if qp.StopsAt > 0 {
		limit = qp.StopsAt - 1
	}
	live, isLive := m.activeLiveRepo()
	remote, base := "origin", qp.BaseBranch
	if isLive {
		if snap, err := m.Snapshot(); err == nil && snap.Repo.RemoteName != "" {
			remote = snap.Repo.RemoteName
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	nonGitHub := isLive && isNonGitHubLiveRepo(ctx, live.path, remote)
	cut := ""
	for i, it := range qp.Items {
		ri := model.QueueRunItem{Position: i + 1, BranchID: it.BranchID, Branch: it.Branch, PR: it.PR, Title: it.Title}
		if isLive && i < limit {
			ri.HeadSHA, _ = revParse(ctx, live.path, remote+"/"+it.Branch)
		}
		if i >= limit {
			plan.Excluded = append(plan.Excluded, ri)
			continue
		}
		if it.PR <= 0 && !nonGitHub {
			plan.Excluded = append(plan.Excluded, ri)
			if cut == "" {
				cut = fmt.Sprintf("%s açık bir PR'a bağlı değil; koşu PR'sız dalı birleştirmez", it.Branch)
			}
			limit = i
			continue
		}
		plan.Items = append(plan.Items, ri)
	}
	if isLive {
		plan.BaseSHA, _ = revParse(ctx, live.path, remote+"/"+base)
		for _, it := range plan.Items {
			if it.HeadSHA == "" {
				plan.Reason = fmt.Sprintf("%s dalının uzak ucu okunamadı (git fetch gerekebilir); koşu başlatılamaz", it.Branch)
			}
		}
	} else {
		plan.BaseSHA = "sim"
	}
	switch {
	case len(plan.Items) == 0:
		plan.Reason = "kuyruğun ilk PR'ı sorunsuz birleşemiyor; koşu başlatılamaz"
		if cut != "" {
			plan.Reason = cut
		}
	case plan.Reason == "":
		plan.Startable = true
		plan.Fingerprint = queueRunFingerprint(plan.Items, plan.BaseSHA)
	}
	if cut != "" && len(plan.Items) > 0 {
		plan.Notes = append(plan.Notes, cut)
	}
	if len(plan.Excluded) > 0 {
		plan.Notes = append(plan.Notes, fmt.Sprintf("%d PR koşuya girmez (ilk sorunlu PR ve sonrakiler); koşu bitince yeniden planlayın.", len(plan.Excluded)))
	}
	plan.Notes = append(plan.Notes,
		"Her PR için sırayla: gerekirse dalı main'e göre güncelle (uzak PR dalına push) → CI yeşil olana kadar bekle → PR'ı birleştir (--match-head-commit; koruma atlatılmaz).",
		fmt.Sprintf("İlk sorunda durur (çakışma, kırmızı CI, inceleme engeli, dışarıdan değişen dal ucu, zaman aşımı); CI beklemesi en fazla %d dk. CI bilinmiyorsa yeşil varsayılmaz.", plan.TimeoutMinutes),
		"GitArc kapanırsa koşu kendiliğinden devam etmez; yeniden planlayıp onaylarsınız. İstediğiniz an durdurabilirsiniz.")
	return plan, nil
}

// ---- koşu durumu ----

type activeQueueRun struct {
	cancel context.CancelFunc
	done   chan struct{}
}

type queueRunStore struct {
	mu     sync.Mutex
	active map[string]*activeQueueRun
	state  map[string]*model.QueueRun
}

func (m *Manager) qr() *queueRunStore {
	m.qrOnce.Do(func() {
		m.qrStore = &queueRunStore{active: map[string]*activeQueueRun{}, state: map[string]*model.QueueRun{}}
	})
	return m.qrStore
}

func queueRunKey(live *repoEntry, isLive bool) string {
	if isLive {
		return live.path
	}
	return "simulation"
}

func queueRunFile(repoPath string) string {
	return filepath.Join(gitDirOrDefault(repoPath), "gitarc_queue_run.json")
}

func persistQueueRun(live *repoEntry, isLive bool, run *model.QueueRun) {
	if !isLive || run == nil {
		return
	}
	if b, err := json.MarshalIndent(run, "", "  "); err == nil {
		_ = os.WriteFile(queueRunFile(live.path), b, 0o644)
	}
}

func queueRunStale(r *model.QueueRun) bool {
	t, err := time.Parse(time.RFC3339, r.UpdatedAt)
	return err != nil || time.Since(t) > queueRunStaleAfter
}

func copyQueueRun(r *model.QueueRun) *model.QueueRun {
	if r == nil {
		return nil
	}
	c := *r
	c.Items = append([]model.QueueRunItem(nil), r.Items...)
	c.Events = append([]model.QueueRunEvent(nil), r.Events...)
	return &c
}

// QueueRunStatus: etkin projenin son koşusu (yoksa nil). Dosyada "running" kalmış ama çalışan koşu yoksa (uygulama
// kapanmış) "interrupted" olarak işaretlenir; kendiliğinden devam ETMEZ.
func (m *Manager) QueueRunStatus() (*model.QueueRun, error) {
	live, isLive := m.activeLiveRepo()
	if !isLive && m.NoProject() {
		return nil, fmt.Errorf("henüz açık bir proje yok")
	}
	key := queueRunKey(live, isLive)
	s := m.qr()
	s.mu.Lock()
	defer s.mu.Unlock()
	run := s.state[key]
	if run == nil && isLive {
		if b, err := os.ReadFile(queueRunFile(live.path)); err == nil {
			var r model.QueueRun
			if json.Unmarshal(b, &r) == nil && r.ID != "" {
				run = &r
				s.state[key] = run
			}
		}
	}
	if run != nil && run.Status == "running" && s.active[key] == nil && queueRunStale(run) {
		run.Status = "interrupted"
		run.StopReason = "GitArc kapandı ya da yeniden başladı; koşu kendiliğinden devam etmez. Yeniden planlayıp onaylayın."
		run.FinishedAt = time.Now().Format(time.RFC3339)
		persistQueueRun(live, isLive, run)
	}
	return copyQueueRun(run), nil
}

// StartQueueRun: onaylanan planı ARKA PLANDA çalıştırmaya başlar. confirm, QueueRunPlan'ın Fingerprint'i olmalıdır.
func (m *Manager) StartQueueRun(branchIDs []string, confirm string) (*model.QueueRun, error) {
	live, isLive := m.activeLiveRepo()
	if !isLive && m.NoProject() {
		return nil, fmt.Errorf("henüz açık bir proje yok")
	}
	key := queueRunKey(live, isLive)
	s := m.qr()
	s.mu.Lock()
	if s.active[key] != nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("bu projede zaten çalışan bir kuyruk koşusu var; önce durdurun ya da bitmesini bekleyin")
	}
	s.mu.Unlock()
	if cur, _ := m.QueueRunStatus(); cur != nil && cur.Status == "running" {
		return nil, fmt.Errorf("bu projede zaten çalışan bir kuyruk koşusu var (başka bir süreçte, örn. MCP; orada durdurun)")
	}

	if isLive {
		// Plan, uzaktaki GÜNCEL uçlara göre yeniden hesaplanır; durum değiştiyse parmak izi tutmaz.
		snap, err := m.Snapshot()
		if err != nil {
			return nil, err
		}
		remote := snap.Repo.RemoteName
		if remote == "" {
			remote = "origin"
		}
		fctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		out, ferr := gitFetchRetry(fctx, live.path, remote)
		cancel()
		if ferr != nil {
			err := fmt.Errorf("uzak depo okunamadı (git fetch): %s", shortErr(out, ferr))
			m.recordLog("error", "Kuyruk Koşusu", "", err.Error(), "")
			return nil, err
		}
	}
	plan, err := m.QueueRunPlan(branchIDs)
	if err == nil && !plan.Startable {
		err = fmt.Errorf("koşu başlatılamaz: %s", plan.Reason)
	}
	if err == nil && (confirm == "" || confirm != plan.Fingerprint) {
		err = fmt.Errorf("koşu planı değişti veya onaylanmadı (dal ucu ya da main ilerlemiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey başlatılmadı")
	}
	if err != nil {
		m.recordLog("error", "Kuyruk Koşusu", "", err.Error(), "")
		return nil, err
	}

	now := time.Now()
	run := &model.QueueRun{
		ID: fmt.Sprintf("run-%d", now.UnixNano()), Status: "running", Mode: plan.Mode, Items: plan.Items,
		StartedAt: now.Format(time.RFC3339), UpdatedAt: now.Format(time.RFC3339), TimeoutMinutes: plan.TimeoutMinutes,
		Events: []model.QueueRunEvent{{Time: now.Format(time.RFC3339), Kind: "info", Message: fmt.Sprintf("Koşu başladı: %d PR sırayla işlenecek", len(plan.Items))}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	act := &activeQueueRun{cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	if s.active[key] != nil { // iki eşzamanlı başlatma isteği
		s.mu.Unlock()
		cancel()
		return nil, fmt.Errorf("bu projede zaten çalışan bir kuyruk koşusu var")
	}
	s.active[key], s.state[key] = act, run
	persistQueueRun(live, isLive, run)
	snapshot := copyQueueRun(run) // goroutine başlamadan, kilit altında kopya: koşu durumunu eşzamanlı değiştirir
	s.mu.Unlock()
	m.recordLog("ok", "Kuyruk Koşusu", "", snapshot.Events[0].Message, "")

	go m.driveQueueRun(ctx, key, live, isLive, run, act)
	return snapshot, nil
}

// StartSerialPublishQueueRun: tek-tek (CI dostu) yayınla & birleştir koşusunu başlatır.
// Her dal sırası gelince yerelde güncel ana dal üstüne birleştirilip push+PR açılır, CI yeşil olunca birleştirilir; aynı anda en fazla 1 PR/CI koşar.
func (m *Manager) StartSerialPublishQueueRun(plan model.PublishPlan) (*model.QueueRun, error) {
	live, isLive := m.activeLiveRepo()
	if !isLive && m.NoProject() {
		return nil, fmt.Errorf("henüz açık bir proje yok")
	}
	key := queueRunKey(live, isLive)
	s := m.qr()
	s.mu.Lock()
	if s.active[key] != nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("bu projede zaten çalışan bir kuyruk koşusu var; önce durdurun ya da bitmesini bekleyin")
	}
	s.mu.Unlock()
	if cur, _ := m.QueueRunStatus(); cur != nil && cur.Status == "running" {
		return nil, fmt.Errorf("bu projede zaten çalışan bir kuyruk koşusu var (başka bir süreçte, örn. MCP; orada durdurun)")
	}
	if !plan.Publishable || len(plan.Items) == 0 {
		return nil, fmt.Errorf("tek-tek boru hattı başlatılamaz: %s", plan.Reason)
	}
	items := make([]model.QueueRunItem, 0, len(plan.Items))
	for i, it := range plan.Items {
		items = append(items, model.QueueRunItem{
			Position:     i + 1,
			BranchID:     it.BranchID,
			Branch:       it.Branch,
			PR:           it.PR,
			Title:        it.Title,
			PublishFirst: true,
			PublishTitle: it.Title,
			PublishBody:  it.Body,
		})
	}
	now := time.Now()
	run := &model.QueueRun{
		ID: fmt.Sprintf("run-%d", now.UnixNano()), Status: "running", Mode: plan.Mode, Items: items,
		StartedAt: now.Format(time.RFC3339), UpdatedAt: now.Format(time.RFC3339), TimeoutMinutes: int(queueRunWait / time.Minute),
		Events: []model.QueueRunEvent{{Time: now.Format(time.RFC3339), Kind: "info", Message: fmt.Sprintf("Tek-tek boru hattı başladı: %d dal sırayla yayınlanıp birleştirilecek (aynı anda 1 PR/CI)", len(items))}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	act := &activeQueueRun{cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	if s.active[key] != nil {
		s.mu.Unlock()
		cancel()
		return nil, fmt.Errorf("bu projede zaten çalışan bir kuyruk koşusu var")
	}
	s.active[key], s.state[key] = act, run
	persistQueueRun(live, isLive, run)
	snapshot := copyQueueRun(run)
	s.mu.Unlock()
	m.recordLog("ok", "Tek-Tek Yayınla", "", snapshot.Events[0].Message, "")

	go m.driveQueueRun(ctx, key, live, isLive, run, act)
	return snapshot, nil
}

// prepareBranchForSerialPublish updates branchName locally on top of remote/defaultBranch inside an isolated worktree
// (zero-touch to user's working tree) before pushing and opening its PR, so .gitattributes merge drivers resolve cleanly
// and only ONE CI run is triggered on GitHub.
func (m *Manager) prepareBranchForSerialPublish(ctx context.Context, repoPath, remote, branchName string) error {
	fctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	_, _ = gitFetchRetry(fctx, repoPath, remote)
	cancel()

	defBranch := detectDefaultBranch(ctx, repoPath)
	baseRef := remote + "/" + defBranch
	cntOut, _, err := runCmd(ctx, repoPath, "git", "rev-list", "--count", branchName+".."+baseRef)
	if err != nil {
		return nil // uzak ana dal henüz okunamıyorsa PromoteBranchWithMeta kendi denetimini yapar
	}
	if strings.TrimSpace(cntOut) == "0" || strings.TrimSpace(cntOut) == "" {
		return nil
	}

	wtDir, wtCleanup, err := openTempWorktree(ctx, repoPath, "gitarc-serial-pub-*", branchName, "")
	if err != nil {
		return err
	}
	defer wtCleanup()
	if out, _, err := runCmd(ctx, wtDir, "git", "merge", "--no-edit", baseRef); err != nil {
		return fmt.Errorf("ana dalla çakışıyor; PR açılmadı, önce Çakışma Stüdyosu'ndan çözün (%s)", firstLine(out))
	}
	shaOut, _, err := runCmd(ctx, wtDir, "git", "rev-parse", "HEAD")
	if err != nil {
		return fmt.Errorf("yeni commit SHA alınamadı: %w", err)
	}
	newSHA := strings.TrimSpace(shaOut)

	adv, advErr := advanceLocalBranchSafe(ctx, repoPath, branchName, newSHA, m.IsTeamMode())
	if advErr != nil {
		return advErr
	}
	if adv.Updated {
		return nil
	}
	// Kirli HEAD, kirli bağlı worktree veya -team modunda çalışma ağacına dokunmadan uzak dala pushla.
	if _, err := checkPushRemote(ctx, repoPath, remote); err != nil {
		return err
	}
	if out, _, err := runCmd(ctx, wtDir, "git", "push", remote, newSHA+":refs/heads/"+branchName); err != nil {
		return fmt.Errorf("güncellenen dal pushlanamadı: %s", strings.TrimSpace(out))
	}
	return nil
}

// pinnedFor: yalnızca BU projeye sabitlenmiş bir Yönetici kopyası. Kuyruk koşusu adımları (plan/uygula/güncelle/birleştir) "etkin proje"
// üzerinden çalışır; kullanıcı arayüzde başka projeye geçince (sunucuda tek etkin proje var) koşu YANLIŞ projeye işlem yapmasın ya da
// durmasın diye koşu kendi sabitlenmiş kopyasını kullanır. Günlük ana Yönetici'ye iletilir, koşu deposu (qrStore) paylaşılır.
func (m *Manager) pinnedFor(live *repoEntry) *Manager {
	store := m.qr()
	m.mu.RLock()
	defer m.mu.RUnlock()
	pm := &Manager{
		activeRepoID: live.id,
		liveRepos:    []repoEntry{*live},
		teamMode:     m.teamMode,
		parent:       m,
		qrStore:      store,
	}
	pm.qrOnce.Do(func() {}) // paylaşılan depo hazır; yenisi oluşturulmasın
	return pm
}

func (m *Manager) driveQueueRun(ctx context.Context, key string, live *repoEntry, isLive bool, run *model.QueueRun, act *activeQueueRun) {
	s := m.qr()
	defer close(act.done)
	// Canlı koşu kendi projesine SABİTLENİR: başka projeye geçmek koşuyu durdurmaz ve işlem yanlış projeye gitmez.
	step := m
	if isLive {
		step = m.pinnedFor(live)
	}
	update := func(f func(r *model.QueueRun)) {
		s.mu.Lock()
		f(run)
		run.UpdatedAt = time.Now().Format(time.RFC3339)
		persistQueueRun(live, isLive, run)
		s.mu.Unlock()
	}
	remote := "origin"
	if isLive {
		if snap, err := step.Snapshot(); err == nil && snap.Repo.RemoteName != "" {
			remote = snap.Repo.RemoteName
		}
	}
	byID := map[string]model.QueueRunItem{}
	var byIDMu sync.Mutex
	for _, it := range run.Items {
		byID[it.BranchID] = it
	}
	getItem := func(id string) model.QueueRunItem {
		byIDMu.Lock()
		defer byIDMu.Unlock()
		return byID[id]
	}
	updatePublishedItem := func(oldID string, resolvedID string, prNum int, headSHA string) {
		byIDMu.Lock()
		it := byID[oldID]
		if resolvedID != "" {
			it.BranchID = resolvedID
		}
		if prNum > 0 {
			it.PR = prNum
		}
		it.HeadSHA = headSHA
		it.PublishFirst = false
		byID[it.BranchID] = it
		byIDMu.Unlock()
		update(func(r *model.QueueRun) {
			for i := range r.Items {
				if r.Items[i].BranchID == oldID || r.Items[i].Branch == it.Branch {
					r.Items[i].BranchID = it.BranchID
					r.Items[i].PR = it.PR
					r.Items[i].HeadSHA = headSHA
					r.Items[i].PublishFirst = false
					break
				}
			}
		})
	}
	deps := queueRunDeps{
		plan: func(id string) (model.QueueStepPlan, error) {
			if isLive {
				fctx, cancel := context.WithTimeout(ctx, 60*time.Second)
				defer cancel()
				_, _ = gitFetchRetry(fctx, live.path, remote) // eşzamanlı arka plan fetch kilit yarışında yeniden dener
			}
			it := getItem(id)
			return step.queueStepPlanWithKnownPR(id, it.Branch, it.PR)
		},
		apply: func(id, fp string) error {
			it := getItem(id)
			_, err := step.queueStepApplyWithKnownPR(id, it.Branch, fp, it.PR)
			return err
		},
		publish: func(it model.QueueRunItem) (string, int, string, error) {
			if isLive {
				if err := step.prepareBranchForSerialPublish(ctx, live.path, remote, it.Branch); err != nil {
					return "", 0, "", err
				}
			}
			if _, err := step.PromoteBranchWithMeta(it.BranchID, it.PublishTitle, it.PublishBody); err != nil {
				return "", 0, "", err
			}
			if !isLive {
				snap, err := step.Snapshot()
				if err != nil {
					return it.BranchID, it.PR, "", nil
				}
				for _, b := range snap.Branches {
					if b.Name == it.Branch && !isPublishCompanion(b) {
						prNum := 0
						if b.PR != nil {
							prNum = b.PR.Number
						}
						updatePublishedItem(it.BranchID, b.ID, prNum, "")
						return b.ID, prNum, "", nil
					}
				}
				updatePublishedItem(it.BranchID, it.BranchID, it.PR, "")
				return it.BranchID, it.PR, "", nil
			}
			deadline := time.Now().Add(publishWait)
			for {
				snap, err := step.Snapshot()
				if err == nil {
					for _, b := range snap.Branches {
						if b.Name == it.Branch && !isPublishCompanion(b) && b.State == "open" && b.PR != nil && b.PR.Number > 0 {
							hctx, cancel := context.WithTimeout(ctx, 20*time.Second)
							sha, _ := revParse(hctx, live.path, remote+"/"+it.Branch)
							cancel()
							updatePublishedItem(it.BranchID, b.ID, b.PR.Number, sha)
							return b.ID, b.PR.Number, sha, nil
						}
					}
				}
				if time.Now().After(deadline) {
					return "", 0, "", fmt.Errorf("PR bilgisi GitHub'dan henüz gelmedi; birkaç saniye sonra 🚦 Kuyruk penceresinden devam edin")
				}
				if !func() bool {
					t := time.NewTimer(500 * time.Millisecond)
					defer t.Stop()
					select {
					case <-ctx.Done():
						return false
					case <-t.C:
						return true
					}
				}() {
					return "", 0, "", fmt.Errorf("kullanıcı durdurdu")
				}
			}
		},
		rerunCancelled: func(id string, runIDs []string) error {
			if !isLive {
				return fmt.Errorf("simülasyonda yeniden çalıştırılacak GitHub Actions koşusu yok")
			}
			item := getItem(id)
			rctx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			// 1. Öncelik: statusCheckRollup.detailsUrl üzerinden çıkarılan kesin Actions run ID'leri.
			// GitHub, tek bir işi CANCELLED olan üst koşuyu `gh run list`'te conclusion="failure" raporlayabildiği için bu yol esastır.
			if len(runIDs) > 0 {
				for _, runID := range runIDs {
					if _, err := step.RerunFailedCI(runID, id); err != nil {
						if out, _, rerr := runGH(rctx, live.path, remote, "run", "rerun", runID); rerr != nil {
							return fmt.Errorf("run #%s yeniden tetiklenemedi: %s", runID, firstLine(out))
						}
						InvalidateGHCache(live.path)
					}
				}
				return nil
			}
			// 2. Yedek: detailsUrl gelmediyse headSha eşleşen (yoksa en güncel) cancelled/failure koşusunu bul.
			if item.Branch == "" {
				return fmt.Errorf("dal adı bulunamadı")
			}
			out, _, err := runGH(rctx, live.path, remote, "run", "list", "--branch", item.Branch, "--limit", "5", "--json", "databaseId,conclusion,headSha")
			if err != nil {
				return err
			}
			var runs []struct {
				DatabaseID int64  `json:"databaseId"`
				Conclusion string `json:"conclusion"`
				HeadSHA    string `json:"headSha"`
			}
			if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &runs); err != nil {
				return err
			}
			pick := func(requireSHA bool) int64 {
				for _, r := range runs {
					if r.DatabaseID <= 0 {
						continue
					}
					if requireSHA && (item.HeadSHA == "" || r.HeadSHA != item.HeadSHA) {
						continue
					}
					c := strings.ToLower(r.Conclusion)
					if c == "cancelled" || c == "failure" {
						return r.DatabaseID
					}
				}
				return 0
			}
			runID := pick(true)
			if runID == 0 {
				runID = pick(false)
			}
			if runID > 0 {
				idStr := fmt.Sprint(runID)
				if _, err := step.RerunFailedCI(idStr, id); err != nil {
					if out, _, rerr := runGH(rctx, live.path, remote, "run", "rerun", idStr); rerr != nil {
						return fmt.Errorf("run #%s yeniden tetiklenemedi: %s", idStr, firstLine(out))
					}
					InvalidateGHCache(live.path)
				}
				return nil
			}
			return fmt.Errorf("yeniden tetiklenecek iptal edilmiş koşu bulunamadı")
		},
		head: func(id string) string {
			if !isLive {
				return ""
			}
			hctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			sha, _ := revParse(hctx, live.path, remote+"/"+getItem(id).Branch)
			return sha
		},
		sameProject: func() bool {
			if isLive {
				return true // canlı koşu kendi projesine sabit: etkin projenin değişmesi onu etkilemez
			}
			_, onLive := m.activeLiveRepo() // demo koşusu: canlı bir projeye geçilirse durur
			return !onLive && !m.NoProject()
		},
		now: time.Now,
		sleep: func(c context.Context, d time.Duration) bool {
			update(func(*model.QueueRun) {}) // kalp atışı: başka süreç "kapandı" sanmasın
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-c.Done():
				return false
			case <-t.C:
				return true
			}
		},
		poll: queueRunPoll, wait: queueRunWait,
		emit: func(ev model.QueueRunEvent) {
			ev.Time = time.Now().Format(time.RFC3339)
			update(func(r *model.QueueRun) {
				r.Events = append(r.Events, ev)
				if len(r.Events) > maxQueueRunEvents {
					r.Events = r.Events[len(r.Events)-maxQueueRunEvents:]
				}
				r.Message = ev.Message
			})
		},
		progress: func(current, merged int) {
			update(func(r *model.QueueRun) { r.Current, r.Merged = current, merged })
		},
	}
	out := runQueueLoop(ctx, run.Items, deps)
	update(func(r *model.QueueRun) {
		r.Status, r.StopReason = out.Status, out.Reason
		r.FinishedAt = time.Now().Format(time.RFC3339)
		msg := map[string]string{"completed": fmt.Sprintf("Koşu bitti: %d PR birleştirildi", r.Merged)}[out.Status]
		if msg == "" {
			msg = fmt.Sprintf("Koşu durdu (%s): %s", out.Status, out.Reason)
		}
		r.Message = msg
		r.Events = append(r.Events, model.QueueRunEvent{Time: r.FinishedAt, Kind: "stop", Message: msg})
	})
	level := "ok"
	if out.Status != "completed" && out.Status != "stopped" {
		level = "error"
	}
	s.mu.Lock()
	finalMsg := run.Message
	s.mu.Unlock()
	m.recordLogFor(runRepoID(live, isLive, m), level, "Kuyruk Koşusu", "", finalMsg, "") // koşunun KENDİ projesine yaz (etkin proje değişmiş olabilir)
	if isLive {
		InvalidateGHCache(live.path)
	}
	s.mu.Lock()
	delete(s.active, key)
	s.mu.Unlock()
}

// StopQueueRun: çalışan koşuyu durdurur (güvenliği artırır; her zaman serbest). Süren bir adım tamamlanır, sonrası yapılmaz.
func (m *Manager) StopQueueRun() (*model.QueueRun, error) {
	live, isLive := m.activeLiveRepo()
	if !isLive && m.NoProject() {
		return nil, fmt.Errorf("henüz açık bir proje yok")
	}
	key := queueRunKey(live, isLive)
	s := m.qr()
	s.mu.Lock()
	act := s.active[key]
	s.mu.Unlock()
	if act == nil {
		if cur, _ := m.QueueRunStatus(); cur != nil && cur.Status == "running" {
			return nil, fmt.Errorf("koşu başka bir süreçte (örn. MCP sunucusu) çalışıyor; oradan durdurun")
		}
		return nil, fmt.Errorf("bu projede çalışan bir kuyruk koşusu yok")
	}
	act.cancel()
	select {
	case <-act.done:
	case <-time.After(5 * time.Second): // süren adım (push/merge) bitene kadar beklemeyiz; durum arka planda kesinleşir
	}
	return m.QueueRunStatus()
}

// queueRunStateFor: bellekteki ya da (başka süreçte, örn. MCP, çalışan koşu için) dosyadaki son koşu. Salt okunur; m.mu'ya DOKUNMAZ
// (anlık görüntü oluşturulurken m.mu altında çağrılabilir).
func (m *Manager) queueRunStateFor(key, repoPath string, isLive bool) (run *model.QueueRun, active bool) {
	s := m.qr()
	s.mu.Lock()
	defer s.mu.Unlock()
	run, active = s.state[key], s.active[key] != nil
	if run == nil && isLive {
		if b, err := os.ReadFile(queueRunFile(repoPath)); err == nil {
			var r model.QueueRun
			if json.Unmarshal(b, &r) == nil && r.ID != "" {
				run = &r
			}
		}
	}
	return copyQueueRun(run), active
}

// queueRunBrief: yalnızca ÇALIŞAN koşunun kart rozeti özeti (bitmiş/durmuş koşu için nil). Başka süreçte sürüyorsa kalp atışı tazeyse sayılır.
func (m *Manager) queueRunBrief(key, repoPath string, isLive bool) *model.QueueRunBrief {
	run, active := m.queueRunStateFor(key, repoPath, isLive)
	if run == nil || run.Status != "running" || (!active && queueRunStale(run)) {
		return nil
	}
	total := len(run.Items)
	merged := run.Merged
	if merged > total {
		merged = total
	}
	b := &model.QueueRunBrief{Total: total, Merged: merged, Current: merged, Phase: "planlanıyor"}
	for i, it := range run.Items {
		st := "waiting"
		switch {
		case i < merged:
			st = "done"
		case i == merged:
			st = "current"
		}
		b.Items = append(b.Items, model.QueueRunBriefItem{BranchID: it.BranchID, Branch: it.Branch, PR: it.PR, State: st})
	}
	if merged < total {
		cur := run.Items[merged].Branch
		for i := len(run.Events) - 1; i >= 0; i-- {
			if ev := run.Events[i]; ev.Branch == cur && ev.Kind != "info" {
				if ev.Kind == "update" || ev.Kind == "wait" {
					b.Phase = "CI bekleniyor"
				}
				break
			}
		}
	}
	return b
}

// queueRunSignature: koşu durumu değişince anlık görüntü imzası değişsin (arayüz kartları yenilesin).
func (m *Manager) queueRunSignature(key, repoPath string, isLive bool) string {
	run, _ := m.queueRunStateFor(key, repoPath, isLive)
	if run == nil {
		return ""
	}
	return fmt.Sprintf("qr:%s:%d:%d:%d", run.Status, run.Merged, run.Current, len(run.Events))
}

// isAlreadyMergedReason reports whether a blocked queue-step reason definitely means the branch is already merged.
// Ambiguous reasons like "dal açık değil (birleşmiş ya da silinmiş)" or "PR açık değil (CLOSED)" must return false.
func isAlreadyMergedReason(reason string) bool {
	if reason == "PR açık değil (MERGED)" {
		return true
	}
	return strings.Contains(reason, "zaten birleşmiş") || strings.Contains(reason, "zaten ana dalda")
}

// runRepoID: koşunun günlük kaydı için proje kimliği (demo koşusunda etkin kimlik).
func runRepoID(live *repoEntry, isLive bool, m *Manager) string {
	if isLive && live != nil {
		return live.id
	}
	return m.ActiveRepoID()
}
