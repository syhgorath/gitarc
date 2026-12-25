package gitengine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitarc/internal/model"
)

func setupFastMergeRepo(t *testing.T) (*Manager, string, *ghStub) {
	t.Helper()
	oldPause := fastMergePause
	fastMergePause = 0
	t.Cleanup(func() { fastMergePause = oldPause })

	gh := newGHStub(t)
	dir, _ := newGitHubLikeRepo(t)
	mgr := switchLive(t, dir)
	InvalidateGHCache(dir)
	gh.set("api_protection_get", `{"message":"Branch not protected"}`, 1)
	gh.set("api_rules_branch", `[
		{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":false,"required_status_checks":[{"context":"go-test"},{"context":"lint"}]}}
	]`, 0)
	gh.set("api_repo_meta", `{"allow_merge_commit":true,"allow_squash_merge":true,"allow_rebase_merge":false}`, 0)
	gh.set("api_git_ref", `{"object":{"sha":"newmainsha123456"}}`, 0)
	gh.set("run_list", `[{"status":"in_progress","conclusion":"","headSha":"newmainsha123456","url":"https://github.com/acme/demo/actions/runs/999","workflowName":"CI"}]`, 0)
	gh.set("api_pr_merge", `{"sha":"mergedsha000","merged":true}`, 0)
	return mgr, dir, gh
}

func TestFastMergeAcceptance1_NonRequiredCancelledStillMerges(t *testing.T) {
	mgr, _, gh := setupFastMergeRepo(t)
	gh.set("pr_list_open", `[
		{
			"number": 10,
			"headRefName": "feat/a",
			"baseRefName": "main",
			"headRefOid": "sha10",
			"title": "feat: A",
			"url": "https://github.com/acme/demo/pull/10",
			"isDraft": false,
			"reviewDecision": "",
			"mergeable": "MERGEABLE",
			"statusCheckRollup": [
				{"name":"go-test","status":"COMPLETED","conclusion":"SUCCESS"},
				{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"},
				{"name":"macos-ci","status":"COMPLETED","conclusion":"CANCELLED","detailsUrl":"https://github.com/acme/demo/actions/runs/123"}
			]
		}
	]`, 0)

	plan, err := mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	if !plan.Runnable || plan.MergeableCount != 1 || plan.SkippedCount != 0 || plan.Fingerprint == "" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	it := plan.Items[0]
	if it.Decision != "mergeable" {
		t.Fatalf("expected mergeable, got %s (%s)", it.Decision, it.Reason)
	}
	if len(it.InfoChecks) != 1 || it.InfoChecks[0].Name != "macos-ci" || it.InfoChecks[0].Status != "CANCELLED" || it.InfoChecks[0].Required {
		t.Fatalf("expected macos-ci CANCELLED as non-required info check, got %+v", it.InfoChecks)
	}

	res, err := mgr.FastMergeRun(model.FastMergeOptions{}, plan.Fingerprint)
	if err != nil {
		t.Fatalf("run error: %v", err)
	}
	if len(res.Merged) != 1 || res.Merged[0].Number != 10 {
		t.Fatalf("expected PR #10 merged, got %+v", res.Merged)
	}
	if res.Warning != "Birleşmiş hâlin testi yapılmadı, main CI'ını izleyin." {
		t.Fatalf("unexpected warning: %q", res.Warning)
	}
	if res.MainHeadSHA != "newmainsha123456" {
		t.Fatalf("expected MainHeadSHA, got %q", res.MainHeadSHA)
	}
	if res.MainCIURL != "https://github.com/acme/demo/actions/runs/999" {
		t.Fatalf("expected MainCIURL, got %q", res.MainCIURL)
	}
	var body map[string]string
	if err := json.Unmarshal([]byte(gh.stdin("api_pr_merge_10")), &body); err != nil {
		t.Fatalf("merge stdin json: %v (%q)", err, gh.stdin("api_pr_merge_10"))
	}
	if body["sha"] != "sha10" || body["merge_method"] != "merge" {
		t.Fatalf("expected sha lock + merge method, got %+v", body)
	}
}

