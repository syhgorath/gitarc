package model

// CompareCommit: karşılaştırmadaki tek bir commit (güvenilmeyen metin: yalnızca textContent ile gösterilir).
type CompareCommit struct {
	SHA      string `json:"sha"`
	ShortSHA string `json:"shortSha"`
	Subject  string `json:"subject"`
	Author   string `json:"author,omitempty"`
	When     string `json:"when,omitempty"`
}

// BranchCompare: iki dalın (ya da rayın) SALT OKUNUR karşılaştırması. Base → Head yönünde okunur:
// Ahead = Head'de olup Base'de olmayan commit'ler, Behind = Base'de olup Head'de olmayan commit'ler,
// Files/Additions/Deletions = Base'in içeriğini Head'inkine çeviren GERÇEK içerik farkı.
type BranchCompare struct {
	Mode    string `json:"mode"` // "live" | "simulation" | "fallback"
	Base    string `json:"base"`
	Head    string `json:"head"`
	BaseRef string `json:"baseRef,omitempty"` // gerçekten okunan ref (örn. origin/main)
	HeadRef string `json:"headRef,omitempty"`

	Ahead         int             `json:"ahead"`
	Behind        int             `json:"behind"`
	AheadCommits  []CompareCommit `json:"aheadCommits"`
	BehindCommits []CompareCommit `json:"behindCommits"`

	Files     []DiffFileSummary `json:"files"` // Patch içermez (yalnızca ad + ekleme/silme)
	Additions int               `json:"additions"`
	Deletions int               `json:"deletions"`

	// Identical: iki dalın İÇERİĞİ aynı. Commit sayıları farklı olabilir (örn. yalnızca birleştirme commit'leri).
	Identical bool `json:"identical"`
	// Truncated: commit ya da dosya listesi kırpıldı (sayılar tamdır).
	Truncated bool     `json:"truncated,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}
