# GitArc Mimari ve Refaktör Takip İndeksi (Refactor Index)

Bu belge, GitArc projesinin güncel dosya boyutlarını, modül sınırlarını ve refaktör durumunu özetler.

---

## 📊 1. Güncel Kod Boyutları ve Modül Haritası

| Katman | Dosya / Dizin | Yaklaşık Satır | Sorumluluk | Durum |
|---|---|---|---|---|
| **Go HTTP/CLI** | `main.go` | ~377 | CLI bayrakları, `App`, güvenlik middleware'leri (`guard`, `root`), rota tablosu | ✅ Handler'lar 4 dosyaya ayrıldı (`1.131 → 377`) |
| **Go HTTP/API** | `handlers_repo.go` | ~134 | Snapshot, proje yönetimi, omurga dalı, dal koruması, sync, sim reset | ✅ Ayrıldı |
| **Go HTTP/API** | `handlers_branch.go` | ~282 | Dal yaşam döngüsü, çalışma ağacı, diff, öneri, çakışma stüdyosu | ✅ Ayrıldı |
| **Go HTTP/API** | `handlers_queue.go` | ~182 | Dal güncelleme, merge kuyruğu (plan/adım/koşu), toplu yayınlama | ✅ Ayrıldı |
| **Go HTTP/API** | `handlers_system.go` | ~182 | Klasör seçici, git-status-ping, günlük, güncelleme, skill, yerel test | ✅ Ayrıldı |
| **Go HTTP/CLI** | `update_cli.go` | ~75 | `gitarc update` ve `gitarc version` alt komutları | ✅ Kompakt |
| **Go Engine** | `internal/gitengine/simulation.go` | ~1.783 | `Manager`, simülasyon yaşam döngüsü ve ortak orkestrasyon | ⚠️ Büyük (izleniyor) |
| **Go Engine** | `internal/gitengine/collector.go` | ~1.636 | Yerel Git veri toplama (`git log`, `merge-tree`, `for-each-ref`) | ⚠️ Büyük (izleniyor) |
| **Go Engine** | `internal/gitengine/collector_github.go` | ~1.009 | Arka plan `gh` CLI/API sorguları, PR/CI, Ruleset ve `main` CI | ✅ `collector.go`'dan ayrıldı |
| **Go Engine** | `internal/gitengine/conflict_studio.go` | ~799 | İzole 3-yollu `git worktree` çakışma stüdyosu | ✅ Odaklı |
| **Go Engine** | `internal/gitengine/live_mutations.go` | ~718 | Canlı Git/GitHub mutasyonları | ✅ Odaklı |
| **Go Engine** | `internal/gitengine/protection.go` | ~610 | Dal koruması plan/uygulama | ✅ Odaklı |
| **Go Engine** | `internal/gitengine/queue*.go`, `branch_update.go`, `publish.go`, `push_integrate.go` | ~2.000 | Merge kuyruğu (plan/adım/otomatik koşu), toplu yayınlama, ıraksayan push | ✅ Modüler |
| **Go MCP** | `internal/mcp/` (`server.go`, `conflict_tools.go`, `protection_tools.go`, `queue_tools.go`) | ~1.650 | Sıfır bağımlılıklı JSON-RPC 2.0 MCP sunucusu | ✅ Araç ailelerine bölünmüş |
| **Go Ek Paketler** | `internal/selfupdate/`, `internal/skills/`, `internal/model/` | ~1.500 | İmzalı güncelleme (SSHSIG), skill kurulumu, JSON veri modelleri | ✅ Temiz paket sınırları |
| **Web Frontend** | `web/app.js` | ~636 | Ana orkestratör ve yaşam döngüsü | ✅ `3.470 → 636` satır |
| **Web Frontend** | `web/modules/*.js` (31 modül) | ~6.500 | `scene`, `layout`, `capsule`, `inspector*`, `queue`, `protection`, `publish`, `merge`, `dock`, `studio`, `conflict-studio`, `diff-viewer`, `rails`, `topbar`, `kpi`, `filters`, `theme`, `trace`, `polling` vb. | ✅ Tam modüler (eski `canvas.js` ve `modals.js` kaldırıldı) |
| **Web Frontend** | `web/fallback.js` | ~1.152 | Tarayıcı çevrimdışı (offline) simülasyon motoru (Tri-Mode Parity) | ✅ Aktif |
| **Web Frontend** | `web/tasarim.css` | ~4.352 | Tasarım sistemi, açık/koyu tema, PocketUI, Strict CSP uyumlu | ✅ Tek dosya (kaskad sırası nedeniyle bilinçli bölünmedi) |

---

## 📋 2. Tamamlanan Refaktörler

- [x] `simulation.go` → `simulation_enterprise_mock.go` ve `gitroot.go` ayrımı
- [x] `collector.go` → `collector_github.go` ayrımı
- [x] `web/app.js` → 31 Vanilla ES modülüne ayrım (`canvas.js` ve `modals.js` tamamen kaldırıldı)
- [x] `web/app.js` `handleMergeBranch` → `web/modules/merge.js` ayrımı
- [x] `web/tasarim.css` mükerrer kural temizliği ve bölüm dizini
- [x] `main.go` → `handlers_repo.go`, `handlers_branch.go`, `handlers_queue.go`, `handlers_system.go` ayrımı (`1.131 → 377` satır)
- [x] `internal/gitengine` bağımsız test dosyalarında `t.Parallel()` paralelleştirmesi (39 test)
