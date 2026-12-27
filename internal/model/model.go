package model

import "time"

// CockpitSnapshot is the primary JSON contract returned by /api/snapshot
// and consumed by the parabolic SVG cockpit frontend.
type CockpitSnapshot struct {
	Repo            RepoMeta         `json:"repo"`
	Repos           []RepoOption     `json:"repos"`
	Nodes           []CommitNode     `json:"nodes"`
	Branches        []BranchArc      `json:"branches"`
	Diagnostics     []DiagnosticItem `json:"diagnostics"`
	Logs            []ActionLogEntry `json:"logs,omitempty"`
	PendingProposal *CommitProposal  `json:"pendingProposal,omitempty"`
	GeneratedAt     time.Time        `json:"generatedAt"`
}

// CommitProposal represents a staged proposal created by an AI agent (e.g. via MCP).
// It does NOT perform any commit/push until the user explicitly reviews and confirms in the UI.
type CommitProposal struct {
	ID                string   `json:"id"`
	BranchName        string   `json:"branchName"`
	BaseBranch        string   `json:"baseBranch"`
	Message           string   `json:"message"`
	Files             []string `json:"files"`
	PRTitle           string   `json:"prTitle"`
	PRBody            string   `json:"prBody"`
	DiffStat          string   `json:"diffStat,omitempty"`
	FilesChanged      int      `json:"filesChanged"`
	TotalLines        int      `json:"totalLines"`
	IsLargeDiff       bool     `json:"isLargeDiff"`
	CreatedAt         string   `json:"createdAt"`
	ShieldResult      string   `json:"shieldResult,omitempty"`
	CountCheckMatch   bool     `json:"countCheckMatch"`
	CountCheckMessage string   `json:"countCheckMessage,omitempty"`
	// RepoName: önerinin oluşturulduğu projenin adı (kartta "Proje: X" olarak gösterilir).
	RepoName string `json:"repoName,omitempty"`
	// RepoPath: önerinin oluşturulduğu depo. Onay başka bir projede yapılmasın diye (yanlış depoya commit).
	RepoPath string `json:"repoPath,omitempty"`
}

// RepoOption describes a selectable workspace repository (live or simulated).
type RepoOption struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Mode          string `json:"mode"` // "simulation" | "live"
	DefaultBranch string `json:"defaultBranch"`
	OpenPRs       int    `json:"openPRs"`
	Ahead         int    `json:"ahead"`
	Behind        int    `json:"behind"`
	// PendingProposal: bu projede onay bekleyen bir öneri kartı var (proje seçicide 📥 rozeti).
	PendingProposal bool `json:"pendingProposal,omitempty"`
	// QueueRunning: bu projede arka planda bir kuyruk koşusu SÜRÜYOR (proje seçicide ⏳ rozeti; başka projedeyken de görünür).
	QueueRunning bool `json:"queueRunning,omitempty"`
}

// RepoMeta holds active repository metadata and spine sync status.
// StashInfo: `git stash list` kaydı (salt okunur bilgi).
type StashInfo struct {
	Ref     string `json:"ref"`
	Message string `json:"message"`
}

