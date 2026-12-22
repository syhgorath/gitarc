package mcp

import (
	"os"
	"strings"

	"gitarc/internal/gitengine"
)

// Release araçları (planla → [izinli] uygula).
//
// Güvenlik tasarımı:
//   - gitarc_release_plan SALT OKUNURDUR: sürüm önerisi, kanallar, engeller, uyarılar ve parmak izi döner; hiçbir şey yazmaz.
//   - gitarc_release_apply YAYINLAR (etiket atar ve uzağa iter, GitHub Release açar ya da kullanıcının release betiğini
//     çalıştırır): geri alınması zordur, bu yüzden varsayılan KAPALIDIR. Yalnızca MCP sunucusu
//     `GITARC_MCP_ALLOW_RELEASE=1` ile başlatıldıysa çalışır; ajana (ya da ajanın okuduğu bir metne gömülü talimata)
//     kendiliğinden bırakılmaz.
//   - apply yalnızca plan'dan alınmış `confirm` parmak iziyle çalışır; plan (HEAD/kanal ucu, sürüm, eylem, betik) değiştiyse reddedilir.
//   - Arayüzdeki tüm kapılar geçerlidir (Team modu, sürüm biçimi, mevcut etiket, ana dal CI, ön-sürüm kanalında kararlı sürüm yasağı).
const envAllowRelease = "GITARC_MCP_ALLOW_RELEASE"

func releaseApplyEnabled() bool {
	v := strings.TrimSpace(os.Getenv(envAllowRelease))
	return v == "1" || strings.EqualFold(v, "true")
}

func releaseToolDefs() []toolDefinition {
	versionProp := map[string]any{"type": "string", "description": "Sürüm etiketi (örn. v0.11.0 ya da v0.11.0-beta.1). Boş bırakılırsa kanala göre bir sonraki sürüm önerilir."}
	actionProp := map[string]any{
		"type":        "string",
		"enum":        []string{"tag_release", "release_pr", "run_script"},
		"description": "tag_release: etiket + GitHub Release. release_pr: CHANGELOG'u tarihleyen release PR'ı (yalnızca kararlı kanal). run_script: .gitarc.json'daki release betiği. Boşsa .gitarc.json'daki mode/script'e göre seçilir.",
	}
	channelProp := map[string]any{
		"type":        "string",
		"description": "Release kanalı (gitarc_release_plan.channels içinden: main, beta, staging…). Kararlı kanal düz sürüm (v1.2.3), diğerleri kanal adıyla ön-sürüm (v1.2.3-beta.1) üretir; sürüm kanalın uzaktaki ucuna kesilir, bulunulan dal ve kirli dosyalar karışmaz. Boş = eski davranış (bulunulan HEAD'den kes; çalışma klasörü temiz olmalı).",
	}
	return []toolDefinition{
		{
			Name:        "gitarc_release_plan",
			Description: "Bir release'in NE YAPACAĞINI döndürür (sürüm önerisi, kanallar, adımlar, engeller, uyarılar, fingerprint). SALT OKUNUR; hiçbir şey yayınlamaz. Kullanıcıya göstermeden uygulamayın. ready=false ise blockers'ı kullanıcıya aktarın.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"version": versionProp, "action": actionProp, "channel": channelProp},
			},
		},
		{
			Name:        "gitarc_release_apply",
			Description: "Planı uygular: etiketi atar ve uzağa iter, GitHub Release açar ya da release betiğini çalıştırır. GERİ ALMASI ZOR olduğu için VARSAYILAN OLARAK KAPALIDIR: yalnızca MCP sunucusu GITARC_MCP_ALLOW_RELEASE=1 ile başlatıldıysa çalışır. Önce gitarc_release_plan çağırıp kullanıcıya göstermeli ve dönen fingerprint'i aynı version/action/channel ile confirm olarak vermelisiniz; plan değiştiyse reddedilir. Betikte DRY_RUN parametresi varsa önce params={\"DRY_RUN\":\"true\"} ile deneyin.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"version": versionProp,
					"action":  actionProp,
					"channel": channelProp,
					"confirm": map[string]any{"type": "string", "description": "gitarc_release_plan çıktısındaki fingerprint (aynen)."},
					"notes":   map[string]any{"type": "string", "description": "İsteğe bağlı sürüm notları; boşsa planın notları kullanılır."},
					"params": map[string]any{
						"type":                 "object",
						"additionalProperties": map[string]any{"type": "string"},
						"description":          ".gitarc.json'da tanımlı betik parametreleri (anahtar → değer). Tanımsız anahtarlar betiğe verilmez.",
					},
				},
				"required": []string{"confirm"},
			},
		},
	}
}

