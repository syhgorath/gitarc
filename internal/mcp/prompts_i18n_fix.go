package mcp

// i18nFixPromptName: arayüz dili / sürüm çipi / CHANGELOG başlıkları düzeltme görevinin MCP prompt adı.
const i18nFixPromptName = "gitarc-i18n-surum-duzeltme"

const i18nFixPromptDescription = "GitArc'ta üç küçük düzeltme görevi: İngilizce arayüzde kalan Türkçe metinler, kaynaktan derlemede yanıltıcı sürüm çipi ve eksik CHANGELOG sürüm başlıkları."

const i18nFixPromptText = `GitArc deposunda üç küçük düzeltme yap. Önce AGENTS.md'yi oku. Yeni özellik ekleme, sürüm kesme. Kendi ayrı git worktree'nde, güncel origin/main'den açtığın bir dalda çalış; commit at ama push/merge yapma.

1. İngilizce arayüzde Türkçe metin kalıyor (web/modules/i18n.js).
   Demo modunda (gitarc -repo sim, dil EN) gözlenenler: "main testleri başarılı" ve "Çalışma klasörü şu an … dalında" ipuçları, "adım ayrıntısı bildirilmedi", "CI Hatası Bulundu", "PR #422 CI Hatası:", "main'e Geç", "Merge Et", "Hatayı Gör", "Çakışma Stüdyosu", "git fetch ✓ PR listesi ✓ … Koruma ✓". Liste eksik olabilir: tüm ekranları, pencereleri ve ipuçlarını tara (web/app.js, web/modules/*.js, web/fallback.js ve sunucudan gelen metinler).
   Sunucudan gelen Türkçe metinleri çevirmek büyük bir değişiklik gerektiriyorsa yapmadan önce kapsamını söyle.
   Varsayılan dili de kontrol et: tarayıcı dili "tr" iken arayüz İngilizce açılıyor. Kayıtlı tercih yoksa tarayıcı dilini izlesin.

2. Kaynaktan derlenen ikili üstte "v0.10.0" gösteriyor (internal/gitengine/collector.go, AppVersion). Sürüm derlemesi ldflags ile gerçek numarayı basmaya devam etsin; kaynaktan derlemede yanıltıcı eski numara görünmesin. Güncelleme denetiminin bundan nasıl etkilendiğini de kontrol et.

3. CHANGELOG.md'de bazı sürüm başlıkları eksik (örn. 0.10.4, 0.10.5, 0.10.7, 0.10.12–0.10.14). git etiketlerinden hangi maddenin hangi sürümde çıktığını bul ve maddeleri doğru başlığa taşı. Uydurma madde yazma. .gitattributes'taki merge=union kuralına dokunma.

Doğrulama: go vet ./... && go test -count=1 -race -cover ./... && go build -o gitarc . ve for f in web/*.js web/modules/*.js; do node --check "$f"; done
Her düzeltme için test yaz ve düzeltme olmadan testin düştüğünü göster. CHANGELOG'a [Yayımlanmamış] altında madde ekle. İngilizce ve Türkçe arayüzü tarayıcıda gözle kontrol et; neyi doğrulayamadığını açıkça söyle.`
