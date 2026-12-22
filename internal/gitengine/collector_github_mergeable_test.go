package gitengine

import (
	"context"
	"testing"
)

// PR'ın GitHub'daki birleştirilebilirlik durumu (CONFLICTING...) anlık görüntüye taşınır; boşsa boş kalır (uydurma yok).
func TestOpenPRsCarryGitHubMergeableState(t *testing.T) {
	stub := newGHStub(t)
	dir, _ := newGitHubLikeRepo(t)
	stub.set("pr_list_open", `[
 {"number":1,"headRefName":"feat/a","baseRefName":"main","title":"a","body":"","author":{"login":"u"},"reviewDecision":"","statusCheckRollup":[],"url":"https://github.com/acme/demo/pull/1","mergeable":"CONFLICTING"},
 {"number":2,"headRefName":"feat/b","baseRefName":"main","title":"b","body":"","author":{"login":"u"},"reviewDecision":"","statusCheckRollup":[],"url":"https://github.com/acme/demo/pull/2","mergeable":"mergeable"},
 {"number":3,"headRefName":"feat/c","baseRefName":"main","title":"c","body":"","author":{"login":"u"},"reviewDecision":"","statusCheckRollup":[],"url":"https://github.com/acme/demo/pull/3"}]`, 0)
	res, err := fetchGHPRs(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if res["feat/a"].Mergeable != "CONFLICTING" || res["feat/b"].Mergeable != "MERGEABLE" || res["feat/c"].Mergeable != "" {
		t.Fatalf("mergeable taşınmalı (büyük harf, boşsa boş): %+v", res)
	}
	if !stub.called("--json", "mergeable") {
		t.Fatalf("gh pr list mergeable alanını istemeli: %v", stub.calls())
	}
}
