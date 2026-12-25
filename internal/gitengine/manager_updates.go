package gitengine

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gitarc/internal/selfupdate"
)

func updateChannelFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".gitarc")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "update-channel"), nil
}

// UpdateChannel returns the persisted update channel ("stable" or "beta"). Defaults to "stable".
func (m *Manager) UpdateChannel() string { return ReadUpdateChannel() }

// ReadUpdateChannel: kalıcı güncelleme kanalı ("stable" | "beta"); okunamazsa "stable". `gitarc update` ile sunucu aynı dosyayı okur.
func ReadUpdateChannel() string {
	p, err := updateChannelFilePath()
	if err != nil {
		return "stable"
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return "stable"
	}
	if strings.EqualFold(strings.TrimSpace(string(raw)), "beta") {
		return "beta"
	}
	return "stable"
}

// SetUpdateChannel persists the update channel ("stable" or "beta") to ~/.gitarc/update-channel.
func (m *Manager) SetUpdateChannel(ch string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(ch))
	if norm != "stable" && norm != "beta" {
		return "", fmt.Errorf("geçersiz güncelleme kanalı: %q ('stable' veya 'beta' olmalı)", ch)
	}
	p, err := updateChannelFilePath()
	if err != nil {
		return "", fmt.Errorf("güncelleme kanalı kaydedilemedi: %v", err)
	}
	if err := os.WriteFile(p, []byte(norm+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("güncelleme kanalı yazılamadı: %v", err)
	}
	m.mu.Lock() // eski kanalın "güncelleme var" bilgisi yeni kanalda yanıltmasın: yeniden denetlenene kadar bilinmiyor
	m.updateAvail, m.latestVer = false, ""
	m.mu.Unlock()
	m.recordLog("ok", "Güncelleme Kanalı", norm, fmt.Sprintf("Güncelleme kanalı '%s' olarak ayarlandı", norm), "")
	return norm, nil
}

// CheckForUpdates inspects remote git tags to detect whether a newer GitArc release exists.
// SetUpdater: kendini güncelleme motorunu değiştirir (testler ve gömülü kullanım; nil = gerçek GitHub'a bağlı varsayılan).
func (m *Manager) SetUpdater(f func() *selfupdate.Updater) {
	m.mu.Lock()
	m.updaterFactory = f
	m.mu.Unlock()
}

// newUpdater: GitArc'ın kendini güncelleme motoru (internal/selfupdate). Sürüm denetimi AÇIK PROJENİN değil GitArc'ın KENDİ deposunun
// release'lerine bakar. `GITARC_SELF_REPO` ("sahip/depo") çatallar ve testler için geçersiz kılar. Testte `updaterFactory` ile değiştirilir.
func (m *Manager) newUpdater() *selfupdate.Updater {
	m.mu.RLock()
	factory := m.updaterFactory
	m.mu.RUnlock()
	if factory != nil {
		return factory()
	}
	u := &selfupdate.Updater{
		Repo:    strings.TrimSpace(os.Getenv("GITARC_SELF_REPO")),
		Version: AppVersion,
		Channel: ReadUpdateChannel(),
		Desktop: os.Getenv("GITARC_DESKTOP") == "1",
	}
	if os.Getenv("GITARC_UPDATE_OFFLINE") == "1" { // testler/CI: ağa hiç çıkma (denetim "okunamadı" döner)
		u.Head = func(string) (int, string) { return 0, "" }
		u.Download = func(string, string, int64) error { return fmt.Errorf("çevrimdışı (GITARC_UPDATE_OFFLINE)") }
	}
	return u
}

