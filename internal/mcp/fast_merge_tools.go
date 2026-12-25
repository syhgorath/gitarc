package mcp

import (
	"fmt"
	"strings"

	"gitarc/internal/gitengine"
	"gitarc/internal/model"
)

// Hızlı birleştirme araçları (planla → [izinli] uygula).
//
// Güvenlik tasarımı:
//   - gitarc_fast_merge_plan SALT OKUNURDUR: ruleset + klasik dal korumasından yalnız zorunlu kontrol adlarını okur,
//     zorunlu olmayan kırmızı/CANCELLED kontrolleri bilgi olarak gösterir ve parmak izi döner.
//   - gitarc_fast_merge_run dal güncellemez ve CI beklemez; doğrudan `PUT /pulls/N/merge` (`sha` kilidiyle) çağırır.
//     Varsayılan KAPALIDIR: yalnızca MCP sunucusu `GITARC_MCP_ALLOW_FAST_MERGE=1` ile başlatıldıysa çalışır.
//   - İlk 409/422 veya beklenmedik hatada durur, kalanlara dokunmaz. Dal silme varsayılan KAPALIDIR ve yalnız uzak dalı siler.
const envAllowFastMerge = "GITARC_MCP_ALLOW_FAST_MERGE"

func fastMergeEnabled() bool {
	return isEnvGateEnabled(envAllowFastMerge)
}

func fastMergeToolDefs() []toolDefinition {
	baseProp := map[string]any{
		"type":        "string",
		"description": "Hedef taban dal (boşsa etkin omurga dalı, örn. main).",
	}
	prNumsProp := map[string]any{
		"type":        "array",
		"items":       map[string]any{"type": "integer"},
		"description": "Yalnızca belirtilen PR numaralarını değerlendir/birleştir (boşsa hedef daldaki tüm açık PR'lar).",
	}
	return []toolDefinition{
		{
			Name: "gitarc_fast_merge_plan",
			Description: "Hızlı birleştirme planı (SALT OKUNUR; hiçbir şey birleştirmez/güncellemez). " +
				"Zorunlu kontrol adlarını ruleset'ten ve varsa klasik dal korumasından okur; yalnız bu adların durumuna bakar (tüm rollup'a değil). " +
				"Zorunlu olmayan kırmızı ya da CANCELLED kontroller engellemez, infoChecks altında bilgi olarak gösterilir. " +
				"Kararlar: mergeable (tüm zorunlu kontroller SUCCESS, çakışma/draft/review engeli yok) | skipped (neden reason alanında). " +
				"Ruleset okunamazsa veya zorunlu kontrol yoksa güvenlik için engeller (blockers). Dönen fingerprint, gitarc_fast_merge_run için confirm olarak verilir.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"baseBranch": baseProp,
					"prNumbers":  prNumsProp,
				},
			},
		},
		{
			Name: "gitarc_fast_merge_run",
			Description: "Hızlı birleştirme koşusu: plan parmak izi uyuşuyorsa birleştirilebilir PR'ları sırayla `PUT /pulls/N/merge` (sha kilidi + depo ayarından merge yöntemi) ile birleştirir. " +
				"Dalı GÜNCELLEMEZ, CI BEKLEMEZ; ilk 409/422 hatasında durur ve kalanlara dokunmaz. " +
				"VARSAYILAN OLARAK KAPALIDIR: yalnızca MCP sunucusu " + envAllowFastMerge + "=1 ile başlatıldıysa çalışır. " +
				"Önce gitarc_fast_merge_plan çağırıp kullanıcıya göstermeli ve dönen fingerprint'i confirm olarak vermelisiniz. " +
				"deleteBranch varsayılan false'tur; true olursa yalnız uzak dalı siler, yerel çalışma ağacına dokunmaz. Sonunda 'Birleşmiş hâlin testi yapılmadı, main CI'ını izleyin.' uyarısını döner.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"confirm":      map[string]any{"type": "string", "description": "gitarc_fast_merge_plan çıktısındaki fingerprint (aynen)."},
					"baseBranch":   baseProp,
					"prNumbers":    prNumsProp,
					"deleteBranch": map[string]any{"type": "boolean", "description": "Varsayılan false. True olursa birleşen PR'ın yalnız uzak dalı silinir (uzun ömürlü dallara dokunulmaz)."},
				},
				"required": []string{"confirm"},
			},
		},
	}
}

func intList(v any) []int {
	var out []int
	switch xs := v.(type) {
	case []any:
		for _, x := range xs {
			switch n := x.(type) {
			case float64:
				if n > 0 && n == float64(int(n)) {
					out = append(out, int(n))
				}
			case int:
				if n > 0 {
					out = append(out, n)
				}
			}
		}
	case []int:
		for _, n := range xs {
			if n > 0 {
				out = append(out, n)
			}
		}
	}
	return out
}

func callFastMergeTool(name string, args map[string]any, mgr *gitengine.Manager) (toolResult, bool) {
	if name != "gitarc_fast_merge_plan" && name != "gitarc_fast_merge_run" {
		return toolResult{}, false
	}
	baseBranch, _ := args["baseBranch"].(string)
	deleteBranch, _ := args["deleteBranch"].(bool)
	opts := model.FastMergeOptions{
		BaseBranch:   strings.TrimSpace(baseBranch),
		DeleteBranch: deleteBranch,
		PRNumbers:    intList(args["prNumbers"]),
	}
	switch name {
	case "gitarc_fast_merge_plan":
		plan, err := mgr.FastMergePlan(opts)
		if err != nil {
			return errResult(err.Error()), true
		}
		next := "Planı kullanıcıya gösterin. Uygulamak için MCP sunucusu " + envAllowFastMerge + "=1 ile başlatılmalı; ardından gitarc_fast_merge_run'ı bu fingerprint ile çağırın."
		if fastMergeEnabled() {
			next = "Planı kullanıcıya gösterip onayını alın; ardından gitarc_fast_merge_run'ı fingerprint'i confirm vererek çağırın. Birleşmiş hâlin testi yapılmadı, main CI'ını izleyin."
		}
		if len(plan.Blockers) > 0 {
			next = "Hızlı birleştirme engellendi (blockers'a bakın); kullanıcıya nedenini aktarın."
		} else if !plan.Runnable {
			next = "Birleştirilebilir PR yok; skipped nedenlerini kullanıcıya aktarın."
		}
		return jsonTextResult(map[string]any{
			"mode":         modeOf(mgr),
			"plan":         plan,
			"applyEnabled": fastMergeEnabled(),
			"next":         next,
		}), true

	case "gitarc_fast_merge_run":
		if !fastMergeEnabled() {
			return errResult("Hızlı birleştirme MCP'de kapalı: dal güncellemeden ve CI beklemeden PR'ları doğrudan birleştirir. Kullanıcı MCP sunucusunu " + envAllowFastMerge + "=1 ile başlatırsa açılır. Önce gitarc_fast_merge_plan ile planı görebilirsiniz."), true
		}
		confirm, _ := args["confirm"].(string)
		if strings.TrimSpace(confirm) == "" {
			return errResult("confirm (gitarc_fast_merge_plan fingerprint'i) zorunludur"), true
		}
		res, err := mgr.FastMergeRun(opts, strings.TrimSpace(confirm))
		if err != nil {
			return errResult(fmt.Sprintf("%s (Hiçbir şey değiştirilmediyse mesaj bunu söyler; emin olmak için gitarc_fast_merge_plan'ı yeniden çağırın.)", err.Error())), true
		}
		return jsonTextResult(res), true
	}
	return toolResult{}, false
}
