package gitengine

import (
	"runtime/debug"
	"strings"
)

// sourceBaselineVersion: kaynakta yazılı sürüm (VERSION dosyası ve web/ içindeki sabit metinlerle tutarlı kalır, bkz. version_test.go).
// Gerçek sürüm derlemeleri `-ldflags "-X gitarc/internal/gitengine.AppVersion=X.Y.Z"` ile bunu EZER.
const sourceBaselineVersion = "0.10.0"

// readBuildInfo: testte değiştirilir.
var readBuildInfo = debug.ReadBuildInfo

// IsSourceBuild: bu ikili bir sürüm derlemesi DEĞİL, bir git klasöründen düz `go build` ile derlenmiş mi?
// Sürüm numarası ldflags ile basılmamışsa kaynaktaki taban numara (sourceBaselineVersion) gerçek sürümü temsil etmez; arayüz bu durumda
// eski bir "v0.10.0" yerine "dev · <kısa sha>" gösterir ve sürüm karşılaştırması yapmaz. `go test` ikilileri VCS bilgisi taşımaz → false.
func IsSourceBuild() bool {
	if AppVersion != sourceBaselineVersion {
		return false
	}
	bi, ok := readBuildInfo()
	if !ok {
		return false
	}
	hasRev := false
	for _, s := range bi.Settings {
		if s.Key == "-ldflags" && strings.Contains(s.Value, "AppVersion=") {
			return false
		}
		if s.Key == "vcs.revision" && s.Value != "" {
			hasRev = true
		}
	}
	return hasRev
}

// BuildRevision: kaynaktan derlemede kısa commit (kirli ağaçtan derlendiyse "-dirty" eki); bilinmiyorsa "".
func BuildRevision() string {
	bi, ok := readBuildInfo()
	if !ok {
		return ""
	}
	rev, dirty := "", false
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if rev != "" && dirty {
		rev += "-dirty"
	}
	return rev
}

// VersionChipText: üst çubuktaki sürüm rozetinin ve açılış HTML'inin metni ("v0.10.17" ya da "dev · 1a2b3c4").
func VersionChipText() string {
	if IsSourceBuild() {
		if rev := BuildRevision(); rev != "" {
			return "dev · " + rev
		}
		return "dev"
	}
	return "v" + AppVersion
}