func TestFastMergeAcceptance2_RequiredCheckNotSuccessSkipped(t *testing.T) {
	mgr, _, gh := setupFastMergeRepo(t)
	gh.set("pr_list_open", `[
		{
			"number": 20, "headRefName": "feat/fail", "baseRefName": "main", "headRefOid": "sha20", "title": "fail",
			"mergeable": "MERGEABLE",
			"statusCheckRollup": [
				{"name":"go-test","status":"COMPLETED","conclusion":"FAILURE"},
				{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"}
			]
		},
		{
			"number": 21, "headRefName": "feat/pend", "baseRefName": "main", "headRefOid": "sha21", "title": "pend",
			"mergeable": "MERGEABLE",
			"statusCheckRollup": [
				{"name":"go-test","status":"IN_PROGRESS","conclusion":""},
				{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"}
			]
		},
		{
			"number": 22, "headRefName": "feat/miss", "baseRefName": "main", "headRefOid": "sha22", "title": "miss",
			"mergeable": "MERGEABLE",
			"statusCheckRollup": [
				{"name":"go-test","status":"COMPLETED","conclusion":"SUCCESS"}
			]
		}
	]`, 0)

	plan, err := mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	if plan.Runnable || plan.MergeableCount != 0 || plan.SkippedCount != 3 {
		t.Fatalf("expected 0 mergeable, 3 skipped; got %+v", plan)
	}
	want := []struct {
		num  int
		sub  string
		sub2 string
	}{
		{20, "go-test", "FAILURE"},
		{21, "go-test", "PENDING"},
		{22, "lint", "MISSING"},
	}
	for i, w := range want {
		it := plan.Items[i]
		if it.Number != w.num || it.Decision != "skipped" || !strings.Contains(it.Reason, w.sub) || !strings.Contains(it.Reason, w.sub2) {
			t.Fatalf("item %d mismatch: want #%d (%s/%s), got %+v", i, w.num, w.sub, w.sub2, it)
		}
	}
}

func TestFastMergeAcceptance3_ConflictingDraftUnknownReviewSkipped(t *testing.T) {
	mgr, _, gh := setupFastMergeRepo(t)
	green := `[{"name":"go-test","status":"COMPLETED","conclusion":"SUCCESS"},{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"}]`
	gh.set("pr_list_open", `[
		{"number":30,"headRefName":"feat/conf","baseRefName":"main","headRefOid":"s30","title":"conf","mergeable":"CONFLICTING","statusCheckRollup":`+green+`},
		{"number":31,"headRefName":"feat/draft","baseRefName":"main","headRefOid":"s31","title":"draft","isDraft":true,"mergeable":"MERGEABLE","statusCheckRollup":`+green+`},
		{"number":32,"headRefName":"feat/unk","baseRefName":"main","headRefOid":"s32","title":"unk","mergeable":"UNKNOWN","statusCheckRollup":`+green+`},
		{"number":33,"headRefName":"feat/rev","baseRefName":"main","headRefOid":"s33","title":"rev","reviewDecision":"CHANGES_REQUESTED","mergeable":"MERGEABLE","statusCheckRollup":`+green+`}
	]`, 0)

	plan, err := mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	if plan.MergeableCount != 0 || plan.SkippedCount != 4 {
		t.Fatalf("expected all 4 skipped, got %+v", plan)
	}
	for _, pair := range []struct {
		idx int
		sub string
	}{{0, "CONFLICTING"}, {1, "taslak"}, {2, "UNKNOWN"}, {3, "CHANGES_REQUESTED"}} {
		if !strings.Contains(plan.Items[pair.idx].Reason, pair.sub) {
			t.Fatalf("item %d reason should mention %q, got %q", pair.idx, pair.sub, plan.Items[pair.idx].Reason)
		}
	}
}

