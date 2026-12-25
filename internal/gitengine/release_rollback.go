package gitengine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"gitarc/internal/model"
)

// Release'i durdur ve sil ("geri al"): yanlış sürüm kesildiyse (örn. kanal seçilmeden, eski commit'ten) onu YAYINA ALINMADAN geri alır.
//
// Güvenlik kuralları:
//   - Plan salt okunur; uygulama yalnızca planın parmak iziyle çalışır (etiket ucu + taslak durumu + süren koşular değişirse reddedilir).
//   - YAYINLANMIŞ (taslak olmayan) GitHub sürümü ASLA silinmez; kullanıcılar indirmiş / güncelleme almış olabilir (elle GitHub'dan).
//   - Sıra: önce süren koşular durdurulur ve GERÇEKTEN durana kadar beklenir (yayına alma adımı taslağı yayımlayabilirdi); durmadıysa
//     HİÇBİR ŞEY silinmez. Sonra taslak sürüm, uzak etiket, yerel etiket.
//   - Force push yok: uzak etiket `git push <remote> :refs/tags/<etiket>` ile silinir.
//   - Taslağı olmayan bir etiket yalnızca en yeni sürüm etiketiyse ya da bu uygulamanın az önce kestiği sürümse silinebilir.

const rollbackTimeout = 90 * time.Second

// Testlerde kısaltılır.
var (
	rollbackStopWait  = 45 * time.Second
	rollbackPollEvery = 2 * time.Second
)

var reRollbackVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)

func rollbackFingerprint(p model.ReleaseRollbackPlan) string {
	ids := make([]string, 0, len(p.Runs))
	for _, r := range p.Runs {
		ids = append(ids, r.ID)
	}
	sort.Strings(ids)
	raw := strings.Join([]string{p.Version, p.TagSHA, fmt.Sprint(p.LocalTag), fmt.Sprint(p.RemoteTag), fmt.Sprint(p.ReleaseExists), fmt.Sprint(p.Draft), fmt.Sprint(p.ScriptRunning), strings.Join(ids, ",")}, "\x00")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:8])
}

// ReleaseRollbackPlan: SALT OKUNUR. Ne var, ne yapılacak, neden yapılamaz.
func (m *Manager) ReleaseRollbackPlan(version string) (model.ReleaseRollbackPlan, error) {
	version = strings.TrimSpace(version)
	if !reRollbackVersion.MatchString(version) {
		return model.ReleaseRollbackPlan{}, fmt.Errorf("geçersiz sürüm etiketi: %s (örn. v1.2.3)", version)
	}
	if live, ok := m.activeLiveRepo(); ok {
		ctx, cancel := context.WithTimeout(context.Background(), rollbackTimeout)
		defer cancel()
		return m.rollbackPlanLive(ctx, live.path, version), nil
	}
	if m.NoProject() {
		return model.ReleaseRollbackPlan{}, fmt.Errorf("henüz açık bir proje yok")
	}
	return model.ReleaseRollbackPlan{Mode: "simulation", Version: version, Blockers: []string{"simülasyonda geri alınacak gerçek bir release yok"}}, nil
}