type RepoMeta struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	// CurrentBranch: çalışma klasörünün şu an açık olduğu dal (canlı depoda; detached HEAD'de boş). Üst çubuktaki "Şu an" çipini besler.
	CurrentBranch string `json:"currentBranch,omitempty"`
	// Stashes: depodaki stash kayıtları (en fazla 20); boşsa yok. Yalnızca canlı depoda dolar.
	Stashes       []StashInfo `json:"stashes,omitempty"`
	DefaultBranch string      `json:"defaultBranch"`
	// BaseBranchPinned: omurga dalı kullanıcı tarafından elle seçildi (false = otomatik tespit).
	BaseBranchPinned bool `json:"baseBranchPinned,omitempty"`
	// MainCI: omurga dalının son CI çalıştırması (merge sonrası testler). Okunamıyorsa/yoksa nil: "yeşil" varsayılmaz.
	MainCI *MainCIStatus `json:"mainCI,omitempty"`
	// LatestRelease: en son v* etiketinin GitHub Release (Draft/Published) ve etiket CI (Desktop Packages / Release Artifacts) durumu.
	LatestRelease *ReleaseStatus `json:"latestRelease,omitempty"`
	// QueueRun: çalışan (yalnızca "running") otomatik kuyruk koşusunun özeti; kartlardaki "kuyrukta" rozetini besler. Koşu yoksa/bittiyse nil.
	QueueRun *QueueRunBrief `json:"queueRun,omitempty"`
	// StrictUpToDate: korumada "dal güncel olmalı" AÇIK mı (gerideki PR birleşemez). Okunamıyorsa/bilinmiyorsa false: arayüz geride kalan
	// PR'a "güncelle" önermez, GitHub reddederse açıklayıcı hata gösterir (kural uydurulmaz).
	StrictUpToDate bool `json:"strictUpToDate,omitempty"`
	// RequiredChecks: varsayılan dalda birleştirmek için GEÇMESİ ZORUNLU CI kontrol adları (Ruleset + klasik koruma; salt okunur). Boş = zorunlu kontrol yok
	// ya da okunamadı. Bir PR'ın CI durumu henüz yokken (GitHub kontrolleri birkaç sn geç açar) düz "Merge" yerine "CI bitince" sunmak için kullanılır.
	RequiredChecks []string `json:"requiredChecks,omitempty"`
	// OpenPRsTruncated: açık PR listesi sınıra (QueueFetchLimit) dayandı; daha fazla açık PR olabilir ve kuyruk/kartlarda görünmeyebilir.
	OpenPRsTruncated bool `json:"openPRsTruncated,omitempty"`
	// QueueFetchLimit / QueueBatchSize: proje başına dinamik kuyruk limitleri (varsayılan 20 / 20).
	QueueFetchLimit int `json:"queueFetchLimit,omitempty"`
	QueueBatchSize  int `json:"queueBatchSize,omitempty"`
	// TotalRemoteBranches: uzak depodaki toplam açık (varsayılan/uzun ömürlü hariç) dal sayısı; 32'lik pencere kesmesinden etkilenmez.
	TotalRemoteBranches int `json:"totalRemoteBranches,omitempty"`
	// BaseCandidates: omurga olarak seçilebilecek yerel dallar (yalnızca canlı depoda dolu).
	BaseCandidates []string `json:"baseCandidates,omitempty"`
	// Tracks: 2+ uzun ömürlü dal (main, beta, develop...) varsa 2.5D çoklu ray görünümü (aktif önde, pasifler arkada soluk).
	Tracks []RailTrack `json:"tracks,omitempty"`
	// CrossRailLinks: aktif ray ile pasif raylar arasındaki birleşme/terfi (develop -> beta, beta -> main) köprüleri.
	CrossRailLinks    []CrossRailLink `json:"crossRailLinks,omitempty"`
	RemoteName        string          `json:"remoteName"`
	Ahead             int             `json:"ahead"`
	Behind            int             `json:"behind"`
	DirtyCount        int             `json:"dirtyCount"`
	Mode              string          `json:"mode"` // "simulation" | "live"
	VersionTag        string          `json:"versionTag,omitempty"`
	CurrentUser       string          `json:"currentUser,omitempty"`
	TeamMode          bool            `json:"teamMode,omitempty"`
	BranchProtected   bool            `json:"branchProtected"`
	ProtectionSummary string          `json:"protectionSummary,omitempty"`
	// ProtectionState: "active" | "none" | "unknown". "unknown" = durum okunamadı (yetki yok, zaman aşımı,
	// gh yok, GitHub dışı uzak depo); "Korumasız" ile karıştırılmamalıdır.
	ProtectionState string `json:"protectionState,omitempty"`
	// SyncSteps: veri toplama adımlarının (git fetch, PR listesi, koruma...) son durumu.
	SyncSteps   []SyncStep `json:"syncSteps,omitempty"`
	AppVersion  string     `json:"appVersion,omitempty"`
	SourceBuild bool       `json:"sourceBuild,omitempty"` // ldflags olmadan, git klasöründen derlenmiş (sürüm numarası güvenilmez)
	BuildRev    string     `json:"buildRev,omitempty"`    // SourceBuild iken kısa commit
	// ExecPath: çalışan GitArc ikilisinin mutlak yolu (MCP yapılandırması `command` için; açık projenin klasörü DEĞİL).
	ExecPath        string   `json:"execPath,omitempty"`
	LatestVersion   string   `json:"latestVersion,omitempty"`
	UpdateAvailable bool     `json:"updateAvailable,omitempty"`
	CacheHits       int      `json:"cacheHits,omitempty"`
	SecretPatterns  []string `json:"secretPatterns,omitempty"`
	NoGitAddAll     bool     `json:"noGitAddAll,omitempty"`
}