func TestFastMergeAcceptance4_StopsOnFirst409AndLeavesRemaining(t *testing.T) {
	mgr, _, gh := setupFastMergeRepo(t)
	green := `[{"name":"go-test","status":"COMPLETED","conclusion":"SUCCESS"},{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"}]`
	gh.set("pr_list_open", `[
		{"number":10,"headRefName":"feat/10","baseRefName":"main","headRefOid":"s10","title":"10","mergeable":"MERGEABLE","statusCheckRollup":`+green+`},
		{"number":11,"headRefName":"feat/11","baseRefName":"main","headRefOid":"s11","title":"11","mergeable":"MERGEABLE","statusCheckRollup":`+green+`},
		{"number":12,"headRefName":"feat/12","baseRefName":"main","headRefOid":"s12","title":"12","mergeable":"MERGEABLE","statusCheckRollup":`+green+`}
	]`, 0)
	gh.set("api_pr_merge_10", `{"sha":"m10","merged":true}`, 0)
	gh.set("api_pr_merge_11", `{"message":"HTTP 409: Head branch was modified"}`, 1)
	gh.set("api_pr_merge_12", `{"sha":"m12","merged":true}`, 0)

	plan, err := mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	res, err := mgr.FastMergeRun(model.FastMergeOptions{}, plan.Fingerprint)
	if err != nil {
		t.Fatalf("run should return report on mid-run 409, got err: %v", err)
	}
	if !res.StoppedEarly || !strings.Contains(res.StopReason, "409") {
		t.Fatalf("expected StoppedEarly with 409, got %+v", res)
	}
	if len(res.Merged) != 1 || res.Merged[0].Number != 10 {
		t.Fatalf("expected only PR #10 merged, got %+v", res.Merged)
	}
	if len(res.Remaining) != 1 || res.Remaining[0] != 12 {
		t.Fatalf("expected remaining=[12], got %+v", res.Remaining)
	}
	if gh.called("pulls/12/merge") {
		t.Fatalf("must NOT touch PR #12 after #11 failed, calls=%v", gh.calls())
	}
}

func TestFastMergeAcceptance5_FingerprintDriftRejected(t *testing.T) {
	mgr, _, gh := setupFastMergeRepo(t)
	green := `[{"name":"go-test","status":"COMPLETED","conclusion":"SUCCESS"},{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"}]`
	gh.set("pr_list_open", `[{"number":10,"headRefName":"feat/10","baseRefName":"main","headRefOid":"sha_v1","title":"10","mergeable":"MERGEABLE","statusCheckRollup":`+green+`}]`, 0)

	plan, err := mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	// Yanlış parmak izi.
	if _, err := mgr.FastMergeRun(model.FastMergeOptions{}, "deadbeef00000000"); err == nil || !strings.Contains(err.Error(), "parmak izi") {
		t.Fatalf("expected fingerprint mismatch error, got %v", err)
	}
	// Plan ile run arasında head SHA değişirse.
	gh.set("pr_list_open", `[{"number":10,"headRefName":"feat/10","baseRefName":"main","headRefOid":"sha_v2","title":"10","mergeable":"MERGEABLE","statusCheckRollup":`+green+`}]`, 0)
	if _, err := mgr.FastMergeRun(model.FastMergeOptions{}, plan.Fingerprint); err == nil || !strings.Contains(err.Error(), "parmak izi") {
		t.Fatalf("expected drift rejection after SHA change, got %v", err)
	}
	if gh.called("pulls/10/merge") {
		t.Fatalf("no merge call must happen on fingerprint mismatch, calls=%v", gh.calls())
	}
}

func TestFastMergeAcceptance7_ZeroUpdateAndNoCIWaitCallsAndSquashMethod(t *testing.T) {
	mgr, _, gh := setupFastMergeRepo(t)
	gh.set("api_repo_meta", `{"allow_merge_commit":false,"allow_squash_merge":true,"allow_rebase_merge":false}`, 0)
	green := `[{"name":"go-test","status":"COMPLETED","conclusion":"SUCCESS"},{"name":"lint","status":"COMPLETED","conclusion":"SUCCESS"}]`
	gh.set("pr_list_open", `[
		{"number":1,"headRefName":"feat/1","baseRefName":"main","headRefOid":"s1","title":"1","mergeable":"MERGEABLE","statusCheckRollup":`+green+`},
		{"number":2,"headRefName":"feat/2","baseRefName":"main","headRefOid":"s2","title":"2","mergeable":"MERGEABLE","statusCheckRollup":`+green+`}
	]`, 0)

	plan, err := mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	if plan.MergeMethod != "squash" {
		t.Fatalf("expected squash from repo settings, got %q", plan.MergeMethod)
	}
	res, err := mgr.FastMergeRun(model.FastMergeOptions{}, plan.Fingerprint)
	if err != nil {
		t.Fatalf("run error: %v", err)
	}
	if len(res.Merged) != 2 {
		t.Fatalf("expected 2 merged, got %+v", res.Merged)
	}
	for _, c := range gh.calls() {
		if strings.Contains(c, "update-branch") || strings.HasPrefix(c, "pr view") || strings.HasPrefix(c, "pr merge") {
			t.Fatalf("forbidden update/merge/view call found: %q", c)
		}
	}
	if gh.called("git/refs/heads/") {
		t.Fatalf("deleteBranch=false must never delete remote ref, calls=%v", gh.calls())
	}
	var body1 map[string]string
	_ = json.Unmarshal([]byte(gh.stdin("api_pr_merge_1")), &body1)
	if body1["merge_method"] != "squash" || body1["sha"] != "s1" {
		t.Fatalf("expected squash + sha=s1, got %+v", body1)
	}
}

