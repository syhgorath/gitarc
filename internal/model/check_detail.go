package model

// CheckStep: bir CI işinin tek adımı.
type CheckStep struct {
	Number     int    `json:"number"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
}

// CheckDetail: tek bir CI kontrolünün (GitHub Actions işi) uygulama içinde gösterilen ayrıntısı. SALT OKUNUR.
// Günlük satırları güvenilmeyen metindir: yalnızca textContent ile gösterilir.
type CheckDetail struct {
	Mode         string      `json:"mode"` // "live" | "simulation" | "fallback"
	RunID        string      `json:"runId,omitempty"`
	JobID        string      `json:"jobId,omitempty"`
	Name         string      `json:"name,omitempty"`
	Status       string      `json:"status,omitempty"`
	Conclusion   string      `json:"conclusion,omitempty"`
	URL          string      `json:"url,omitempty"` // GitHub'daki sayfa (kopyalanabilir bağlantı olarak gösterilir)
	Steps        []CheckStep `json:"steps"`
	Log          string      `json:"log,omitempty"`
	LogTruncated bool        `json:"logTruncated,omitempty"`
	Notes        []string    `json:"notes,omitempty"`
}