// DiffStat represents a summary of working tree changes (e.g. from git diff --stat).
type DiffStat struct {
	Stat         string `json:"stat"`
	FilesChanged int    `json:"filesChanged"`
	Insertions   int    `json:"insertions"`
	Deletions    int    `json:"deletions"`
	TotalLines   int    `json:"totalLines"`
	IsLargeDiff  bool   `json:"isLargeDiff"`
}

// DiffFileSummary represents changes for a single file within a diff.
type DiffFileSummary struct {
	Path      string `json:"path"`
	OldPath   string `json:"oldPath,omitempty"`
	Status    string `json:"status"` // "M", "A", "D", "R"
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	// Patch: yalnızca bu dosyanın diff'i (satır içi paneller için; çok büyükse kırpılır, tamamı RawDiff'tedir).
	Patch string `json:"patch,omitempty"`
}

// DiffResult represents a full diff inspection result for a commit, branch, or working tree.
type DiffResult struct {
	Target       string            `json:"target"`
	Type         string            `json:"type"` // "branch", "commit", "working-tree", "pr"
	Title        string            `json:"title"`
	RawDiff      string            `json:"rawDiff"`
	Files        []DiffFileSummary `json:"files"`
	FilesChanged int               `json:"filesChanged"`
	TotalAdds    int               `json:"totalAdds"`
	TotalDels    int               `json:"totalDels"`
}

// CommitNode represents a commit along the central main/develop spine.
type CommitNode struct {
	SHA          string `json:"sha"`
	ShortSHA     string `json:"shortSha"`
	Subject      string `json:"subject"`
	Author       string `json:"author"`
	RelativeTime string `json:"relativeTime"`
	SpineIndex   int    `json:"spineIndex"`
	IsMerge      bool   `json:"isMerge"`
	Tag          string `json:"tag,omitempty"`
	IsHEAD       bool   `json:"isHead,omitempty"`
}

// BranchArc represents a single branch lifecycle curve (half parabola or full arch)
// along with its unified remote (PR/CI) and local (HEAD/dirty) capsule metadata.
type BranchArc struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Hemisphere      string `json:"hemisphere"` // "upper" (Remote/PR) | "lower" (Local/Unpushed)
	State           string `json:"state"`      // "open" | "merged" | "gone"
	Lane            int    `json:"lane"`       // 1..K assigned by interval packing
	StartSpineIndex int    `json:"startSpineIndex"`
	EndSpineIndex   int    `json:"endSpineIndex"`
	BaseSHA         string `json:"baseSha"`
	MergeSHA        string `json:"mergeSha,omitempty"`
	// HistoryOnly: birleşmiş ama merge noktası omurga penceresinde (son N commit) bulunamayan dal.
	// Gerçek bir konumu olmadığı için parabol olarak çizilmez; arayüzde "geçmiş" çipinde listelenir.
	HistoryOnly bool `json:"historyOnly,omitempty"`
	// LongLived: develop/release/* gibi uzun ömürlü dal; kalıntı temizliğinden ve silmeden korunur.
	LongLived bool `json:"longLived,omitempty"`
	// BaseOutsideWindow: dalın ayrıldığı commit omurga penceresinin (son 12 commit) başında ya da daha eskisinde; konum "en sol".
	BaseOutsideWindow bool `json:"baseOutsideWindow,omitempty"`
	// Prunable: "🧹 Temizle" bu dal için gerçekten bir şey yapabilir (sayaç ve temizlik aynı kuralı kullanır).
	Prunable   bool   `json:"prunable,omitempty"`
	ColorToken string `json:"colorToken,omitempty"`

	// Upper layer of Branch Pair Capsule (GitHub Remote / PR / Review / CI)
	HasRemote  bool      `json:"hasRemote"`
	RemoteRef  string    `json:"remoteRef,omitempty"`
	OriginGone bool      `json:"originGone"`
	PR         *PRStatus `json:"pr,omitempty"`

	// Lower layer of Branch Pair Capsule (Local Branch / HEAD / Working Tree)
	HasLocal bool   `json:"hasLocal"`
	LocalSHA string `json:"localSha,omitempty"`
	Author   string `json:"author,omitempty"`
	IsHEAD   bool   `json:"isHead"`
	// WorktreePath: dal BAŞKA bir klasörde (git worktree) açıksa o klasör. Böyle bir dal silinemez/geçilemez; "temizle" adayı sayılmaz.
	WorktreePath     string `json:"worktreePath,omitempty"`
	AheadMain        int    `json:"aheadMain"`
	BehindMain       int    `json:"behindMain"`
	RemoteAhead      int    `json:"remoteAhead"`
	RemoteBehind     int    `json:"remoteBehind"`
	UncommittedCount int    `json:"uncommittedCount"`
	LastCommitMsg    string `json:"lastCommitMsg,omitempty"`
	// ParentBranch: yalnızca "(yerel)" eşlik kartında dolu: kartın temsil ettiği GERÇEK git dalı. Kartın Name'i görünen addır
	// ("dal (yerel)") ve git dal adı olarak GEÇERSİZDİR; işlemler bu alanla gerçek dala gider.
	ParentBranch string `json:"parentBranch,omitempty"`

	// Smart Diagnostics & Conflict Radar
	ChangedFiles   []string         `json:"changedFiles"`
	UnpushedList   []CommitNode     `json:"unpushedList,omitempty"`
	Conflict       *ConflictDetail  `json:"conflict,omitempty"`
	CrossPR        []CrossPRWarning `json:"crossPr,omitempty"`
	CanAmendCommit bool             `json:"canAmendCommit,omitempty"`
	SuggestedCmd   string           `json:"suggestedCmd,omitempty"`
	DraftPRTitle   string           `json:"draftPrTitle,omitempty"`
	DraftPRBody    string           `json:"draftPrBody,omitempty"`
}

