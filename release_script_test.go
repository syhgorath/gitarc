package main

import (
	"os"
	"strings"
	"testing"
)

// Kanal sürümleri izole klasörde (gitarc-release-channel-<id>) koşar. Dosya adı klasör adından türerse indirilebilir dosyalar
// "gitarc-release-channel-<id>-<sürüm>-<os>-<mimari>" olur ve kendini güncelleyen ikili (selfupdate AssetName: gitarc-<sürüm>-<os>-<mimari>) bulamaz.
func TestReleaseScriptNamesBinariesIndependentOfWorkingFolder(t *testing.T) {
	raw, err := os.ReadFile("scripts/create-release.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if strings.Contains(s, `basename "$(pwd)"`) {
		t.Fatal(`create-release.sh dosya adını çalışma klasörünün adından türetmemeli (basename "$(pwd)")`)
	}
	if !strings.Contains(s, `BIN_PREFIX="${GITARC_BIN_PREFIX:-gitarc}"`) {
		t.Fatal("create-release.sh dosya adı öneki sabit (gitarc) olmalı: selfupdate.AssetName ile eşleşmeli")
	}
}