func stringMap(v any) map[string]string {
	raw, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := map[string]string{}
	for k, x := range raw {
		if s, ok := x.(string); ok {
			out[strings.TrimSpace(k)] = s
		}
	}
	return out
}

// truncateOutput: betik çıktısı çok uzun olabilir; modele yalnızca sonu verilir.
func truncateOutput(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return "…(kırpıldı)…\n" + s[len(s)-max:]
}

func callReleaseTool(name string, args map[string]any, mgr *gitengine.Manager) (toolResult, bool) {
	version, _ := args["version"].(string)
	action, _ := args["action"].(string)
	channel, _ := args["channel"].(string)
	version, action, channel = strings.TrimSpace(version), strings.TrimSpace(action), strings.TrimSpace(channel)

	switch name {
	case "gitarc_release_plan":
		plan, err := mgr.ReleasePlanChannel(version, action, channel)
		if err != nil {
			return errResult(err.Error()), true
		}
		next := "Planı kullanıcıya gösterin. Yayınlamak için MCP sunucusu " + envAllowRelease + "=1 ile başlatılmalı; ardından gitarc_release_apply'ı bu fingerprint ile çağırın."
		if releaseApplyEnabled() {
			next = "Planı kullanıcıya gösterip açık onayını alın; ardından gitarc_release_apply'ı aynı version/action/channel ve bu fingerprint'i confirm vererek çağırın."
		}
		if !plan.Ready {
			next = "Bu plan uygulanamaz (blockers'a bakın); kullanıcıya nedenini aktarın."
		}
		return jsonTextResult(map[string]any{
			"mode":         modeOf(mgr),
			"plan":         plan,
			"applyEnabled": releaseApplyEnabled(),
			"next":         next,
		}), true

	case "gitarc_release_apply":
		if !releaseApplyEnabled() {
			return errResult("Release uygulaması MCP'de kapalı: yayın (etiket, push, GitHub Release, betik) geri alınması zor bir işlemdir. Kullanıcı MCP sunucusunu " + envAllowRelease + "=1 ile başlatırsa açılır; ya da release GitArc arayüzünden (Release Stüdyosu) yapılabilir."), true
		}
		confirm, _ := args["confirm"].(string)
		if strings.TrimSpace(confirm) == "" {
			return errResult("confirm (gitarc_release_plan fingerprint'i) zorunludur"), true
		}
		notes, _ := args["notes"].(string)
		res, err := mgr.ApplyReleaseChannel(version, action, notes, strings.TrimSpace(confirm), channel, stringMap(args["params"]))
		if err != nil {
			return errResult(err.Error()), true
		}
		return jsonTextResult(map[string]any{
			"mode":        modeOf(mgr),
			"applied":     res.OK,
			"version":     res.Version,
			"action":      res.Action,
			"channel":     channel,
			"dryRun":      res.DryRun,
			"tag":         res.Tag,
			"branch":      res.Branch,
			"url":         res.URL,
			"parsedSteps": res.ParsedSteps,
			"message":     res.Message,
			"output":      truncateOutput(res.Output, 6000),
		}), true
	}
	return toolResult{}, false
}