// CheckForUpdates: yalnızca kullanıcı "Yeni sürüm var mı?" dediğinde çağrılır (ağ gerekir). Okunamazsa `checkError` dolar ve "güncel" DENMEZ.
// installable: bu platform için İMZALI dosya var ve imzacı tanımlı; değilse note nedeni söyler (arayüz "Güncelle" düğmesini göstermez).
func (m *Manager) CheckForUpdates() (map[string]any, error) {
	updateCmd := "git pull --ff-only origin main && go build -o gitarc ."
	res, err := m.newUpdater().Check()
	latest := res.Latest
	if latest == "" {
		latest = AppVersion
	}
	checkError := ""
	if err != nil {
		checkError = "GitArc'ın sürüm bilgisi okunamadı: " + err.Error()
	}
	avail := checkError == "" && res.Available
	if IsSourceBuild() {
		// Kaynaktan derlenmiş ikilinin sürüm numarası (taban "0.10.0") gerçeği yansıtmaz: "güncelleme var" demek yanıltıcı olur
		// ve imzalı sürüm ikilisiyle yerel derlemeyi sessizce değiştirmek istenmez. Güncelleme: git pull + yeniden derleme.
		avail = false
		res.Installable = false
	}
	m.mu.Lock()
	m.latestVer = latest
	m.updateAvail = avail
	if checkError != "" {
		m.recordLogLocked("info", "Sürüm Kontrolü", "", fmt.Sprintf("Mevcut v%s · Uzak sürüm okunamadı (%s)", AppVersion, checkError), "")
	} else {
		m.recordLogLocked("ok", "Sürüm Kontrolü", "", fmt.Sprintf("Mevcut v%s · Uzak v%s (Güncelleme: %v)", AppVersion, latest, avail), "")
	}
	teamMode := m.teamMode
	m.mu.Unlock()

	out := map[string]any{
		"currentVersion":  AppVersion,
		"latestVersion":   latest,
		"updateAvailable": avail,
		"updateCommand":   updateCmd,
		"teamMode":        teamMode,
		"installable":     avail && res.Installable && !teamMode,
		"channel":         m.UpdateChannel(),
	}
	if res.Asset != "" {
		out["asset"] = res.Asset
	}
	if res.ChannelNote != "" {
		out["channelNote"] = res.ChannelNote
	}
	note := res.Note
	if teamMode && avail {
		note = "takım sunucusu modunda (-team) otomatik güncelleme kapalı: sunucuyu kendiniz güncelleyin"
	}
	if IsSourceBuild() {
		out["sourceBuild"] = true
		out["buildRev"] = BuildRevision()
		note = "Bu ikili kaynaktan derlenmiş (sürüm numarası yok): sürüm karşılaştırması yapılmaz. Güncellemek için: " + updateCmd
	}
	if note != "" {
		out["note"] = note
	}
	if checkError != "" {
		out["checkError"] = checkError
	}
	return out, nil
}

// ApplyUpdate: `version` sürümünü indirir, İMZASINI doğrular ve çalışan ikiliyi değiştirir (yeniden başlatma kullanıcıdadır).
// Takım sunucusu modunda ve demo/çevrimdışı durumda kapalıdır. Başarı ve hata kullanıcı günlüğüne yazılır.
func (m *Manager) ApplyUpdate(version string) (map[string]any, error) {
	if m.IsTeamMode() {
		return nil, fmt.Errorf("takım sunucusu modunda (-team) otomatik güncelleme kapalı")
	}
	if IsSourceBuild() {
		return nil, fmt.Errorf("kaynaktan derlenmiş (dev) ikili otomatik güncellenemez; git pull && go build ile güncelleyin")
	}
	u := m.newUpdater()
	var steps []string
	u.Log = func(s string) { steps = append(steps, s) }
	res, err := u.Apply(version)
	if err != nil {
		m.recordLog("error", "Kendini Güncelleme", "", err.Error(), strings.Join(steps, "\n"))
		return nil, err
	}
	m.recordLog("ok", "Kendini Güncelleme", "", fmt.Sprintf("v%s → v%s kuruldu (imza doğrulandı); yeniden başlatın. Yedek: %s", res.From, res.To, res.Backup), "")
	return map[string]any{"from": res.From, "to": res.To, "backup": res.Backup, "restartRequired": true, "steps": steps}, nil
}

func compareSemver(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")
	for i := 0; i < 3; i++ {
		va, vb := 0, 0
		if i < len(pa) {
			va, _ = strconv.Atoi(strings.Split(pa[i], "-")[0])
		}
		if i < len(pb) {
			vb, _ = strconv.Atoi(strings.Split(pb[i], "-")[0])
		}
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	return 0
}