// PRStatus models GitHub Pull Request review & Actions CI status.
type PRStatus struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	Body        string    `json:"body,omitempty"`
	Author      string    `json:"author"`
	BaseRef     string    `json:"baseRef,omitempty"` // GitHub hedef dalı (örn. main, beta, develop) — çoklu rayda PR izolasyonu için
	URL         string    `json:"url,omitempty"`
	ReviewState string    `json:"reviewState"`  // "APPROVED" | "CHANGES_REQUESTED" | "REVIEW_REQUIRED" | "MERGED" | "" (belirtilmemiş: inceleme zorunlu değil / henüz karar yok)
	CI          *CIStatus `json:"ci,omitempty"` // nil = CI durumu bilinmiyor (kontrol yok/henüz raporlanmadı); yeşil/sürüyor uydurulmaz
	// Mergeable: GitHub'ın kendi hesabı ("MERGEABLE" | "CONFLICTING" | "UNKNOWN" | ""). Boş = bilinmiyor (uydurulmaz). GitHub `merge=union`
	// gibi yerel birleştirme sürücülerini uygulamaz: yerelde temiz görünen PR burada CONFLICTING olabilir.
	Mergeable string `json:"mergeable,omitempty"`
}

// RailTrack summarizes a long-lived environment rail (e.g. main, beta, develop) for the 2.5D multi-rail cockpit.
type RailTrack struct {
	Name       string       `json:"name"`
	Active     bool         `json:"active,omitempty"`
	Position   string       `json:"position"` // "above" | "active" | "below"
	Tone       string       `json:"tone"`     // "emerald" | "amber" | "purple" | "sky"
	AheadBase  int          `json:"aheadBase,omitempty"`
	BehindBase int          `json:"behindBase,omitempty"`
	OpenPRs    int          `json:"openPrs,omitempty"`
	Nodes      []CommitNode `json:"nodes,omitempty"`
}

// CrossRailLink represents a merge or open promotion PR connecting two environment rails (e.g. develop -> beta, beta -> main).
type CrossRailLink struct {
	ID        string `json:"id"`
	FromRail  string `json:"fromRail"`
	ToRail    string `json:"toRail"`
	FromSHA   string `json:"fromSha,omitempty"`
	ToSHA     string `json:"toSha,omitempty"`
	Direction string `json:"direction"` // "incoming" (passive -> active) | "outgoing" (active -> passive)
	State     string `json:"state"`     // "merged" | "open_pr"
	PRNumber  int    `json:"prNumber,omitempty"`
	Label     string `json:"label"`
}

