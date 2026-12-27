package gitengine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gitarc/internal/model"
	"gitarc/internal/selfupdate"
)

var (
	reSafeBranchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,119}$`)
	reSafeSHA        = regexp.MustCompile(`^[0-9a-fA-F]{4,40}$`)
)

// validateBranchName rejects empty names, flag-like '-' prefixes, path traversals,
// and characters outside safe git ref conventions.
func validateBranchName(name string) error {
	if name == "" {
		return fmt.Errorf("dal adı boş olamaz")
	}
	if strings.HasPrefix(name, "-") || strings.Contains(name, "..") || strings.Contains(name, "//") || strings.HasSuffix(name, "/") || strings.HasSuffix(name, ".lock") {
		return fmt.Errorf("geçersiz dal adı: %q", name)
	}
	if !reSafeBranchName.MatchString(name) {
		return fmt.Errorf("dal adı geçersiz karakter içeriyor: %q", name)
	}
	return nil
}

// Manager coordinates active workspace repositories (simulation + live local repos)
// and executes thread-safe lifecycle mutations on the cockpit graph.
type Manager struct {
	mu              sync.RWMutex
	activeRepoID    string
	simRepo         simWorkspace
	liveRepos       []repoEntry
	nextPR          int
	nextSeq         int
	logs            []model.ActionLogEntry
	logSeq          int
	teamMode        bool
	latestVer       string
	updateAvail     bool
	pendingProposal *model.CommitProposal
	proposalBusy    bool // ApproveProposal çalışırken ikinci bir onayı (çift tıklama) reddeder
	// demoAllowed: demo/simülasyon depoları kullanıcıya gösterilebilir mi. Gerçek başlangıçta (bir depo yolu verildiğinde)
	// yalnızca açıkça `-repo sim` istenirse true'dur; depo bulunamazsa sessizce demoya düşülmez, "proje yok" durumu
	// gösterilir. `NewManager("")` (testler, gömülü kullanım) eski davranışı korur.
	demoAllowed bool
	// Kuyruk otomatik koşusu (3b): proje başına tek koşu; yalnızca kendi dosyasında kalıcıdır.
	qrOnce  sync.Once
	qrStore *queueRunStore
	// parent: bu Yönetici, çalışan bir kuyruk koşusunun SABİTLENMİŞ (tek projeli) kopyasıdır (bkz. pinnedFor); günlük kayıtları ana
	// Yöneticiye, kendi proje kimliğiyle iletilir. Ana Yönetici'de nil.
	parent *Manager
	// updaterFactory: kendini güncelleme motoru (nil = gerçek GitHub); yalnızca testler değiştirir.
	updaterFactory func() *selfupdate.Updater
}

// ActiveRepoID: sunucuda şu an etkin olan projenin kimliği ("" = proje yok). İstemciler değiştirici isteklerde kendi
// gösterdikleri projenin kimliğini gönderir; uyuşmazlıkta istek reddedilir (bkz. main.go guard).
func (m *Manager) ActiveRepoID() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeRepoID
}

// NoProject: açık bir proje yok (depo bulunamadı ya da son proje kaldırıldı) ve demo da istenmedi.
func (m *Manager) NoProject() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeRepoID == ""
}

// DemoAllowed: demo depoları kullanılabilir mi (açıkça `-repo sim` ile ya da gömülü/test kullanımı).
func (m *Manager) DemoAllowed() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.demoAllowed
}

type repoEntry struct {
	id   string
	name string
	path string
}

type simWorkspace struct {
	repo     model.RepoMeta
	nodes    []model.CommitNode
	branches []model.BranchArc
	// protection: demo deponun dal koruması; nil = korumasız. Plan/uygulama canlı motorla aynı mantığı kullanır.
	protection *model.ProtectionSettings
	// resolvedQueuePairs: özyinelemeli kuyruk çözümünde hedef dalın hangi önceki dallara göre çözüldüğünü tutar.
	resolvedQueuePairs map[string]map[string]bool
	queueLimits        QueueLimits
}

// NewManager initializes the GitArc engine.
// Canlı mod için bir depo yolu (örn. "." veya mutlak yol) verilir.
// extraRepoPath == "sim" veya GITARC_MODE=simulation ise simülasyon moduna geçer.
// extraRepoPath == "" ise geriye dönük test uyumluluğu için varsayılan simülasyon modunda başlar.
func NewManager(extraRepoPath string) *Manager {
	m := &Manager{
		activeRepoID: "sim-sandbox",
		nextPR:       425,
		nextSeq:      10,
	}
	m.simRepo = buildSandboxSimulation()

	explicitSimulation := os.Getenv("GITARC_MODE") == "simulation" || extraRepoPath == "sim"
	forceLive := os.Getenv("GITARC_MODE") == "live"
	shouldBeLive := !explicitSimulation && (extraRepoPath != "" || forceLive)
	m.demoAllowed = explicitSimulation || extraRepoPath == ""
	// Gerçek başlangıçta (bir yol verildiğinde) depo kökü git'e buldurulur: alt klasör, worktree ve submodule dahil.
	resolveRoot := extraRepoPath != ""

	candidates := []repoEntry{}
	if extraRepoPath != "" && extraRepoPath != "sim" {
		abs, err := filepath.Abs(extraRepoPath)
		if err == nil {
			abs = repoRootFor(abs)
			if abs != "" {
				candidates = append(candidates, repoEntry{
					id:   "live-custom",
					name: filepath.Base(abs) + " (Canlı)",
					path: abs,
				})
			}
		}
	}
	if envRepo := os.Getenv("GITARC_REPO"); envRepo != "" && envRepo != "sim" {
		if abs, err := filepath.Abs(envRepo); err == nil && isGitDir(abs) {
			already := false
			for _, c := range candidates {
				if sameRepoPath(c.path, abs) {
					already = true
					break
				}
			}
			if !already {
				candidates = append(candidates, repoEntry{
					id:   "live-env",
					name: filepath.Base(abs) + " (Canlı)",
					path: abs,
				})
			}
		}
	}
	cwdRepo := ""
	if wd, err := os.Getwd(); err == nil {
		if resolveRoot {
			cwdRepo = repoRootFor(wd)
		} else if isGitDir(wd) {
			cwdRepo = wd
		}
	}
	if wd := cwdRepo; wd != "" {
		already := false
		for _, c := range candidates {
			if sameRepoPath(c.path, wd) {
				already = true
				break
			}
		}
		if !already {
			candidates = append(candidates, repoEntry{
				id:   "live-cwd",
				name: filepath.Base(wd) + " (Canlı)",
				path: wd,
			})
		}
	}

	// Load persisted user projects from ~/.gitarc/projects.json
	saved := loadSavedProjects()
	// -repo / ortam / klasör ile açılan proje kayıtlı bir projeyse KAYITLI kimliğini kullan (eskiden "live-custom" gibi geçici bir kimlik
	// alıyordu: aynı proje açılış yoluna göre iki ayrı günlüğe/öneri kartına sahip oluyordu).
	for i := range candidates {
		if !legacySyntheticRepoIDs[candidates[i].id] {
			continue
		}
		for _, sp := range saved {
			if isGitDir(sp.Path) && sameRepoPath(candidates[i].path, sp.Path) {
				candidates[i].id = sp.ID
				break
			}
		}
	}
	for _, sp := range saved {
		if isGitDir(sp.Path) {
			already := false
			for _, c := range candidates {
				if sameRepoPath(c.path, sp.Path) {
					already = true
					break
				}
			}
			if !already {
				candidates = append(candidates, repoEntry{
					id:   sp.ID,
					name: sp.Name + " (Kayıtlı)",
					path: sp.Path,
				})
			}
		}
	}
	m.liveRepos = candidates

	// Canlı mod hedeflenmişse ve geçerli bir canlı git deposu varsa ona bağlan.
	if shouldBeLive && len(candidates) > 0 {
		for _, c := range candidates {
			if isGitDir(c.path) {
				m.activeRepoID = c.id
				break
			}
		}
	}
	if !m.demoAllowed && m.activeRepoID == "sim-sandbox" {
		m.activeRepoID = "" // bağlanacak proje yok ve demo istenmedi: "proje yok" durumu
	}
	m.logs = loadSavedLogs()
	m.logSeq = maxLogSeq(m.logs) // yeniden başlatınca kimlikler çakışmasın (arayüz günlük değişimini kimlikten anlar)
	return m
}

func (m *Manager) repoOptionsLocked() []model.RepoOption {
	openCount := 0
	for _, b := range m.simRepo.branches {
		if b.State == "open" && b.PR != nil {
			openCount++
		}
	}
	var opts []model.RepoOption
	if m.demoAllowed {
		opts = []model.RepoOption{
			{
				ID:            "sim-sandbox",
				Name:          "GitArc Sandbox (Temel Demo)",
				Path:          "(Bellek İçi Sanal Depo)",
				Mode:          "simulation",
				DefaultBranch: "main",
				OpenPRs:       openCount,
				Ahead:         m.simRepo.repo.Ahead,
				Behind:        m.simRepo.repo.Behind,
			},
			{
				ID:            "sim-enterprise",
				Name:          "MegaCorp Platform (50 Geliştirici · Enterprise Demo)",
				Path:          "(Enterprise Çoklu Dal Simülasyonu)",
				Mode:          "simulation",
				DefaultBranch: "main",
				OpenPRs:       14,
				Ahead:         3,
				Behind:        0,
			},
		}
	}
	for _, lr := range m.liveRepos {
		opts = append(opts, model.RepoOption{
			ID:            lr.id,
			Name:          lr.name,
			Path:          lr.path,
			Mode:          "live",
			DefaultBranch: "main",
			// Kart dosyası projenin kendi .git'inde durur; etkin olmayan projelerin bekleyen kartı da görünsün.
			PendingProposal: proposalFileSig(lr.path) != "",
			// Arka planda süren bir kuyruk koşusu var (etkin olmayan projede de görünsün: ⏳ rozeti).
			QueueRunning: m.queueRunBrief(lr.path, lr.path, true) != nil,
		})
	}
	return opts
}

// QuickRepoSignature returns an ultra-fast filesystem-based signature of the active repository
// (.git/HEAD and .git/index mtime) without running heavy git commands or parsing the graph.
func (m *Manager) QuickRepoSignature() string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	active := m.activeRepoID
	var live *repoEntry
	for i := range m.liveRepos {
		if m.liveRepos[i].id == active {
			entry := m.liveRepos[i]
			live = &entry
			break
		}
	}
	if live == nil || !isGitDir(live.path) {
		return fmt.Sprintf("sim-%d%s", m.logSeq, m.queueRunSignature("simulation", "", false))
	}

	gitDir := gitDirOf(live.path)
	headPath := filepath.Join(gitDir, "HEAD")
	headInfo, err := os.Stat(headPath)
	var headMod int64
	if err == nil {
		headMod = headInfo.ModTime().UnixNano()
	}

	indexPath := filepath.Join(gitDir, "index")
	indexInfo, err := os.Stat(indexPath)
	var indexMod int64
	if err == nil {
		indexMod = indexInfo.ModTime().UnixNano()
	}

	// Unstaged / untracked dosya değişiklikleri .git/HEAD veya .git/index mtime'ını değiştirmez;
	// bu yüzden hafif bir `git status --porcelain` özeti eklenir (eşitle'ye basmadan yereldeki değişiklikler anında görünür).
	var wtHash uint32
	stCtx, stCancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	if stOut, _, stErr := runCmd(stCtx, live.path, "git", "status", "--porcelain", "-uall"); stErr == nil {
		var h uint32 = 2166136261
		for i := 0; i < len(stOut); i++ {
			h ^= uint32(stOut[i])
			h *= 16777619
		}
		wtHash = h
	}
	stCancel()

	// bgVersion: arka plan fetch/gh sonuçları geldiğinde imza değişsin, arayüz taze veriyi çeksin.
	// Öneri kartı dosyaları (TÜM canlı projelerin): MCP bir kart yazınca/silince arayüz yeni anlık görüntüyü çekip kartı ve
	// proje seçicideki 📥 rozetini göstersin; etkin olmayan bir projedeki kart da imzayı değiştirir.
	var props []string
	for _, lr := range m.liveRepos {
		props = append(props, proposalFileSig(lr.path))
		if lr.path != live.path { // etkin olmayan projedeki arka plan koşusu da imzayı değiştirsin (proje seçicideki ⏳ rozeti tazelensin)
			props = append(props, m.queueRunSignature(lr.path, lr.path, true))
		}
	}
	return fmt.Sprintf("%s:%d:%d:%x:%d:%s%s", live.id, headMod, indexMod, wtHash, bgVersion(live.path), strings.Join(props, ","), m.queueRunSignature(live.path, live.path, true))
}

// BackgroundVersion: etkin canlı deponun arka plan sonuçlarının (gh, fetch) sürümü; simülasyonda 0. Yoklama bunu ayrı
// raporlar: disk değişmese de yeni GitHub verisi gelince arayüz, bir öğe seçiliyken bile, yenilenebilsin.
func (m *Manager) BackgroundVersion() uint64 {
	live, ok := m.activeLiveRepo()
	if !ok {
		return 0
	}
	return bgVersion(live.path)
}

// Snapshot returns the current CockpitSnapshot for the active repository.
func (m *Manager) Snapshot() (model.CockpitSnapshot, error) {
	m.mu.RLock()
	active := m.activeRepoID
	opts := m.repoOptionsLocked()
	var live *repoEntry
	for i := range m.liveRepos {
		if m.liveRepos[i].id == active {
			entry := m.liveRepos[i]
			live = &entry
			break
		}
	}
	if active == "" {
		snap := m.noProjectSnapshotLocked(opts)
		m.mu.RUnlock()
		return snap, nil
	}
	if live == nil {
		snap := m.buildSimSnapshotLocked(opts)
		m.mu.RUnlock()
		return snap, nil
	}
	m.mu.RUnlock()

	snap, err := CollectLiveRepo(live.id, live.name, live.path, opts)
	if err != nil {
		m.recordLog("error", "Snapshot", live.name, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	m.mu.RLock()
	snap.Repo.TeamMode = m.teamMode
	snap.Repo.AppVersion = AppVersion
	snap.Repo.SourceBuild, snap.Repo.BuildRev = IsSourceBuild(), BuildRevision()
	snap.Repo.ExecPath = executablePath()
	snap.Repo.LatestVersion = m.latestVer
	snap.Repo.UpdateAvailable = m.updateAvail
	m.mu.RUnlock()
	snap.PendingProposal = m.GetPendingProposal()
	snap.Logs = m.recentLogs()
	snap.Repo.QueueRun = m.queueRunBrief(live.path, live.path, true)
	return snap, nil
}

// SetTeamMode toggles multi-user shared server protection (locks shared HEAD mutations).
func (m *Manager) SetTeamMode(enabled bool) {
	m.mu.Lock()
	m.teamMode = enabled
	if enabled {
		m.recordLogLocked("info", "Team Server Modu", "", "Paylaşılan sunucu modu aktif; yerel HEAD checkout/amend kilitlendi", "")
	}
	m.mu.Unlock()
}

// IsTeamMode reports whether shared server HEAD protection is active.
func (m *Manager) IsTeamMode() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.teamMode
}

// SwitchRepo switches the active repository between simulation and discovered live repos.
func (m *Manager) SwitchRepo(repoID string) (model.CockpitSnapshot, error) {
	m.mu.Lock()
	if !m.demoAllowed && strings.HasPrefix(repoID, "sim-") {
		m.mu.Unlock()
		return model.CockpitSnapshot{}, fmt.Errorf("demo depoları varsayılan olarak kapalıdır (yalnızca `gitarc -repo sim` ile açılır)")
	}
	if repoID == "sim-sandbox" || repoID == "sim-keylab" {
		m.activeRepoID = "sim-sandbox"
		m.simRepo = buildSandboxSimulation()
		opts := m.repoOptionsLocked()
		snap := m.buildSimSnapshotLocked(opts)
		m.mu.Unlock()
		return snap, nil
	}
	if repoID == "sim-enterprise" {
		m.activeRepoID = "sim-enterprise"
		m.simRepo = buildEnterpriseSimulation()
		opts := m.repoOptionsLocked()
		snap := m.buildSimSnapshotLocked(opts)
		m.mu.Unlock()
		return snap, nil
	}

	valid := false
	for _, lr := range m.liveRepos {
		if lr.id == repoID {
			valid = true
			break
		}
	}
	if !valid {
		m.mu.Unlock()
		return model.CockpitSnapshot{}, fmt.Errorf("bilinmeyen depo kimliği: %s", repoID)
	}
	m.activeRepoID = repoID
	m.mu.Unlock()
	return m.Snapshot()
}

func (m *Manager) activeLiveRepo() (*repoEntry, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range m.liveRepos {
		if m.liveRepos[i].id == m.activeRepoID {
			e := m.liveRepos[i]
			return &e, true
		}
	}
	return nil, false
}

// CreateBranch spawns a new open branch curve from the given spine commit (or latest main).
func (m *Manager) CreateBranch(name, hemisphere, fromSHA string) (model.CockpitSnapshot, error) {
	name = strings.TrimSpace(name)
	if err := validateBranchName(name); err != nil {
		m.recordLog("error", "Dal Oluştur", name, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	if hemisphere != "upper" && hemisphere != "lower" {
		hemisphere = "lower"
	}

	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.createBranchLive(live, name, hemisphere, fromSHA)
		return m.logLiveOutcome("Dal Oluştur", name, fmt.Sprintf("%s dalı (%s) açıldı", name, hemisphere), snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, b := range m.simRepo.branches {
		if strings.EqualFold(b.Name, name) {
			statusTxt := "açık"
			if b.State == "merged" {
				statusTxt = "birleşmiş/kalıntı"
			}
			err := fmt.Errorf("'%s' dalı depoda zaten mevcut (%s); lütfen benzersiz bir dal adı belirleyin", name, statusTxt)
			m.recordLogLocked("error", "Dal Oluştur", name, err.Error(), "")
			return model.CockpitSnapshot{}, err
		}
	}

	startIdx := len(m.simRepo.nodes) - 1
	baseSHA := m.simRepo.nodes[startIdx].ShortSHA
	if fromSHA != "" {
		for _, n := range m.simRepo.nodes {
			if n.ShortSHA == fromSHA || n.SHA == fromSHA {
				startIdx = n.SpineIndex
				baseSHA = n.ShortSHA
				break
			}
		}
	}

	m.nextSeq++
	newSHA := fmt.Sprintf("%07x", 0x9c4a100+m.nextSeq*17)
	endIdx := startIdx + 1

	var pr *model.PRStatus
	hasRemote := false
	remoteRef := ""
	if hemisphere == "upper" {
		hasRemote = true
		remoteRef = "origin/" + name
		prNum := m.nextPR
		m.nextPR++
		pr = &model.PRStatus{
			Number:      prNum,
			Title:       "feat: " + name,
			Author:      "ziya",
			ReviewState: "REVIEW_REQUIRED",
			CI: &model.CIStatus{
				State:    "RUNNING",
				Workflow: "ci.yml",
				Duration: "0m 14s",
			},
		}
	}

	for i := range m.simRepo.branches {
		m.simRepo.branches[i].IsHEAD = false
	}

	m.simRepo.branches = append(m.simRepo.branches, model.BranchArc{
		ID:               fmt.Sprintf("br-%d-%s", m.nextSeq, sanitizeID(name)),
		Name:             name,
		Hemisphere:       hemisphere,
		State:            "open",
		StartSpineIndex:  startIdx,
		EndSpineIndex:    endIdx,
		BaseSHA:          baseSHA,
		HasRemote:        hasRemote,
		RemoteRef:        remoteRef,
		PR:               pr,
		HasLocal:         true,
		LocalSHA:         newSHA,
		IsHEAD:           true,
		AheadMain:        1,
		BehindMain:       0,
		UncommittedCount: 0,
		LastCommitMsg:    fmt.Sprintf("wip: %s için ilk iskelet", name),
		ChangedFiles:     []string{"go/internal/gitarc/new_feature.go"},
	})

	m.recordLogLocked("ok", "Dal Oluştur", name, fmt.Sprintf("%s dalı açıldı", name), "")
	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
}

// CheckoutBranch switches HEAD to the given branch (simulation or `git switch`).
func (m *Manager) CheckoutBranch(branchID string) (model.CockpitSnapshot, error) {
	if m.IsTeamMode() {
		err := fmt.Errorf("Team Server modunda paylaşılan çalışma dizini (HEAD) kilitlidir; tüm PR merge, izole worktree çakışma çözümü ve uzak dal işlemleri aktiftir")
		m.recordLog("error", "Dala Geçiş", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.checkoutBranchLive(live, branchID)
		return m.logLiveOutcome("Dala Geçiş", branchID, "Aktif çalışma dalı değiştirildi", snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	defBranch := m.simRepo.repo.DefaultBranch
	if defBranch == "" {
		defBranch = "main"
	}
	if branchID == defBranch || branchID == "main" {
		for i := range m.simRepo.branches {
			m.simRepo.branches[i].IsHEAD = false
		}
		m.simRepo.repo.CurrentBranch = defBranch
		m.recordLogLocked("ok", "Dala Geçiş", defBranch, "Aktif çalışma dalı ana dala alındı", "")
		return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
	}
	found := false
	for i := range m.simRepo.branches {
		if m.simRepo.branches[i].ID == branchID {
			if m.simRepo.branches[i].State != "open" {
				err := fmt.Errorf("yalnızca açık dallara geçiş yapılabilir")
				m.recordLogLocked("error", "Dala Geçiş", branchID, err.Error(), "")
				return model.CockpitSnapshot{}, err
			}
			m.simRepo.branches[i].IsHEAD = true
			found = true
		} else {
			m.simRepo.branches[i].IsHEAD = false
		}
	}
	if !found {
		err := fmt.Errorf("dal bulunamadı: %s", branchID)
		m.recordLogLocked("error", "Dala Geçiş", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	m.recordLogLocked("ok", "Dala Geçiş", branchID, "Aktif çalışma dalı değiştirildi", "")
	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
}

// MergeBranch closes an open half-parabola onto a new merge commit node on the main spine,
// turning it into a complete parabolic arch. strategy can be "merge", "squash", or "rebase".
func (m *Manager) MergeBranch(branchID, strategy string) (model.CockpitSnapshot, error) {
	strategy = normalizeMergeStrategy(strategy)
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.mergeBranchLive(live, branchID, strategy)
		return m.logLiveOutcome("Merge ("+strategy+")", branchID, fmt.Sprintf("%s birleştirildi", branchID), snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	idx := -1
	for i := range m.simRepo.branches {
		if m.simRepo.branches[i].ID == branchID {
			idx = i
			break
		}
	}
	if idx < 0 {
		err := fmt.Errorf("dal bulunamadı: %s", branchID)
		m.recordLogLocked("error", "Merge ("+strategy+")", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	b := &m.simRepo.branches[idx]
	if b.State == "merged" {
		return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
	}
	if b.Conflict != nil && b.Conflict.HasConflict && !b.Conflict.Resolved {
		err := fmt.Errorf("%s dalında çözülmemiş çakışma var; önce Auto-Resolve çalıştırın", b.Name)
		m.recordLogLocked("error", "Merge ("+strategy+")", b.Name, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	if b.PR != nil && b.PR.CI != nil && b.PR.CI.State == "FAILURE" {
		err := fmt.Errorf("%s dalında CI testleri başarısız; merge öncesi hatayı düzeltin", b.Name)
		m.recordLogLocked("error", "Merge ("+strategy+")", b.Name, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}

	m.nextSeq++
	newIdx := len(m.simRepo.nodes)
	mergeShort := fmt.Sprintf("%07x", 0xa7f1200+m.nextSeq*31)
	subject := fmt.Sprintf("Merge branch '%s' into main", b.Name)
	if b.PR != nil {
		subject = fmt.Sprintf("Merge pull request #%d from syhgorath/%s", b.PR.Number, b.Name)
		b.PR.ReviewState = "MERGED"
		if b.PR.CI != nil {
			b.PR.CI.State = "SUCCESS"
		}
	}

	for i := range m.simRepo.nodes {
		m.simRepo.nodes[i].IsHEAD = false
	}
	m.simRepo.nodes = append(m.simRepo.nodes, model.CommitNode{
		SHA:          mergeShort + "000000000000000000000000000000000",
		ShortSHA:     mergeShort,
		Subject:      subject,
		Author:       "ziya",
		RelativeTime: "az önce",
		SpineIndex:   newIdx,
		IsMerge:      true,
		IsHEAD:       true,
	})

	b.Hemisphere = "upper"
	b.State = "merged"
	b.EndSpineIndex = newIdx
	b.MergeSHA = mergeShort
	b.HasRemote = true
	b.OriginGone = true
	b.IsHEAD = false
	b.UncommittedCount = 0
	m.simRepo.repo.Ahead++
	// Merge sonrası omurgada testler başlar (gerçek GitHub gibi): arayüz "main testleri koşuyor" göstermeli.
	m.simRepo.repo.MainCI = &model.MainCIStatus{
		State: "RUNNING", Workflow: "CI", Branch: m.simRepo.repo.DefaultBranch, SHA: mergeShort,
		Title: subject, UpdatedAt: time.Now().Format(time.RFC3339),
	}
	m.recordLogLocked("ok", "Merge ("+strategy+")", b.Name, fmt.Sprintf("%s birleştirildi", b.Name), "")

	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
}

// CommitWorkingTree stages uncommitted changes on a new or current branch, commits them,
// and optionally pushes and opens a GitHub Pull Request without touching a terminal.
func (m *Manager) CommitWorkingTree(branchName, commitMsg, prTitle, prBody string, pushAndPR bool, explicitFiles ...[]string) (model.CockpitSnapshot, error) {
	var files []string
	if len(explicitFiles) > 0 {
		files = explicitFiles[0]
	}
	if m.IsTeamMode() {
		err := fmt.Errorf("Team Server modunda paylaşılan çalışma dizini (HEAD) kilitlidir")
		m.recordLog("error", "Konsolsuz Commit & PR", branchName, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	commitMsg = strings.TrimSpace(commitMsg)
	if commitMsg == "" {
		err := fmt.Errorf("commit mesajı boş olamaz")
		m.recordLog("error", "Konsolsuz Commit & PR", branchName, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	branchName = strings.TrimSpace(branchName)
	if branchName != "" {
		if err := validateBranchName(branchName); err != nil {
			m.recordLog("error", "Konsolsuz Commit & PR", branchName, err.Error(), "")
			return model.CockpitSnapshot{}, err
		}
	}

	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.commitWorkingTreeLive(live, branchName, commitMsg, prTitle, prBody, pushAndPR, files)
		okMsg := fmt.Sprintf("Değişiklikler '%s' dalına commitlendi", branchName)
		if pushAndPR {
			okMsg = fmt.Sprintf("Dal açıldı, commitlendi, pushlandı ve PR oluşturuldu (%s)", branchName)
		}
		return m.logLiveOutcome("Konsolsuz Commit & PR", branchName, okMsg, snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, f := range files {
		if isSecret, pat := IsSecretPath(f, DefaultGuardConfig.SecretPatterns); isSecret {
			err := fmt.Errorf("GÜVENLİK ENGELİ: Gizli/korumalı dosya tespit edildi: '%s' (eşleşen kural: %s). Commit engellendi!", f, pat)
			m.recordLogLocked("error", "Konsolsuz Commit & PR", branchName, err.Error(), "")
			return model.CockpitSnapshot{}, err
		}
	}

	if pushAndPR && branchName != "" {
		for _, b := range m.simRepo.branches {
			if b.Name == branchName && (b.State == "merged" || b.OriginGone) {
				err := fmt.Errorf("'%s' dalı zaten birleşmiş (merged/gone). Birleşmiş bir dalın üzerine push yapılamaz, lütfen yeni bir dal açın", branchName)
				m.recordLogLocked("error", "Konsolsuz Commit & PR", branchName, err.Error(), "")
				return model.CockpitSnapshot{}, err
			}
		}
	}

	if branchName == "" {
		branchName = "feat/working-tree"
	}
	m.simRepo.repo.DirtyCount = 0
	for i := range m.simRepo.branches {
		m.simRepo.branches[i].IsHEAD = false
	}

	startIdx := len(m.simRepo.nodes) - 1
	baseSHA := m.simRepo.nodes[startIdx].ShortSHA
	m.nextSeq++
	newSHA := fmt.Sprintf("%07x", 0x9e1c200+m.nextSeq*19)
	hemi := "lower"
	hasRemote := false
	remoteRef := ""
	var pr *model.PRStatus
	if pushAndPR {
		hemi = "upper"
		hasRemote = true
		remoteRef = "origin/" + branchName
		prNum := m.nextPR
		m.nextPR++
		t := strings.TrimSpace(prTitle)
		if t == "" {
			t = commitMsg
		}
		pr = &model.PRStatus{
			Number:      prNum,
			Title:       t,
			Body:        strings.TrimSpace(prBody),
			Author:      "ziya",
			ReviewState: "REVIEW_REQUIRED",
			CI:          &model.CIStatus{State: "RUNNING", Workflow: "ci.yml", Duration: "0m 12s"},
		}
	}

	m.simRepo.branches = append(m.simRepo.branches, model.BranchArc{
		ID:              fmt.Sprintf("br-%d-%s", m.nextSeq, sanitizeID(branchName)),
		Name:            branchName,
		Hemisphere:      hemi,
		State:           "open",
		StartSpineIndex: startIdx,
		EndSpineIndex:   startIdx + 1,
		BaseSHA:         baseSHA,
		HasRemote:       hasRemote,
		RemoteRef:       remoteRef,
		PR:              pr,
		HasLocal:        true,
		LocalSHA:        newSHA,
		Author:          "ziya",
		IsHEAD:          true,
		AheadMain:       1,
		LastCommitMsg:   commitMsg,
		ChangedFiles:    changedFilesOrDefault(files),
	})
	m.recordLogLocked("ok", "Konsolsuz Commit & PR", branchName, commitMsg, "")
	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
}

// PromoteBranch pushes a lower-hemisphere local branch to remote and opens a PR,
// flipping it into the upper hemisphere.
func (m *Manager) PromoteBranch(branchID string) (model.CockpitSnapshot, error) {
	return m.PromoteBranchWithMeta(branchID, "", "")
}

// PromoteBranchWithMeta pushes a local branch to remote and creates a PR with custom title and body.
func (m *Manager) PromoteBranchWithMeta(branchID, prTitle, prBody string) (model.CockpitSnapshot, error) {
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.promoteBranchLive(live, branchID, prTitle, prBody)
		okMsg := "Dal origin'e pushlandı ve PR açıldı"
		if strings.HasPrefix(branchID, "local-wip-") && branchID != "local-wip-working-tree" {
			okMsg = "Yerel commit'ler origin'e pushlandı; mevcut PR güncellendi (yeni PR açılmadı)"
		}
		return m.logLiveOutcome("Push & PR Aç", branchID, okMsg, snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.simRepo.branches {
		b := &m.simRepo.branches[i]
		if b.ID == branchID {
			// Eşlik kartı (parentBranch): yeni sahte PR açılmaz; üst PR güncellenir ve kart kalkar.
			if b.ParentBranch != "" {
				parentName := b.ParentBranch
				for j := range m.simRepo.branches {
					if m.simRepo.branches[j].Name == parentName {
						m.simRepo.branches[j].RemoteAhead = 0
						m.simRepo.branches[j].UncommittedCount = 0
					}
				}
				m.simRepo.branches = append(m.simRepo.branches[:i], m.simRepo.branches[i+1:]...)
				m.recordLogLocked("ok", "Push (PR Güncellendi)", parentName, fmt.Sprintf("%s üst PR dalına pushlandı", parentName), "")
				return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
			}
			if b.Hemisphere == "upper" && b.PR != nil {
				return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
			}
			prNum := m.nextPR
			m.nextPR++
			b.Hemisphere = "upper"
			b.HasRemote = true
			b.RemoteRef = "origin/" + b.Name
			b.RemoteAhead = 0
			b.RemoteBehind = 0
			title := strings.TrimSpace(prTitle)
			if title == "" {
				title = "feat: " + b.Name
			}
			b.PR = &model.PRStatus{
				Number:      prNum,
				Title:       title,
				Body:        strings.TrimSpace(prBody),
				Author:      "ziya",
				ReviewState: "REVIEW_REQUIRED",
				CI: &model.CIStatus{
					State:    "SUCCESS",
					Workflow: "ci.yml",
					Duration: "1m 18s",
				},
			}
			m.recordLogLocked("ok", "Push & PR Aç", b.Name, fmt.Sprintf("PR #%d açıldı", prNum), "")
			return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
		}
	}
	err := fmt.Errorf("dal bulunamadı: %s", branchID)
	m.recordLogLocked("error", "Push & PR Aç", branchID, err.Error(), "")
	return model.CockpitSnapshot{}, err
}

// UpdatePRMeta edits an open PR's title and description.
func (m *Manager) UpdatePRMeta(branchID, title, body string) (model.CockpitSnapshot, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		err := fmt.Errorf("PR başlığı boş olamaz")
		m.recordLog("error", "PR Güncelleme", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.updatePRMetaLive(live, branchID, title, body)
		return m.logLiveOutcome("PR Güncelleme", branchID, "PR başlık/açıklaması güncellendi", snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.simRepo.branches {
		b := &m.simRepo.branches[i]
		if b.ID == branchID {
			if b.PR == nil {
				err := fmt.Errorf("%s dalı için açık PR yok", b.Name)
				m.recordLogLocked("error", "PR Güncelleme", b.Name, err.Error(), "")
				return model.CockpitSnapshot{}, err
			}
			b.PR.Title = title
			b.PR.Body = strings.TrimSpace(body)
			m.recordLogLocked("ok", "PR Güncelleme", b.Name, fmt.Sprintf("PR #%d güncellendi", b.PR.Number), "")
			return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
		}
	}
	err := fmt.Errorf("dal bulunamadı: %s", branchID)
	m.recordLogLocked("error", "PR Güncelleme", branchID, err.Error(), "")
	return model.CockpitSnapshot{}, err
}

// AmendLastCommit safely updates only the commit message of the active HEAD feature branch.
func (m *Manager) AmendLastCommit(branchID, message string) (model.CockpitSnapshot, error) {
	if m.IsTeamMode() {
		err := fmt.Errorf("Team Server modunda paylaşılan çalışma dizini (HEAD) kilitlidir; tüm PR merge, izole worktree çakışma çözümü ve uzak dal işlemleri aktiftir")
		m.recordLog("error", "Commit Mesajı Düzenle", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		err := fmt.Errorf("commit mesajı boş olamaz")
		m.recordLog("error", "Commit Mesajı Düzenle", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.amendLastCommitLive(live, branchID, message)
		return m.logLiveOutcome("Commit Mesajı Düzenle", branchID, "Son commit mesajı güncellendi", snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.simRepo.branches {
		b := &m.simRepo.branches[i]
		if b.ID == branchID {
			if !b.IsHEAD || b.State != "open" {
				err := fmt.Errorf("yalnızca aktif çalışma dalının (HEAD) son commit mesajı değiştirilebilir")
				m.recordLogLocked("error", "Commit Mesajı Düzenle", b.Name, err.Error(), "")
				return model.CockpitSnapshot{}, err
			}
			b.LastCommitMsg = message
			m.recordLogLocked("ok", "Commit Mesajı Düzenle", b.Name, "Son commit mesajı güncellendi", "")
			return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
		}
	}
	err := fmt.Errorf("dal bulunamadı: %s", branchID)
	m.recordLogLocked("error", "Commit Mesajı Düzenle", branchID, err.Error(), "")
	return model.CockpitSnapshot{}, err
}

func normalizeMergeStrategy(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "squash", "rebase", "merge", "auto":
		return strings.ToLower(strings.TrimSpace(s))
	default:
		return "merge"
	}
}
func (m *Manager) FixCI(branchID string) (model.CockpitSnapshot, error) {
	if _, ok := m.activeLiveRepo(); ok {
		err := fmt.Errorf("canlı modda otomatik kod düzeltmesi kapalıdır; hatayı yerelde düzeltip pushlayın")
		m.recordLog("error", "CI Düzeltme", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.simRepo.branches {
		b := &m.simRepo.branches[i]
		if b.ID == branchID {
			if b.PR != nil && b.PR.CI != nil {
				b.PR.CI.State = "SUCCESS"
				b.PR.CI.FailedStep = ""
				b.PR.CI.RawLog = ""
				b.PR.CI.Extracts = nil
				b.PR.CI.Duration = "0m 52s"
				b.PR.ReviewState = "APPROVED"
			}
			b.LastCommitMsg = "fix(shellgold): guard slice upper bound & update golden"
			b.UncommittedCount = 0
			m.recordLogLocked("ok", "CI Düzeltme", b.Name, "CI testleri yeşile döndü", "")
			return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
		}
	}
	err := fmt.Errorf("dal bulunamadı: %s", branchID)
	m.recordLogLocked("error", "CI Düzeltme", branchID, err.Error(), "")
	return model.CockpitSnapshot{}, err
}

// AutoResolveConflict resolves CHANGELOG.md / lockfile conflicts by preserving both sides.
func (m *Manager) AutoResolveConflict(branchID string) (model.CockpitSnapshot, error) {
	return m.ResolveBranchConflict(branchID, "union", nil, true)
}

// PruneGone cleans up branches whose remote tracking ref is gone or already merged.
func (m *Manager) PruneGone() (model.CockpitSnapshot, int, error) {
	if live, ok := m.activeLiveRepo(); ok {
		snap, removed, err := m.pruneGoneLive(live)
		snap, err = m.logLiveOutcome("Kalıntı Temizliği", "", fmt.Sprintf("%d artık dal temizlendi", removed), snap, err)
		return snap, removed, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var kept []model.BranchArc
	removed := 0
	for _, b := range m.simRepo.branches {
		if IsLongLivedBranch(b.Name, m.simRepo.repo.DefaultBranch) {
			kept = append(kept, b)
			continue
		}
		if b.State == "merged" {
			if b.HasLocal || b.OriginGone || (b.HasRemote && b.AheadMain == 0) {
				if IsPrunable(b) {
					removed++
				}
				b.HasLocal = false
				b.OriginGone = false
				b.IsHEAD = false
				if b.AheadMain == 0 {
					b.HasRemote = false // canlı motor gibi: birleşmiş dalın uzak kopyası da tek tıkta silinir
				}
			}
			kept = append(kept, b)
			continue
		}
		if b.OriginGone || b.State == "gone" {
			removed++
			continue
		}
		kept = append(kept, b)
	}
	m.simRepo.branches = kept
	m.recordLogLocked("ok", "Kalıntı Temizliği", "", fmt.Sprintf("%d artık dal temizlendi", removed), "")
	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), removed, nil
}

// DeleteBranch removes a single branch from the simulation graph or safely deletes
// a local merged branch in live mode (`git branch -d`).
func (m *Manager) DeleteBranch(branchID string) (model.CockpitSnapshot, error) {
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.deleteBranchLive(live, branchID)
		return m.logLiveOutcome("Dal Silme", branchID, fmt.Sprintf("%s kaldırıldı", branchID), snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	var kept []model.BranchArc
	found := false
	deletedName := branchID
	for _, b := range m.simRepo.branches {
		if b.ID == branchID {
			found = true
			deletedName = b.Name
			if IsLongLivedBranch(b.Name, m.simRepo.repo.DefaultBranch) {
				err := fmt.Errorf("%s uzun ömürlü bir dal (develop/release); GitArc bunu silmez", b.Name)
				m.recordLogLocked("error", "Dal Silme", branchID, err.Error(), "")
				return model.CockpitSnapshot{}, err
			}
			if b.State == "merged" && (b.HasLocal || b.OriginGone) {
				b.HasLocal = false
				b.OriginGone = false
				b.IsHEAD = false
				kept = append(kept, b)
			}
			continue
		}
		kept = append(kept, b)
	}
	if !found {
		err := fmt.Errorf("dal bulunamadı: %s", branchID)
		m.recordLogLocked("error", "Dal Silme", branchID, err.Error(), "")
		return model.CockpitSnapshot{}, err
	}
	m.simRepo.branches = kept
	m.recordLogLocked("ok", "Dal Silme", deletedName, fmt.Sprintf("%s kaldırıldı", deletedName), "")
	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
}

// SyncSpine clears ahead/behind skew between local main and origin/main.
func (m *Manager) SyncSpine() (model.CockpitSnapshot, error) {
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.syncSpineLive(live)
		return m.logLiveOutcome("Omurga Sync", "main", "main ↔ origin/main eşitlendi", snap, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.simRepo.repo.Behind > 0 {
		m.nextSeq++
		idx := len(m.simRepo.nodes)
		short := fmt.Sprintf("%07x", 0xb309000+m.nextSeq*19)
		m.simRepo.nodes = append(m.simRepo.nodes, model.CommitNode{
			SHA:          short + "000000000000000000000000000000000",
			ShortSHA:     short,
			Subject:      "chore(index): sync origin/main signed component lock",
			Author:       "github-actions",
			RelativeTime: "az önce",
			SpineIndex:   idx,
		})
	}
	m.simRepo.repo.Ahead = 0
	m.simRepo.repo.Behind = 0
	m.recordLogLocked("ok", "Omurga Sync", "main", "main ↔ origin/main eşitlendi", "")
	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
}

// PushSpine pushes local commits on the default spine branch directly to the push remote
// when the branch is ahead and not protected (never uses --force).
func (m *Manager) PushSpine() (model.CockpitSnapshot, error) {
	if live, ok := m.activeLiveRepo(); ok {
		snap, err := m.pushSpineLive(live)
		return m.logLiveOutcome("Omurga Push", snap.Repo.DefaultBranch, "omurga dalı uzağa pushlandı", snap, err)
	}
	if m.NoProject() {
		return model.CockpitSnapshot{}, fmt.Errorf("henüz açık bir proje yok")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	def := m.simRepo.repo.DefaultBranch
	if def == "" {
		def = "main"
	}
	if m.teamMode {
		return model.CockpitSnapshot{}, fmt.Errorf("Team Server modunda doğrudan %s push kapalıdır", def)
	}
	if m.simRepo.repo.BranchProtected {
		return model.CockpitSnapshot{}, fmt.Errorf("'%s' koruma altında: doğrudan push edilemez. '+ Yeni Dal' ile dal açıp PR gönderin", def)
	}
	if m.simRepo.repo.Ahead <= 0 {
		return model.CockpitSnapshot{}, fmt.Errorf("%s zaten uzak dalla eşit; pushlanacak yerel commit yok", def)
	}
	if m.simRepo.repo.Behind > 0 {
		return model.CockpitSnapshot{}, fmt.Errorf("uzak %s ileride (↓%d); önce omurgayı eşitleyin", def, m.simRepo.repo.Behind)
	}
	pushed := m.simRepo.repo.Ahead
	m.simRepo.repo.Ahead = 0
	m.recordLogLocked("ok", "Omurga Push", def, fmt.Sprintf("%s üzerindeki %d yerel commit uzağa pushlandı", def, pushed), "")
	return m.buildSimSnapshotLocked(m.repoOptionsLocked()), nil
}

// ResetSimulation restores the initial curated simulation state.
func (m *Manager) ResetSimulation() model.CockpitSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeRepoID == "sim-enterprise" {
		m.simRepo = buildEnterpriseSimulation()
	} else {
		m.simRepo = buildSandboxSimulation()
		m.activeRepoID = "sim-sandbox"
	}
	m.nextPR = 425
	m.nextSeq = 10
	return m.buildSimSnapshotLocked(m.repoOptionsLocked())
}

// clonePRStatus / cloneConflictDetail: derin kopya (iç içe CI, dilimler dahil). nil → nil.
func clonePRStatus(p *model.PRStatus) *model.PRStatus {
	if p == nil {
		return nil
	}
	c := *p
	if p.CI != nil {
		ci := *p.CI
		ci.Extracts = append([]model.CIFailExtract(nil), p.CI.Extracts...)
		ci.Checks = append([]model.CICheckStep(nil), p.CI.Checks...)
		c.CI = &ci
	}
	return &c
}

func cloneConflictDetail(d *model.ConflictDetail) *model.ConflictDetail {
	if d == nil {
		return nil
	}
	c := *d
	c.Files = append([]string(nil), d.Files...)
	return &c
}

func (m *Manager) buildSimSnapshotLocked(opts []model.RepoOption) model.CockpitSnapshot {
	branches := make([]model.BranchArc, len(m.simRepo.branches))
	copy(branches, m.simRepo.branches)
	for i := range branches {
		// Anlık görüntü sanal durumla İŞARETÇİ paylaşmamalı: arka plandaki kuyruk koşusu (MergeBranch/FixCI...) PR/CI/Conflict alanlarını yazarken
		// HTTP yanıtı aynı nesneleri JSON'a çevirirse veri yarışı olur (CI'da `-race` ile TestBrowserSmoke düştü). Derin kopya alınır.
		branches[i].PR = clonePRStatus(branches[i].PR)
		branches[i].Conflict = cloneConflictDetail(branches[i].Conflict)
		if branches[i].PR != nil && branches[i].PR.CI != nil && branches[i].PR.CI.RawLog != "" {
			branches[i].PR.CI.Extracts = ExtractCILog(branches[i].PR.CI.RawLog)
		}
		branches[i].CanAmendCommit = branches[i].IsHEAD && branches[i].State == "open" && branches[i].AheadMain > 0
		branches[i].SuggestedCmd = BuildSuggestedCommand(branches[i], m.simRepo.repo.DefaultBranch)
	}

	nodes := make([]model.CommitNode, len(m.simRepo.nodes))
	copy(nodes, m.simRepo.nodes)

	if m.simRepo.repo.Ahead > 0 && len(nodes) > 0 {
		hasSpineArc := false
		for _, b := range branches {
			if b.ID == "local-spine-unpushed" {
				hasSpineArc = true
				break
			}
		}
		if !hasSpineArc {
			ahead := m.simRepo.repo.Ahead
			endIdx := len(nodes) - 1
			startIdx := endIdx - ahead
			if startIdx < 0 {
				startIdx = 0
			}
			if startIdx >= endIdx && endIdx > 0 {
				startIdx = endIdx - 1
			}
			var commits []model.CommitNode
			for i := endIdx; i > endIdx-ahead && i >= 0; i-- {
				commits = append(commits, nodes[i])
			}
			def := m.simRepo.repo.DefaultBranch
			if def == "" {
				def = "main"
			}
			rem := m.simRepo.repo.RemoteName
			if rem == "" {
				rem = "origin"
			}
			branches = append(branches, model.BranchArc{
				ID:              "local-spine-unpushed",
				Name:            def + " (yerel)",
				Hemisphere:      "lower",
				State:           "open",
				StartSpineIndex: startIdx,
				EndSpineIndex:   endIdx,
				BaseSHA:         nodes[startIdx].ShortSHA,
				HasLocal:        true,
				LocalSHA:        nodes[endIdx].ShortSHA,
				Author:          nodes[endIdx].Author,
				AheadMain:       ahead,
				RemoteAhead:     ahead,
				LastCommitMsg:   nodes[endIdx].Subject,
				ChangedFiles:    []string{"README.md"},
				UnpushedList:    commits,
				SuggestedCmd:    fmt.Sprintf("git push %s %s", rem, def),
			})
		}
	}

	markLongLived(branches, m.simRepo.repo.DefaultBranch)
	markPrunable(branches)
	ComputeCrossPRCollisions(branches)
	AssignLanes(branches)
	diags := BuildDiagnostics(branches)

	repoMeta := m.simRepo.repo
	repoMeta.Tracks, repoMeta.CrossRailLinks = simEnterpriseTracks(repoMeta, nodes)
	ql := normalizeQueueLimits(m.simRepo.queueLimits)
	repoMeta.QueueFetchLimit = ql.FetchLimit
	repoMeta.QueueBatchSize = ql.BatchSize
	repoMeta.QueueRun = m.queueRunBrief("simulation", "", false)
	repoMeta.StrictUpToDate = m.simRepo.protection != nil && m.simRepo.protection.StrictUpToDate
	repoMeta.MainCI = simMainCI(repoMeta, nodes)
	repoMeta.TeamMode = m.teamMode
	repoMeta.AppVersion = AppVersion
	repoMeta.SourceBuild, repoMeta.BuildRev = IsSourceBuild(), BuildRevision()
	repoMeta.LatestVersion = m.latestVer
	repoMeta.UpdateAvailable = m.updateAvail
	if repoMeta.ProtectionState == "" {
		if repoMeta.BranchProtected {
			repoMeta.ProtectionState = "active"
		} else {
			repoMeta.ProtectionState = "none"
		}
	}
	repoMeta.SyncSteps = simSyncSteps(branches)
	repoMeta.SecretPatterns = DefaultGuardConfig.SecretPatterns
	repoMeta.NoGitAddAll = DefaultGuardConfig.NoGitAddAll

	return model.CockpitSnapshot{
		Repo:            repoMeta,
		Repos:           opts,
		Nodes:           nodes,
		Branches:        branches,
		Diagnostics:     diags,
		Logs:            m.recentLogsLocked(),
		PendingProposal: m.pendingProposal,
		GeneratedAt:     time.Now(),
	}
}

func (m *Manager) getDiffStatSimLocked() model.DiffStat {
	dirty := m.simRepo.repo.DirtyCount
	if dirty == 0 {
		return model.DiffStat{Stat: "0 files changed"}
	}
	return model.DiffStat{
		Stat:         "CHANGELOG.md | 2 +-\n 1 file changed, 1 insertion(+), 1 deletion(-)",
		FilesChanged: 1,
		Insertions:   1,
		Deletions:    1,
		TotalLines:   2,
		IsLargeDiff:  false,
	}
}

// simSyncSteps, simülasyon modunda canlı motordaki SyncSteps şeklini (hepsi "ok") taklit eder.
func simSyncSteps(branches []model.BranchArc) []model.SyncStep {
	now := time.Now().Format(time.RFC3339)
	openPRs, mergedPRs := 0, 0
	for _, b := range branches {
		if b.PR == nil || b.PR.Number == 0 {
			continue
		}
		if b.State == "open" {
			openPRs++
		} else if b.State == "merged" {
			mergedPRs++
		}
	}
	return []model.SyncStep{
		{ID: "fetch", Label: "git fetch", State: "ok", At: now, DurationMs: 410},
		{ID: "prs", Label: "PR listesi", State: "ok", At: now, DurationMs: 1200, Count: openPRs},
		{ID: "merged", Label: "Birleşmiş PR", State: "ok", At: now, DurationMs: 800, Count: mergedPRs},
		{ID: "protection", Label: "Koruma", State: "ok", At: now, DurationMs: 300},
	}
}

// changedFilesOrDefault, simülasyonda yeni dalın değişen dosyaları: commit'e verilen dosyalar (örn. AI önerisinin
// dosyaları), yoksa demo varsayılanı.
func changedFilesOrDefault(files []string) []string {
	if len(files) == 0 {
		return []string{"CHANGELOG.md"}
	}
	return append([]string(nil), files...)
}

// simMainCI: demo omurga CI durumu. Merge'ten sonra RUNNING başlar ve kısa süre sonra SUCCESS olur
// (zamana bağlı, anlık görüntü başına hesaplanır); hiç ayarlanmamışsa son commit için yeşil demo durumu verir.
const simMainCIRunSeconds = 6

func simMainCI(meta model.RepoMeta, nodes []model.CommitNode) *model.MainCIStatus {
	if meta.MainCI == nil {
		sha, title := "", ""
		if n := len(nodes); n > 0 {
			sha, title = nodes[n-1].ShortSHA, nodes[n-1].Subject
		}
		return &model.MainCIStatus{State: "SUCCESS", Workflow: "CI", Branch: meta.DefaultBranch, SHA: sha, Title: title}
	}
	cp := *meta.MainCI
	if cp.State == "RUNNING" {
		if t, err := time.Parse(time.RFC3339, cp.UpdatedAt); err == nil && time.Since(t) > simMainCIRunSeconds*time.Second {
			cp.State = "SUCCESS"
		}
	}
	return &cp
}

// noProjectSnapshotLocked: açık proje yokken arayüzün "Henüz proje yok" panelini göstermesi için boş bir anlık görüntü.
func (m *Manager) noProjectSnapshotLocked(opts []model.RepoOption) model.CockpitSnapshot {
	return model.CockpitSnapshot{
		Repo: model.RepoMeta{
			ID:          "none",
			Mode:        "none",
			Name:        "Proje yok",
			TeamMode:    m.teamMode,
			AppVersion:  AppVersion,
			SourceBuild: IsSourceBuild(),
			BuildRev:    BuildRevision(),
		},
		Repos:       opts,
		Nodes:       []model.CommitNode{},
		Branches:    []model.BranchArc{},
		Diagnostics: []model.DiagnosticItem{},
		Logs:        m.recentLogsLocked(),
		GeneratedAt: time.Now(),
	}
}