func (m *Manager) rollbackPlanLive(ctx context.Context, repoPath, version string) model.ReleaseRollbackPlan {
	plan := model.ReleaseRollbackPlan{Mode: "live", Version: version}
	if m.IsTeamMode() {
		plan.Blockers = append(plan.Blockers, "Team Server modunda release geri alma kapalıdır")
		return plan
	}
	remote := pushRemoteFor(ctx, repoPath, "")
	if remote == "" {
		remote = "origin"
	}
	if running, was := m.runningReleaseVersion(); was && running == version {
		plan.ScriptRunning = true
	}
	if sha, err := revParse(ctx, repoPath, "refs/tags/"+version); err == nil {
		plan.LocalTag, plan.TagSHA = true, sha
	}
	if out, _, err := runCmd(ctx, repoPath, "git", "ls-remote", "--tags", remote, "refs/tags/"+version, "refs/tags/"+version+"^{}"); err == nil {
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if f := strings.Fields(l); len(f) == 2 {
				plan.RemoteTag = true
				if plan.TagSHA == "" || strings.HasSuffix(f[1], "^{}") {
					plan.TagSHA = f[0]
				}
			}
		}
	} else {
		plan.Blockers = append(plan.Blockers, "uzak etiketler okunamadı (ağ ya da yetki); hiçbir şey yapılmadı")
	}
	if out, _, err := runGH(ctx, repoPath, remote, "release", "view", version, "--json", "isDraft,isPrerelease,tagName"); err == nil {
		var rv struct {
			IsDraft      bool `json:"isDraft"`
			IsPrerelease bool `json:"isPrerelease"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(out)), &rv) == nil {
			plan.ReleaseExists, plan.Draft, plan.Prerelease = true, rv.IsDraft, rv.IsPrerelease
		}
	}
	plan.Runs = activeReleaseRuns(ctx, repoPath, remote, version)

	nothing := !plan.ScriptRunning && !plan.LocalTag && !plan.RemoteTag && !plan.ReleaseExists && len(plan.Runs) == 0
	switch {
	case len(plan.Blockers) > 0:
	case nothing:
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("%s için silinecek bir şey yok (ne etiket, ne taslak, ne süren iş)", version))
	case plan.ReleaseExists && !plan.Draft:
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("%s YAYINLANMIŞ bir sürüm; kullanıcılar indirmiş ya da güncelleme almış olabilir. GitArc yayınlanmış sürümü silmez: gerekirse GitHub'da elle silin", version))
	case !plan.ReleaseExists && (plan.LocalTag || plan.RemoteTag) && !m.rollbackTagIsRecent(ctx, repoPath, version):
		plan.Blockers = append(plan.Blockers, fmt.Sprintf("%s taslağı olmayan eski bir etiket (en yeni sürüm değil, bu uygulama da az önce kesmedi); güvenlik için silinmez", version))
	}

	if len(plan.Blockers) == 0 {
		plan.Ready = true
		if plan.ScriptRunning {
			plan.Actions = append(plan.Actions, "çalışan release betiği durdurulur")
		}
		for _, r := range plan.Runs {
			plan.Actions = append(plan.Actions, fmt.Sprintf("GitHub Actions koşusu durdurulur: %s", firstNonEmptyStr(r.Workflow, r.ID)))
		}
		if plan.ReleaseExists {
			plan.Actions = append(plan.Actions, "GitHub taslak sürümü ve yüklenen dosyaları silinir")
		}
		if plan.RemoteTag {
			plan.Actions = append(plan.Actions, fmt.Sprintf("uzaktaki %s etiketi silinir", version))
		}
		if plan.LocalTag {
			plan.Actions = append(plan.Actions, fmt.Sprintf("yerel %s etiketi silinir", version))
		}
		plan.Fingerprint = rollbackFingerprint(plan)
	}
	return plan
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func (m *Manager) runningReleaseVersion() (string, bool) {
	key := m.releaseProgressKey()
	releaseProgMu.RLock()
	defer releaseProgMu.RUnlock()
	if p := releaseProgState[key]; p != nil && p.Running {
		return p.Version, true
	}
	return "", false
}

// rollbackTagIsRecent: etiket depodaki en yeni sürüm etiketi mi ya da bu uygulama az önce (bu oturumda) mı kesti?
func (m *Manager) rollbackTagIsRecent(ctx context.Context, repoPath, version string) bool {
	key := m.releaseProgressKey()
	releaseProgMu.RLock()
	p := releaseProgState[key]
	releaseProgMu.RUnlock()
	if p != nil && p.Version == version {
		return true
	}
	best := ""
	for _, t := range listReleaseTags(ctx, repoPath) {
		v, ok := parseSemverTag(t)
		if !ok {
			continue
		}
		if best == "" {
			best = v.raw
			continue
		}
		b, _ := parseSemverTag(best)
		if coreLess(b, v) || (!coreLess(v, b) && v.pre == "" && b.pre != "") {
			best = v.raw
		}
	}
	return best == version
}

type ghRunBrief struct {
	DatabaseID   int64  `json:"databaseId"`
	WorkflowName string `json:"workflowName"`
	Status       string `json:"status"`
	HeadBranch   string `json:"headBranch"`
}

// activeReleaseRuns: etikete bağlı, henüz bitmemiş koşular (headBranch etikettir).
func activeReleaseRuns(ctx context.Context, repoPath, remote, tag string) []model.ReleaseRunRef {
	out, _, err := runGH(ctx, repoPath, remote, "run", "list", "--limit", "40", "--json", "databaseId,workflowName,status,headBranch")
	if err != nil {
		return nil
	}
	var runs []ghRunBrief
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &runs) != nil {
		return nil
	}
	var refs []model.ReleaseRunRef
	for _, r := range runs {
		if r.HeadBranch == tag && strings.ToLower(r.Status) != "completed" {
			refs = append(refs, model.ReleaseRunRef{ID: fmt.Sprint(r.DatabaseID), Workflow: r.WorkflowName, Status: strings.ToUpper(r.Status)})
		}
	}
	return refs
}

// ReleaseRollback: planı uygular. confirm, ReleaseRollbackPlan'ın Fingerprint'i olmalıdır.
func (m *Manager) ReleaseRollback(version, confirm string) (model.ReleaseRollbackResult, error) {
	if m.IsTeamMode() {
		return model.ReleaseRollbackResult{}, fmt.Errorf("Team Server modunda release geri alma kapalıdır")
	}
	plan, err := m.ReleaseRollbackPlan(version)
	if err != nil {
		return model.ReleaseRollbackResult{}, err
	}
	if !plan.Ready {
		return model.ReleaseRollbackResult{}, fmt.Errorf("geri alınamaz: %s", strings.Join(plan.Blockers, "; "))
	}
	if strings.TrimSpace(confirm) == "" || strings.TrimSpace(confirm) != plan.Fingerprint {
		return model.ReleaseRollbackResult{}, fmt.Errorf("geri alma planı değişti veya onaylanmadı (etiket, taslak ya da süren koşular değişmiş olabilir); planı yeniden inceleyip onaylayın. Hiçbir şey değiştirilmedi")
	}
	live, ok := m.activeLiveRepo()
	if !ok {
		return model.ReleaseRollbackResult{}, fmt.Errorf("geri alma yalnızca canlı (GitHub) depoda çalışır")
	}
	ctx, cancel := context.WithTimeout(context.Background(), rollbackTimeout)
	defer cancel()
	res, err := m.applyRollbackLive(ctx, live.path, plan)
	if err != nil {
		m.recordLog("error", "Release Geri Alma", plan.Version, err.Error(), "")
		return res, err
	}
	m.recordLog("ok", "Release Geri Alma", plan.Version, res.Message, "")
	InvalidateGHCache(live.path)
	res.Snapshot, _ = m.Snapshot()
	return res, nil
}

func (m *Manager) applyRollbackLive(ctx context.Context, repoPath string, plan model.ReleaseRollbackPlan) (model.ReleaseRollbackResult, error) {
	res := model.ReleaseRollbackResult{Version: plan.Version, Done: []string{}}
	remote := pushRemoteFor(ctx, repoPath, "")
	if remote == "" {
		remote = "origin"
	}
	// 1) Çalışan betiği durdur (bağlam iptali süreci sonlandırır) ve bitmesini bekle.
	if v, was := m.cancelRunningRelease(); was && v == plan.Version {
		res.Done = append(res.Done, "release betiği durduruldu")
		if !m.waitReleaseIdle(15 * time.Second) {
			return res, fmt.Errorf("release betiği henüz durmadı; birkaç saniye sonra yeniden deneyin. Hiçbir şey silinmedi")
		}
	}
	// 2) Süren koşuları durdur ve GERÇEKTEN durana kadar bekle (yayına alma adımı taslağı yayımlayabilir).
	if err := stopReleaseRuns(ctx, repoPath, remote, plan.Version, plan.Runs, &res); err != nil {
		return res, err
	}
	// 3) Taslak sürümü sil: yalnızca HÂLÂ taslaksa (beklerken yayımlanmış olabilir; doğrulanamazsa FAIL-CLOSED).
	if plan.ReleaseExists {
		out, _, err := runGH(ctx, repoPath, remote, "release", "view", plan.Version, "--json", "isDraft")
		if err != nil {
			return res, fmt.Errorf("%s taslak durumu yeniden doğrulanamadı (%s); güvenlik için hiçbir şey silinmedi", plan.Version, firstLine(out))
		}
		var rv struct {
			IsDraft bool `json:"isDraft"`
		}
		if jsonErr := json.Unmarshal([]byte(strings.TrimSpace(out)), &rv); jsonErr != nil {
			return res, fmt.Errorf("%s taslak durumu çözümlenemedi; güvenlik için hiçbir şey silinmedi", plan.Version)
		}
		if !rv.IsDraft {
			return res, fmt.Errorf("%s bu arada YAYINLANMIŞ; GitArc yayınlanmış sürümü silmez. Taslak silinmedi; etiketlere de dokunulmadı", plan.Version)
		}
		if out, _, err := runGH(ctx, repoPath, remote, "release", "delete", plan.Version, "--yes"); err != nil {
			return res, fmt.Errorf("taslak sürüm silinemedi: %s", firstLine(out))
		}
		res.Done = append(res.Done, "taslak sürüm silindi")
	}
	// 4) Uzak etiket (force yok; ref silme).
	if plan.RemoteTag {
		if out, _, err := runCmd(ctx, repoPath, "git", "push", remote, ":refs/tags/"+plan.Version); err != nil {
			return res, fmt.Errorf("uzak etiket silinemedi: %s", firstLine(out))
		}
		res.Done = append(res.Done, "uzak etiket silindi")
	}
	// 5) Yerel etiket.
	if plan.LocalTag {
		if out, _, err := runCmd(ctx, repoPath, "git", "tag", "-d", plan.Version); err != nil {
			return res, fmt.Errorf("yerel etiket silinemedi: %s", firstLine(out))
		}
		res.Done = append(res.Done, "yerel etiket silindi")
	}
	res.OK = true
	res.Message = fmt.Sprintf("✓ %s geri alındı: %s", plan.Version, strings.Join(res.Done, ", "))
	return res, nil
}

// waitReleaseIdle: çalışan release bitene (iptal edilene) kadar bekler.
func (m *Manager) waitReleaseIdle(max time.Duration) bool {
	deadline := time.Now().Add(max)
	for time.Now().Before(deadline) {
		if _, running := m.runningReleaseVersion(); !running {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

func stopReleaseRuns(ctx context.Context, repoPath, remote, tag string, runs []model.ReleaseRunRef, res *model.ReleaseRollbackResult) error {
	if len(runs) == 0 {
		return nil
	}
	for _, r := range runs {
		_, _, _ = runGH(ctx, repoPath, remote, "run", "cancel", r.ID)
	}
	deadline := time.Now().Add(rollbackStopWait)
	for {
		left := activeReleaseRuns(ctx, repoPath, remote, tag)
		if len(left) == 0 {
			res.Done = append(res.Done, fmt.Sprintf("%d GitHub Actions koşusu durduruldu", len(runs)))
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%d koşu henüz durmadı; birkaç saniye sonra yeniden deneyin. Hiçbir şey silinmedi (yayına alma adımı taslağı yayımlayabilir)", len(left))
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("zaman aşımı; koşular henüz durmadı. Hiçbir şey silinmedi")
		case <-time.After(rollbackPollEvery):
		}
	}
}
