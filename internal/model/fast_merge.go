package model

// FastMergeOptions: hızlı birleştirme planı ve koşusu için isteğe bağlı ayarlar.
type FastMergeOptions struct {
	BaseBranch   string `json:"baseBranch,omitempty"`
	DeleteBranch bool   `json:"deleteBranch,omitempty"`
	PRNumbers    []int  `json:"prNumbers,omitempty"`
}

// FastMergeCheckResult: tek bir CI kontrolünün (zorunlu veya bilgi amaçlı) sonucu.
type FastMergeCheckResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"` // SUCCESS | FAILURE | PENDING | CANCELLED | MISSING | SKIPPED | UNKNOWN
	Conclusion string `json:"conclusion,omitempty"`
	Required   bool   `json:"required"`
	DetailsURL string `json:"detailsUrl,omitempty"`
}

// FastMergeItem: hızlı birleştirme planındaki tek bir PR'ın değerlendirmesi.
type FastMergeItem struct {
	Number         int                    `json:"number"`
	Branch         string                 `json:"branch"`
	Title          string                 `json:"title"`
	URL            string                 `json:"url,omitempty"`
	HeadSHA        string                 `json:"headSha"`
	Mergeable      string                 `json:"mergeable"` // MERGEABLE | CONFLICTING | UNKNOWN
	Draft          bool                   `json:"draft,omitempty"`
	ReviewDecision string                 `json:"reviewDecision,omitempty"`
	Decision       string                 `json:"decision"` // mergeable | skipped
	Reason         string                 `json:"reason"`
	RequiredChecks []FastMergeCheckResult `json:"requiredChecks,omitempty"`
	InfoChecks     []FastMergeCheckResult `json:"infoChecks,omitempty"`
}

// FastMergePlan: salt okunur hızlı birleştirme planı.
type FastMergePlan struct {
	Mode           string          `json:"mode"`
	BaseBranch     string          `json:"baseBranch"`
	MergeMethod    string          `json:"mergeMethod"` // merge | squash | rebase
	RequiredChecks []string        `json:"requiredChecks"`
	StrictUpToDate bool            `json:"strictUpToDate"`
	RulesKnown     bool            `json:"rulesKnown"`
	Runnable       bool            `json:"runnable"`
	Blockers       []string        `json:"blockers,omitempty"`
	Warnings       []string        `json:"warnings,omitempty"`
	Items          []FastMergeItem `json:"items"`
	MergeableCount int             `json:"mergeableCount"`
	SkippedCount   int             `json:"skippedCount"`
	Fingerprint    string          `json:"fingerprint"`
}

// FastMergeRunItem: hızlı birleştirme koşusundaki tek bir PR sonucu.
type FastMergeRunItem struct {
	Number        int                    `json:"number"`
	Branch        string                 `json:"branch"`
	Title         string                 `json:"title"`
	HeadSHA       string                 `json:"headSha"`
	MergeSHA      string                 `json:"mergeSha,omitempty"`
	Status        string                 `json:"status"` // merged | skipped | failed
	Reason        string                 `json:"reason,omitempty"`
	RemoteDeleted bool                   `json:"remoteDeleted,omitempty"`
	DeleteError   string                 `json:"deleteError,omitempty"`
	InfoChecks    []FastMergeCheckResult `json:"infoChecks,omitempty"`
}

// FastMergeResult: hızlı birleştirme koşusunun nihai raporu.
type FastMergeResult struct {
	Mode         string             `json:"mode"`
	BaseBranch   string             `json:"baseBranch"`
	MergeMethod  string             `json:"mergeMethod"`
	StoppedEarly bool               `json:"stoppedEarly"`
	StopReason   string             `json:"stopReason,omitempty"`
	Merged       []FastMergeRunItem `json:"merged"`
	Skipped      []FastMergeRunItem `json:"skipped"`
	Remaining    []int              `json:"remaining,omitempty"`
	MainHeadSHA  string             `json:"mainHeadSha,omitempty"`
	MainCIURL    string             `json:"mainCiUrl,omitempty"`
	MainCIState  string             `json:"mainCiState,omitempty"`
	Warning      string             `json:"warning"`
}