// CIStatus holds GitHub Actions run status and extracted failure summaries.
type CIStatus struct {
	State      string          `json:"state"` // "SUCCESS" | "FAILURE" | "RUNNING"
	Workflow   string          `json:"workflow"`
	RunID      string          `json:"runId,omitempty"`
	Duration   string          `json:"duration"`
	FailedStep string          `json:"failedStep,omitempty"`
	Extracts   []CIFailExtract `json:"extracts,omitempty"`
	RawLog     string          `json:"rawLog,omitempty"`
	Checks     []CICheckStep   `json:"checks,omitempty"`
}

// MainCIStatus: varsayılan (omurga) dalın son CI çalıştırması, yani merge SONRASI testlerin sonucu.
type MainCIStatus struct {
	State     string          `json:"state"` // "SUCCESS" | "FAILURE" | "RUNNING"
	Workflow  string          `json:"workflow,omitempty"`
	Branch    string          `json:"branch,omitempty"`
	SHA       string          `json:"sha,omitempty"` // kısa
	Title     string          `json:"title,omitempty"`
	URL       string          `json:"url,omitempty"`
	UpdatedAt string          `json:"updatedAt,omitempty"`
	Checks    []CICheckStep   `json:"checks,omitempty"`
	RawLog    string          `json:"rawLog,omitempty"`
	Extracts  []CIFailExtract `json:"extracts,omitempty"`
}

// ReleaseStatus tracks the latest v* tag's GitHub Release (Draft/Published) and tag-triggered CI workflows.
type ReleaseStatus struct {
	Tag       string        `json:"tag"`
	State     string        `json:"state"`               // "DRAFT" | "PUBLISHED" | ""
	URL       string        `json:"url,omitempty"`       // GitHub Release page URL
	CIState   string        `json:"ciState,omitempty"`   // "RUNNING" | "SUCCESS" | "FAILURE" | ""
	Workflow  string        `json:"workflow,omitempty"`  // primary / failing workflow name
	FailedRun string        `json:"failedRun,omitempty"` // GitHub Actions URL of failed/cancelled run (for --failed rerun)
	Checks    []CICheckStep `json:"checks,omitempty"`    // workflows triggered on this tag
	Assets    []string      `json:"assets,omitempty"`    // uploaded GitHub Release asset filenames
	UpdatedAt string        `json:"updatedAt,omitempty"`
}

// CICheckStep models an individual GitHub Actions status check or job.
type CICheckStep struct {
	Name       string `json:"name"`
	Workflow   string `json:"workflow,omitempty"`
	Status     string `json:"status"`     // "COMPLETED" | "IN_PROGRESS" | "QUEUED"
	Conclusion string `json:"conclusion"` // "SUCCESS" | "FAILURE" | "SKIPPED" | "CANCELLED"
	DetailsURL string `json:"detailsUrl,omitempty"`
}

// CIFailExtract is a noise-free parsed line from raw CI logs.
type CIFailExtract struct {
	Kind     string `json:"kind"` // "test_fail" | "panic" | "compile_error" | "lint_fail"
	Symbol   string `json:"symbol"`
	FileLine string `json:"fileLine,omitempty"`
	Message  string `json:"message"`
	ReproCmd string `json:"reproCmd,omitempty"`
	// Class: düzeltmenin kimde olacağına dair KABA ipucu. "mekanik" (derleme/lint: genelde açık ve küçük düzeltme) ya da
	// "mantik" (test/panic: neden insan/güçlü model bakışı gerektirir). Flaky teşhisi geçmiş ister (aynı SHA'da yeniden koşu); burada YAPILMAZ.
	Class string `json:"class,omitempty"`
}

// ConflictDetail reports in-memory `git merge-tree --write-tree` results.
type ConflictDetail struct {
	HasConflict       bool     `json:"hasConflict"`
	Files             []string `json:"files,omitempty"`
	IsChangelogOrLock bool     `json:"isChangelogOrLock"`
	Strategy          string   `json:"strategy,omitempty"` // "union-changelog" | "lock-tidy" | "manual"
	PreviewUnified    string   `json:"previewUnified,omitempty"`
	Resolved          bool     `json:"resolved"`
	ResolvedNote      string   `json:"resolvedNote,omitempty"`
}

// CrossPRWarning signals file overlap with another open PR/branch.
type CrossPRWarning struct {
	OtherBranchID string   `json:"otherBranchId"`
	OtherBranch   string   `json:"otherBranch"`
	OtherPRNumber int      `json:"otherPrNumber,omitempty"`
	SharedFiles   []string `json:"sharedFiles"`
}

