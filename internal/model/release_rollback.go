package model

// ReleaseRunRef: bir etikete bağlı, hâlâ süren GitHub Actions koşusu.
type ReleaseRunRef struct {
	ID       string `json:"id"`
	Workflow string `json:"workflow,omitempty"`
	Status   string `json:"status,omitempty"`
}

// ReleaseRollbackPlan: "Durdur & Sil"in SALT OKUNUR planı: bir sürümün etiketi, GitHub taslağı ve süren koşuları. Yayınlanmış (taslak
// olmayan) sürüm ASLA silinmez; kullanıcılar indirmiş/güncelleme almış olabilir.
type ReleaseRollbackPlan struct {
	Mode    string `json:"mode"` // "live" | "simulation"
	Version string `json:"version"`

	ScriptRunning bool            `json:"scriptRunning,omitempty"` // release betiği şu an bu uygulamada çalışıyor
	LocalTag      bool            `json:"localTag,omitempty"`
	RemoteTag     bool            `json:"remoteTag,omitempty"`
	TagSHA        string          `json:"tagSha,omitempty"`
	ReleaseExists bool            `json:"releaseExists,omitempty"`
	Draft         bool            `json:"draft,omitempty"`
	Prerelease    bool            `json:"prerelease,omitempty"`
	Runs          []ReleaseRunRef `json:"runs,omitempty"`

	Ready       bool     `json:"ready"`
	Blockers    []string `json:"blockers,omitempty"`
	Actions     []string `json:"actions,omitempty"` // onaylanırsa yapılacaklar (sırayla, insan okunur)
	Fingerprint string   `json:"fingerprint,omitempty"`
}

// ReleaseRollbackResult: geri alma sonucu.
type ReleaseRollbackResult struct {
	OK       bool            `json:"ok"`
	Version  string          `json:"version"`
	Done     []string        `json:"done"`
	Message  string          `json:"message"`
	Snapshot CockpitSnapshot `json:"snapshot"`
}
