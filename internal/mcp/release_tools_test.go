package mcp

import (
	"strings"
	"testing"

	"gitarc/internal/gitengine"
)

func TestReleaseToolsAreListed(t *testing.T) {
	names := map[string]bool{}
	for _, d := range listTools() {
		names[d.Name] = true
	}
	for _, want := range []string{"gitarc_release_plan", "gitarc_release_apply"} {
		if !names[want] {
			t.Fatalf("%s listede yok", want)
		}
	}
}

func TestReleasePlanIsReadOnlyAndGivesFingerprint(t *testing.T) {
	t.Setenv(envAllowRelease, "")
	mgr := gitengine.NewManager("sim")
	out, res := callTyped(t, mgr, "gitarc_release_plan", map[string]any{"action": "tag_release"})
	if res.IsError {
		t.Fatalf("plan: %s", res.Content[0].Text)
	}
	plan := out["plan"].(map[string]any)
	if plan["ready"] != true || plan["fingerprint"] == "" || plan["version"] == "" {
		t.Fatalf("plan eksik: %+v", plan)
	}
	if out["applyEnabled"] != false || !strings.Contains(out["next"].(string), envAllowRelease) {
		t.Fatalf("kapalıyken sonraki adım izin değişkenini söylemeli: %+v", out)
	}
	// Plan salt okunur: aynı girdiyle tekrar çağrılınca aynı parmak izi (durum değişmedi).
	again, _ := callTyped(t, mgr, "gitarc_release_plan", map[string]any{"action": "tag_release"})
	if again["plan"].(map[string]any)["fingerprint"] != plan["fingerprint"] {
		t.Fatal("plan durumu değiştirmemeli: parmak izi aynı kalmalı")
	}
}

func TestReleasePlanUnknownChannelIsError(t *testing.T) {
	mgr := gitengine.NewManager("sim")
	_, res := callTyped(t, mgr, "gitarc_release_plan", map[string]any{"channel": "yok-boyle-kanal"})
	if !res.IsError || !strings.Contains(res.Content[0].Text, "bilinmeyen release kanalı") {
		t.Fatalf("bilinmeyen kanal hata vermeli: %+v", res)
	}
}

func TestReleaseApplyIsOffByDefault(t *testing.T) {
	t.Setenv(envAllowRelease, "")
	mgr := gitengine.NewManager("sim")
	pl, _ := callTyped(t, mgr, "gitarc_release_plan", map[string]any{"action": "tag_release"})
	fp := pl["plan"].(map[string]any)["fingerprint"].(string)
	_, res := callTyped(t, mgr, "gitarc_release_apply", map[string]any{"action": "tag_release", "confirm": fp})
	if !res.IsError || !strings.Contains(res.Content[0].Text, envAllowRelease) {
		t.Fatalf("izinsiz yayın reddedilmeli ve nedenini söylemeli: %+v", res)
	}
}

func TestReleaseApplyWithPermissionNeedsMatchingFingerprint(t *testing.T) {
	t.Setenv(envAllowRelease, "1")
	mgr := gitengine.NewManager("sim")

	if _, res := callTyped(t, mgr, "gitarc_release_apply", map[string]any{"action": "tag_release"}); !res.IsError {
		t.Fatal("confirm olmadan uygulama reddedilmeli")
	}
	if _, res := callTyped(t, mgr, "gitarc_release_apply", map[string]any{"action": "tag_release", "confirm": "yanlis"}); !res.IsError {
		t.Fatal("yanlış parmak izi reddedilmeli")
	}
	pl, _ := callTyped(t, mgr, "gitarc_release_plan", map[string]any{"action": "tag_release"})
	if pl["applyEnabled"] != true {
		t.Fatalf("izin açıkken applyEnabled true olmalı: %+v", pl)
	}
	fp := pl["plan"].(map[string]any)["fingerprint"].(string)
	out, res := callTyped(t, mgr, "gitarc_release_apply", map[string]any{"action": "tag_release", "confirm": fp})
	if res.IsError {
		t.Fatalf("doğru parmak izi ile uygulanmalı: %s", res.Content[0].Text)
	}
	if out["applied"] != true || out["version"] == "" {
		t.Fatalf("sonuç eksik: %+v", out)
	}
	if _, has := out["snapshot"]; has {
		t.Fatal("sonuç dev bir snapshot taşımamalı")
	}
}

func TestReleaseWriteGateIsReportedInCapabilities(t *testing.T) {
	t.Setenv(envAllowRelease, "")
	mgr := gitengine.NewManager("sim")
	out, res := callTyped(t, mgr, "gitarc_capabilities", nil)
	if res.IsError {
		t.Fatalf("capabilities: %s", res.Content[0].Text)
	}
	gates, _ := out["writeGates"].(map[string]any)
	if v, ok := gates["releaseApply"]; !ok || v != false {
		t.Fatalf("writeGates.releaseApply false olarak raporlanmalı: %+v", gates)
	}
}

func TestTruncateOutputKeepsTail(t *testing.T) {
	if got := truncateOutput("kısa", 10); got != "kısa" {
		t.Fatalf("kısa çıktı değişmemeli: %q", got)
	}
	long := strings.Repeat("a", 50) + "SON"
	got := truncateOutput(long, 10)
	if !strings.HasSuffix(got, "SON") || len(got) > 40 {
		t.Fatalf("sonu korunup kırpılmalı: %q", got)
	}
}