func TestFastMergeFailClosedRulesAndStrictWarningAndRemoteDelete(t *testing.T) {
	// 1. Ruleset + protection okunamadı → fail-closed.
	mgr, _, gh := setupFastMergeRepo(t)
	gh.set("api_rules_branch", "HTTP 403", 1)
	gh.set("api_protection_get", "HTTP 404", 1)
	plan, err := mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	if plan.Runnable || plan.RulesKnown || len(plan.Blockers) == 0 || plan.Fingerprint != "" {
		t.Fatalf("unreadable rules must fail closed, got %+v", plan)
	}

	// 2. Ruleset okundu ama 0 zorunlu kontrol → fail-closed.
	_ = os.Remove(filepath.Join(gh.dir, "api_rules_branch.exit"))
	gh.set("api_rules_branch", `[{"type":"deletion"}]`, 0)
	plan, err = mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	if plan.Runnable || !plan.RulesKnown || len(plan.Blockers) == 0 || plan.Fingerprint != "" {
		t.Fatalf("zero required checks must fail closed, got %+v", plan)
	}

	// 3. Klasik branch protection (strict: true, checks[].context) → strict uyarısı + remote-only silme.
	_ = os.Remove(filepath.Join(gh.dir, "api_protection_get.exit"))
	gh.set("api_protection_get", `{"required_status_checks":{"strict":true,"contexts":[],"checks":[{"context":"ci/build"}]}}`, 0)
	gh.set("pr_list_open", `[
		{"number":40,"headRefName":"feat/del","baseRefName":"main","headRefOid":"s40","title":"40","mergeable":"MERGEABLE","statusCheckRollup":[{"name":"ci/build","status":"COMPLETED","conclusion":"SUCCESS"}]},
		{"number":41,"headRefName":"beta","baseRefName":"main","headRefOid":"s41","title":"41","mergeable":"MERGEABLE","statusCheckRollup":[{"name":"ci/build","status":"COMPLETED","conclusion":"SUCCESS"}]}
	]`, 0)
	plan, err = mgr.FastMergePlan(model.FastMergeOptions{})
	if err != nil {
		t.Fatalf("plan error: %v", err)
	}
	if !plan.StrictUpToDate {
		t.Fatalf("expected StrictUpToDate=true from classic protection, got %+v", plan)
	}
	hasStrictWarn := false
	for _, w := range plan.Warnings {
		if strings.Contains(w, "strict") {
			hasStrictWarn = true
		}
	}
	if !hasStrictWarn {
		t.Fatalf("expected strict warning for >1 mergeable PRs, warnings=%v", plan.Warnings)
	}

	res, err := mgr.FastMergeRun(model.FastMergeOptions{DeleteBranch: true}, plan.Fingerprint)
	if err != nil {
		t.Fatalf("run error: %v", err)
	}
	if !gh.called("-X DELETE", "git/refs/heads/feat/del") {
		t.Fatalf("expected remote delete for feat/del, calls=%v", gh.calls())
	}
	if gh.called("-X DELETE", "git/refs/heads/beta") {
		t.Fatalf("long-lived branch beta must NOT be deleted, calls=%v", gh.calls())
	}
	if !res.Merged[0].RemoteDeleted || res.Merged[1].RemoteDeleted {
		t.Fatalf("unexpected RemoteDeleted flags: %+v", res.Merged)
	}
}
