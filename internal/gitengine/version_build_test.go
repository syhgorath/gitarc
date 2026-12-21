package gitengine

import (
	"runtime/debug"
	"testing"
)

func withBuildInfo(t *testing.T, version string, settings ...debug.BuildSetting) {
	t.Helper()
	oldRead, oldVer := readBuildInfo, AppVersion
	readBuildInfo = func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Settings: settings}, true }
	AppVersion = version
	t.Cleanup(func() { readBuildInfo, AppVersion = oldRead, oldVer })
}

func TestSourceBuildShowsDevInsteadOfStaleBaselineVersion(t *testing.T) {
	withBuildInfo(t, sourceBaselineVersion,
		debug.BuildSetting{Key: "vcs.revision", Value: "0123456789abcdef"},
		debug.BuildSetting{Key: "vcs.modified", Value: "true"})
	if !IsSourceBuild() {
		t.Fatal("ldflags'siz, git klasöründen derlenen ikili kaynak derlemesi sayılmalı")
	}
	if got, want := VersionChipText(), "dev · 0123456-dirty"; got != want {
		t.Fatalf("chip = %q, want %q", got, want)
	}
}

func TestStampedReleaseBuildKeepsRealVersion(t *testing.T) {
	// release.yml / create-release.sh / desktop sidecar: -ldflags "-X ...AppVersion=X.Y.Z"
	withBuildInfo(t, "0.10.17",
		debug.BuildSetting{Key: "vcs.revision", Value: "0123456789abcdef"})
	if IsSourceBuild() || VersionChipText() != "v0.10.17" {
		t.Fatalf("damgalı sürüm derlemesi gerçek sürümü göstermeli, chip=%q", VersionChipText())
	}
	// Numara taban değerle aynı kalsa bile ldflags AppVersion'ı bastıysa kaynak derlemesi değildir.
	withBuildInfo(t, sourceBaselineVersion,
		debug.BuildSetting{Key: "-ldflags", Value: "-s -w -X gitarc/internal/gitengine.AppVersion=0.10.0"},
		debug.BuildSetting{Key: "vcs.revision", Value: "0123456789abcdef"})
	if IsSourceBuild() {
		t.Fatal("ldflags AppVersion basmışsa kaynak derlemesi sayılmamalı")
	}
}

func TestBinaryWithoutVCSInfoIsNotASourceBuild(t *testing.T) {
	withBuildInfo(t, sourceBaselineVersion) // `go test` ikilileri vcs.* taşımaz
	if IsSourceBuild() || VersionChipText() != "v"+sourceBaselineVersion {
		t.Fatalf("VCS bilgisi yoksa eski davranış korunmalı, chip=%q", VersionChipText())
	}
}

func TestCheckForUpdatesNeverClaimsUpdateForSourceBuild(t *testing.T) {
	withBuildInfo(t, sourceBaselineVersion, debug.BuildSetting{Key: "vcs.revision", Value: "abcdef1234567"})
	m := NewManager("sim")
	res, err := m.CheckForUpdates()
	if err != nil {
		t.Fatal(err)
	}
	if res["updateAvailable"] != false || res["installable"] != false || res["sourceBuild"] != true {
		t.Fatalf("kaynak derlemesi 'güncelleme var' / 'kurulabilir' demez: %v", res)
	}
	if note, _ := res["note"].(string); note == "" {
		t.Fatal("kullanıcıya nedeni söylenmeli")
	}
}