// DiagnosticItem is a prioritized entry in the right-hand smart radar panel.
type DiagnosticItem struct {
	ID         string   `json:"id"`
	Severity   string   `json:"severity"` // "critical" | "warning" | "info"
	Kind       string   `json:"kind"`     // "ci_failure" | "conflict" | "cross_pr" | "prune_candidate" | "main_ci_failure" | "stale_branch"
	BranchID   string   `json:"branchId"`
	BranchName string   `json:"branchName"`
	Title      string   `json:"title"`
	Detail     string   `json:"detail"`
	ActionHint string   `json:"actionHint,omitempty"`
	Files      []string `json:"files,omitempty"`
	URL        string   `json:"url,omitempty"` // ilgili bağlantı (örn. kırık main CI çalıştırması)
}

// ConflictFileDiff holds the 3-way conflict hunk window and the 3 automatic resolution previews.
type ConflictFileDiff struct {
	Path          string `json:"path"`
	StartLine     int    `json:"startLine"`
	EndLine       int    `json:"endLine"`
	ConflictHunks string `json:"conflictHunks"` // Sol Panel: <<<<<<< origin/main ... ======= ... >>>>>>> dal
	UnionPreview  string `json:"unionPreview"`  // 1. Adım: Her İkisini Koru (Union)
	OursPreview   string `json:"oursPreview"`   // 2. Adım: Main'i Baz Al (Ours)
	TheirsPreview string `json:"theirsPreview"` // 3. Adım: Dalı Baz Al (Theirs)
}

// StrategyAdvice describes a conflict resolution strategy recommendation and risk badge.
type StrategyAdvice struct {
	Strategy string `json:"strategy"` // "union" | "ours" | "theirs" | "custom"
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Badge    string `json:"badge"` // "★ ÖNERİLEN" | "✓ Güvenli" | "⚠ Kodda Çift Tanım Riski"
	Tone     string `json:"tone"`  // "ok" | "warn" | "accent"
}

// ConflictStudioPayload is returned by /api/conflict/inspect for the side-by-side Conflict Studio modal.
type ConflictStudioPayload struct {
	BranchID             string             `json:"branchId"`
	BranchName           string             `json:"branchName"`
	BaseRef              string             `json:"baseRef"`
	Recommended          string             `json:"recommended"` // "union" | "ours" | "theirs" | "custom"
	RecommendationReason string             `json:"recommendationReason"`
	Strategies           []StrategyAdvice   `json:"strategies,omitempty"`
	AIPrompt             string             `json:"aiPrompt"` // 4. Adım: Kota dostu hazır AI / MCP çözüm istemi
	Files                []ConflictFileDiff `json:"files"`
}

// ActionLogEntry records recent cockpit operations and detailed error diagnostics.
type ActionLogEntry struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`  // "info" | "ok" | "error"
	Action    string `json:"action"` // örn. "Çakışma Çözümü", "Dal Silme", "PR Merge"
	Branch    string `json:"branch,omitempty"`
	Message   string `json:"message"`
	Detail    string `json:"detail,omitempty"`
	// RepoID: kaydın oluştuğu proje. Günlük proje başına gösterilir (bir projenin hatası ötekinin günlüğünde görünmesin);
	// boş (eski kayıtlar) her projede görünür, böylece hiçbir şey kaybolmaz.
	RepoID string `json:"repoId,omitempty"`
	// RepoName: yalnızca denetim günlüğü (MCP gitarc_audit_log) okunurken doldurulur; saklanmaz.
	RepoName string `json:"repoName,omitempty"`
}

// SyncStep, bir veri toplama adımının (git fetch, gh PR listesi, koruma sorgusu) son durumudur.
// Arayüz bunu "main ↔ origin/main (Synced)" rozetinin altında gösterir; böylece "Synced" yazarken
// aslında hangi verinin eski/eksik olduğu görünür.
type SyncStep struct {
	ID         string `json:"id"`                   // "fetch" | "prs" | "merged" | "protection"
	Label      string `json:"label"`                // kullanıcıya gösterilen kısa ad
	State      string `json:"state"`                // "ok" | "pending" | "stale" | "failed" | "unknown" | "skipped"
	At         string `json:"at,omitempty"`         // son tamamlanma, RFC3339
	DurationMs int64  `json:"durationMs,omitempty"` // son denemenin süresi
	Count      int    `json:"count,omitempty"`      // örn. bulunan PR sayısı
	Detail     string `json:"detail,omitempty"`     // hata / açıklama
}
