package mcp

import (
	"strings"
	"testing"

	"gitarc/internal/gitengine"
)

func TestFastMergeToolsAreListedWithProperDescriptions(t *testing.T) {
	seen := map[string]string{}
	for _, d := range listTools() {
		seen[d.Name] = d.Description
	}
	if d, ok := seen["gitarc_fast_merge_plan"]; !ok || !strings.Contains(d, "SALT OKUNUR") {
		t.Fatalf("gitarc_fast_merge_plan listede ve SALT OKUNUR olmalı: %q", d)
	}
	if d, ok := seen["gitarc_fast_merge_run"]; !ok || !strings.Contains(d, "VARSAYILAN OLARAK KAPALIDIR") || !strings.Contains(d, envAllowFastMerge) {
		t.Fatalf("gitarc_fast_merge_run varsayılan kapalı olmalı: %q", d)
	}
}

func TestFastMergeAcceptance6_EnvGateClosedRefusesRun(t *testing.T) {
	t.Setenv(envAllowFastMerge, "")
	mgr := gitengine.NewManager("sim")
	_, res := callTyped(t, mgr, "gitarc_fast_merge_run", map[string]any{"confirm": "abc123"})
	if !res.IsError || !strings.Contains(res.Content[0].Text, envAllowFastMerge) {
		t.Fatalf("env kapısı kapalıyken reddedilmeli ve %s adını söylemeli: %+v", envAllowFastMerge, res)
	}

	caps, cres := callTyped(t, mgr, "gitarc_capabilities", map[string]any{})
	if cres.IsError {
		t.Fatalf("capabilities error: %s", cres.Content[0].Text)
	}
	gates := caps["writeGates"].(map[string]any)
	if gates["fastMergeRun"] != false {
		t.Fatalf("writeGates.fastMergeRun false olmalı: %+v", gates)
	}

	t.Setenv(envAllowFastMerge, "1")
	caps2, _ := callTyped(t, mgr, "gitarc_capabilities", map[string]any{})
	if caps2["writeGates"].(map[string]any)["fastMergeRun"] != true {
		t.Fatalf("writeGates.fastMergeRun true olmalı: %+v", caps2["writeGates"])
	}
	// confirm olmadan yine reddedilir.
	if _, res := callTyped(t, mgr, "gitarc_fast_merge_run", map[string]any{}); !res.IsError {
		t.Fatal("confirm olmadan run reddedilmeli")
	}
}

func TestFastMergeToolsNeverRunWithoutProject(t *testing.T) {
	t.Setenv(envAllowFastMerge, "1")
	none := noProjectManager(t)
	if _, res := callTyped(t, none, "gitarc_fast_merge_plan", map[string]any{}); !res.IsError {
		t.Fatal("proje yokken plan hata vermeli")
	}
	if _, res := callTyped(t, none, "gitarc_fast_merge_run", map[string]any{"confirm": "x"}); !res.IsError {
		t.Fatal("proje yokken run hata vermeli")
	}
}

func TestFastMergePlanIsReadOnlyInSim(t *testing.T) {
	t.Setenv(envAllowFastMerge, "")
	mgr := gitengine.NewManager("sim")
	out, res := callTyped(t, mgr, "gitarc_fast_merge_plan", map[string]any{})
	if res.IsError {
		t.Fatalf("plan izin gerektirmemeli: %s", res.Content[0].Text)
	}
	if out["applyEnabled"] != false || !strings.Contains(out["next"].(string), "blockers") {
		t.Fatalf("engelli planda applyEnabled false ve next blockers demeli: %+v", out)
	}
	plan := out["plan"].(map[string]any)
	if plan["mode"] != "simulation" || plan["runnable"] != false || plan["rulesKnown"] != false {
		t.Fatalf("korumasız sim deposunda fail-closed olmalı: %+v", plan)
	}
}
