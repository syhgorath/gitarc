package gitengine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChannelSuffixAndBumps(t *testing.T) {
	if got := channelSuffix("Feature/Staging_2"); got != "feature-staging-2" {
		t.Fatalf("channelSuffix = %q", got)
	}
	tags := []string{"v0.10.16", "v0.10.17", "v0.10.17-beta.1", "v0.10.18-beta.1", "v0.10.18-beta.2", "v0.10.18-staging.1"}
	if got := latestStableTag(tags); got != "v0.10.17" {
		t.Fatalf("latestStableTag = %q (ön-sürüm sayılmamalı)", got)
	}
	// Kararlı kanal: ön-sürüm etiketleri sürüm numarasını ilerletmez.
	p, mi, ma := channelBumps(tags, "", true)
	if p != "v0.10.18" || mi != "v0.11.0" || ma != "v1.0.0" {
		t.Fatalf("stable bumps = %s %s %s", p, mi, ma)
	}
	// beta: v0.10.18-beta.2 var → bir sonraki .3; staging bağımsız sayar.
	p, mi, ma = channelBumps(tags, "beta", false)
	if p != "v0.10.18-beta.3" || mi != "v0.11.0-beta.1" || ma != "v1.0.0-beta.1" {
		t.Fatalf("beta bumps = %s %s %s", p, mi, ma)
	}
	p, _, _ = channelBumps(tags, "staging", false)
	if p != "v0.10.18-staging.2" {
		t.Fatalf("staging patch = %s", p)
	}
	// Kanalın zaten daha yüksek bir sürüme ön-sürümü varsa öneri onun altına düşmez.
	p, _, _ = channelBumps(append([]string{"v0.11.0-beta.4"}, tags...), "beta", false)
	if p != "v0.11.0-beta.5" {
		t.Fatalf("yüksek taban korunmalı, got %s", p)
	}
	// Etiket yoksa ilk sürüm.
	p, _, _ = channelBumps(nil, "beta", false)
	if p != "v0.1.0-beta.1" {
		t.Fatalf("boş depo beta = %s", p)
	}
}

