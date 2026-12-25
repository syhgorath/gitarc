package gitengine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDashboardOverviewNoProjectAndSim(t *testing.T) {
	isoHome(t)
	chdir(t, t.TempDir())
	// Proje yokken asla demo veriye düşmez.
	t.Setenv("GITARC_MODE", "")
	empty := NewManager(filepath.Join(t.TempDir(), "yok"))
	ov, err := empty.DashboardOverview()
	if err != nil {
		t.Fatalf("no-project overview error: %v", err)
	}
	if len(ov.Repos) != 0 || ov.Summary.TotalRepos != 0 {
		t.Fatalf("expected empty dashboard without project, got %+v", ov)
	}

	// Simülasyon modunda dolu bir kart ve operasyon özeti döner.
	sim := NewManager("sim")
	ovSim, err := sim.DashboardOverview()
	if err != nil {
		t.Fatalf("sim overview error: %v", err)
	}
	if len(ovSim.Repos) != 1 || ovSim.Repos[0].Mode != "simulation" || !ovSim.Repos[0].GitHubLoaded {
		t.Fatalf("unexpected sim dashboard: %+v", ovSim)
	}
	if ovSim.Summary.TotalOpenPRs == 0 {
		t.Fatalf("expected sim open PRs in summary, got %+v", ovSim.Summary)
	}
}

func TestDashboardOverviewMultiRepoHonestCacheAndRefreshWithoutSwitching(t *testing.T) {
	isoHome(t)
	chdir(t, t.TempDir())
	gh := newGHStub(t)
	dirA, _ := newGitHubLikeRepo(t)
	dirB, _ := newGitHubLikeRepo(t)
	// dirB'de kirli dosya bırak.
	if err := os.WriteFile(filepath.Join(dirB, "dirty.txt"), []byte("uncommitted"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(dirA)
	if _, err := mgr.AddProject(dirB, "Repo B"); err != nil {
		t.Fatal(err)
	}
	activeBefore := mgr.ActiveRepoID()

	// Başlangıçta dirA için GitHub verisi henüz yenilenmemiş olabilir -> temiz/kirli yerel bilgiler doğru görünür.
	ov, err := mgr.DashboardOverview()
	if err != nil {
		t.Fatalf("overview error: %v", err)
	}
	if len(ov.Repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(ov.Repos))
	}
	if ov.Summary.TotalRepos != 2 || ov.Summary.DirtyRepos != 1 || ov.Summary.TotalDirtyFiles != 1 {
		t.Fatalf("unexpected summary: %+v", ov.Summary)
	}

	var idA string
	for _, r := range ov.Repos {
		if sameRepoPath(r.Path, dirA) {
			idA = r.ID
		}
	}
	if idA == "" {
		t.Fatal("could not find dirA repo id")
	}

	// dirA'nın GitHub verisini aktif projeyi (dirB) DEĞİŞTİRMEDEN tazele.
	gh.set("pr_list_open", `[
		{"number":99,"headRefName":"feat/dash","baseRefName":"main","title":"Dashboard PR","url":"https://github.com/acme/demo/pull/99","author":{"login":"z"},"reviewDecision":"APPROVED","mergeable":"MERGEABLE",
		 "statusCheckRollup":[{"name":"go-test","status":"COMPLETED","conclusion":"SUCCESS"}]}
	]`, 0)
	ov2, err := mgr.RefreshDashboardRepo(idA)
	if err != nil {
		t.Fatalf("refresh error: %v", err)
	}
	if mgr.ActiveRepoID() != activeBefore {
		t.Fatalf("RefreshDashboardRepo must not change active repo: got %q want %q", mgr.ActiveRepoID(), activeBefore)
	}
	foundA := false
	for _, r := range ov2.Repos {
		if r.ID == idA {
			foundA = true
			if !r.GitHubLoaded || r.OpenPRCount != 1 || r.ReadyPRCount != 1 {
				t.Fatalf("expected refreshed PR on dirA, got %+v", r)
			}
		}
	}
	if !foundA {
		t.Fatal("dirA missing after refresh")
	}
}