// newChannelRepo: main (v0.1.0 etiketli) + uzakta pushlanmış beta (1 ek commit ve betik).
// Çalışma klasörü main'de ve KİRLİ bırakılır; kanal sürümü buna takılmamalı.
func newChannelRepo(t *testing.T) (dir string, run func(args ...string), betaTip string) {
	t.Helper()
	dir, run = newGitHubLikeRepo(t)
	run("tag", "-a", "v0.1.0", "-m", "v0.1.0")
	run("push", "origin", "main", "--tags")
	run("checkout", "-b", "beta")
	script := "#!/bin/sh\n" +
		"echo \"::step::kanal $GITARC_RELEASE_CHANNEL\"\n" +
		"echo \"PWD=$(pwd -P)\"\n" +
		"echo \"HEAD=$(git rev-parse HEAD)\"\n" +
		"echo \"ENV=$GITARC_RELEASE_VERSION|$GITARC_RELEASE_PRERELEASE|$GITARC_RELEASE_CHANNEL\"\n" +
		"git tag -a \"$GITARC_RELEASE_VERSION\" -m \"release $GITARC_RELEASE_VERSION\"\n"
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scripts", "rel.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-m", "feat: beta betiği")
	run("push", "-u", "origin", "beta")
	betaTip = strings.TrimSpace(mustGit(t, dir, "rev-parse", "beta"))
	run("checkout", "main")
	// Kirli çalışma klasörü + yalnızca çalışma klasöründe duran yapılandırma.
	if err := os.WriteFile(filepath.Join(dir, ".gitarc.json"), []byte(`{"release":{"mode":"run_script","script":"./scripts/rel.sh"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kirli.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, run, betaTip
}

func TestReleaseChannelPlanIgnoresCurrentBranchAndDirtyTree(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, _, betaTip := newChannelRepo(t)
	mgr := switchLive(t, dir)

	plan, err := mgr.ReleasePlanChannel("", "tag_release", "beta")
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !plan.Ready || len(plan.Blockers) > 0 {
		t.Fatalf("kirli klasör/yanlış dal kanal sürümünü engellememeli: %+v", plan.Blockers)
	}
	if plan.Version != "v0.1.1-beta.1" || plan.Channel != "beta" || !plan.Prerelease || plan.TipSHA != betaTip {
		t.Fatalf("beklenmeyen plan: ver=%s ch=%s pre=%v tip=%s (want %s)", plan.Version, plan.Channel, plan.Prerelease, plan.TipSHA, betaTip)
	}
	if plan.StableChannel != "main" || len(plan.Channels) != 2 || plan.Channels[0].Name != "main" || !plan.Channels[0].Stable || plan.Channels[1].Name != "beta" {
		t.Fatalf("kanal listesi (kararlı ilk) yanlış: stable=%q %+v", plan.StableChannel, plan.Channels)
	}
	if plan.LatestTag != "v0.1.0" {
		t.Fatalf("latestTag = %q", plan.LatestTag)
	}

	stable, err := mgr.ReleasePlanChannel("", "tag_release", "main")
	if err != nil || stable.Version != "v0.1.1" || stable.Prerelease {
		t.Fatalf("kararlı kanal düz sürüm vermeli: %+v %v", stable, err)
	}
	if stable.Fingerprint == plan.Fingerprint {
		t.Fatal("farklı kanalların parmak izi aynı olmamalı")
	}
	// Eski davranış (kanal boş) kirli klasörde hâlâ engeller.
	legacy, _ := mgr.ReleasePlan("", "tag_release")
	if legacy.Ready {
		t.Fatalf("kanalsız (eski) plan kirli klasörde hazır olmamalı: %+v", legacy)
	}
	if _, err := mgr.ReleasePlanChannel("", "tag_release", "yok"); err == nil {
		t.Fatal("bilinmeyen kanal hata vermeli")
	}
}

func TestReleaseChannelGuards(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, _, _ := newChannelRepo(t)
	mgr := switchLive(t, dir)

	// Ön-sürüm kanalında kararlı sürüm kesilemez.
	p, _ := mgr.ReleasePlanChannel("v0.2.0", "tag_release", "beta")
	if p.Ready || !strings.Contains(strings.Join(p.Blockers, " "), "ön-sürüm kanalıdır") {
		t.Fatalf("beta'da kararlı sürüm engellenmeli: %+v", p.Blockers)
	}
	// Release PR yalnızca kararlı kanal.
	p, _ = mgr.ReleasePlanChannel("", "release_pr", "beta")
	if p.Ready || !strings.Contains(strings.Join(p.Blockers, " "), "yalnızca kararlı kanal") {
		t.Fatalf("beta'da release_pr engellenmeli: %+v", p.Blockers)
	}
}

func TestReleaseChannelTagGoesToChannelTipAndIsPrerelease(t *testing.T) {
	isoHome(t)
	gh := newGHStub(t)
	dir, run, betaTip := newChannelRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte("# C\n\n## [Yayımlanmamış]\n\n- madde\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := switchLive(t, dir)
	mainTip := strings.TrimSpace(mustGit(t, dir, "rev-parse", "HEAD"))

	plan, err := mgr.ReleasePlanChannel("", "tag_release", "beta")
	if err != nil || !plan.Ready {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	res, err := mgr.ApplyReleaseChannel("", "tag_release", "", plan.Fingerprint, "beta", nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if !res.OK || res.Tag != "v0.1.1-beta.1" {
		t.Fatalf("sonuç: %+v", res)
	}
	tagCommit := strings.TrimSpace(mustGit(t, dir, "rev-list", "-n1", "v0.1.1-beta.1"))
	if tagCommit != betaTip || tagCommit == mainTip {
		t.Fatalf("etiket beta ucuna konmalı (HEAD main'de): tag=%s beta=%s main=%s", tagCommit, betaTip, mainTip)
	}
	if remoteTags := mustGit(t, dir, "ls-remote", "--tags", "origin", "v0.1.1-beta.1"); !strings.Contains(remoteTags, "v0.1.1-beta.1") {
		t.Fatalf("etiket uzağa pushlanmalı: %q", remoteTags)
	}
	if cur := strings.TrimSpace(mustGit(t, dir, "branch", "--show-current")); cur != "main" {
		t.Fatalf("bulunulan dal değişmemeli, got %q", cur)
	}
	if !gh.called("release", "create", "v0.1.1-beta.1", "--prerelease", "--latest=false") {
		t.Fatalf("GitHub release ön-sürüm olarak açılmalı; çağrılar: %v", gh.calls())
	}
	if out := mustGit(t, dir, "branch", "--list", "chore/changelog-*"); strings.TrimSpace(out) != "" {
		t.Fatalf("ön-sürüm CHANGELOG'u arşivlememeli: %q", out)
	}
	_ = run

	// İkinci beta: sayaç .2 olur.
	p2, _ := mgr.ReleasePlanChannel("", "tag_release", "beta")
	if p2.Version != "v0.1.1-beta.2" {
		t.Fatalf("ikinci beta .2 olmalı, got %s", p2.Version)
	}
}

func TestReleaseChannelApplyRejectsMovedTip(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, run, _ := newChannelRepo(t)
	mgr := switchLive(t, dir)
	plan, err := mgr.ReleasePlanChannel("", "tag_release", "beta")
	if err != nil || !plan.Ready {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	// Plan onaylandıktan sonra başka biri beta'ya commit atıyor (ayrı klon yerine aynı depodan itiyoruz).
	run("checkout", "beta")
	if err := os.WriteFile(filepath.Join(dir, "yeni.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "yeni.txt")
	run("commit", "-m", "feat: beta ilerledi")
	run("push", "origin", "beta")
	run("checkout", "main")
	if _, err := mgr.ApplyReleaseChannel("", "tag_release", "", plan.Fingerprint, "beta", nil); err == nil {
		t.Fatal("kanal ucu değişince eski plan parmak iziyle uygulama reddedilmeli")
	}
	if out := mustGit(t, dir, "tag", "-l", "v0.1.1-beta.1"); strings.TrimSpace(out) != "" {
		t.Fatalf("reddedilen uygulama etiket bırakmamalı: %q", out)
	}
}

func TestReleaseChannelScriptRunsInIsolatedWorktreeAtTip(t *testing.T) {
	isoHome(t)
	gh := newGHStub(t)
	dir, _, betaTip := newChannelRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte("# C\n\n## [Yayımlanmamış]\n\n- madde\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := switchLive(t, dir)

	plan, err := mgr.ReleasePlanChannel("", "run_script", "beta")
	if err != nil || !plan.Ready {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	res, err := mgr.ApplyReleaseChannel("", "run_script", "", plan.Fingerprint, "beta", nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if !strings.Contains(res.Output, "gitarc-release-channel") {
		t.Fatalf("betik kullanıcının klasöründe değil izole klasörde koşmalı:\n%s", res.Output)
	}
	if !strings.Contains(res.Output, "HEAD="+betaTip) {
		t.Fatalf("betik beta ucunda koşmalı (HEAD=%s):\n%s", betaTip, res.Output)
	}
	if !strings.Contains(res.Output, "ENV=v0.1.1-beta.1|true|beta") {
		t.Fatalf("kanal ortam değişkenleri iletilmeli:\n%s", res.Output)
	}
	if got := strings.TrimSpace(mustGit(t, dir, "rev-list", "-n1", "v0.1.1-beta.1")); got != betaTip {
		t.Fatalf("betiğin attığı etiket beta ucunda olmalı, got %s", got)
	}
	// İzole klasör temizlenmiş olmalı ve kullanıcının klasörü bozulmamalı.
	if out := mustGit(t, dir, "worktree", "list"); strings.Contains(out, "gitarc-release-channel") {
		t.Fatalf("izole klasör temizlenmeli:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "kirli.txt")); err != nil {
		t.Fatal("kullanıcının kirli dosyası yerinde kalmalı")
	}
	if gh.called("pr", "create") {
		t.Fatalf("ön-sürüm için CHANGELOG arşiv PR'ı açılmamalı; çağrılar: %v", gh.calls())
	}
}

func TestReleaseChannelScriptMissingAtTipBlocks(t *testing.T) {
	isoHome(t)
	newGHStub(t)
	dir, _, _ := newChannelRepo(t)
	mgr := switchLive(t, dir)
	// Betik yalnızca beta'da var; kararlı kanalda (main ucu) yok → engel.
	p, err := mgr.ReleasePlanChannel("", "run_script", "main")
	if err != nil {
		t.Fatal(err)
	}
	if p.Ready || !strings.Contains(strings.Join(p.Blockers, " "), "kanalının ucunda yok") {
		t.Fatalf("betik kanal ucunda yoksa engel olmalı: %+v", p.Blockers)
	}
}
