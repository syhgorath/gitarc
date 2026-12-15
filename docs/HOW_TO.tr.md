# GitArc Nasıl Kullanılır? (Görselli Rehber)

**[English](HOW_TO.md)** · **[Türkçe](HOW_TO.tr.md)** · **[README'ye Dön](../README.tr.md)**

GitArc'ta günlük Git ve GitHub iş akışları için adım adım pratik rehber. Uygulama içindeyken üst çubuktaki **`?`** düğmesine basarak etkileşimli rehberi de istediğin zaman açabilirsin.

---

## 1. Deponu Aç & Tuvali Oku

![GitArc kokpiti genel görünüm](screenshots/kokpit.svg)

1. Üst çubuktan **`➕ Proje`** düğmesine basıp bilgisayarındaki herhangi bir Git klasörünü seç (ya da hiçbir repoya dokunmadan denemek için `./gitarc -repo sim` çalıştır).
2. Üç parabolik katmanı tek bakışta oku:
   - **Merkez Omurga (`main`)**: Ana dal commit'leri, birleşme (merge) düğümleri ve merge sonrası `main CI` durumu.
   - **Uzak · Üst Ray (`PR`)**: Açık GitHub Pull Request'leri, CI testleri ve birleşmiş yeşil paraboller.
   - **Yerel · Alt Ray (`Local`)**: Pushlanmamış yerel dallar, kaydedilmemiş **Çalışma Alanı** ve açık PR'a giden kesik **`⬆ PR #N`** düzeltme rotaları.

---

## 2. Yeni İşe Başlama: `+ Yeni Dal` mı, `✏️ Çalışma Alanı` mı?

İkisi de güvenlidir ve kaydedilmemiş dosyalarını **asla silmez**; doğru olanı seçmek tıklama sayını azaltır:

| Durumun | Hangi düğme? | Ne olur? |
| :--- | :--- | :--- |
| Kod yazmaya **başlamadan önce** (temiz başlangıç) | Üst çubuk **`+ Yeni Dal`** | Seçili `main` commit'inden temiz bir dal açar (**Sadece Yerel** veya **Pushla & PR Aç**). |
| `main` üzerinde **zaten dosya değiştirdiysen** | Alt kart **`✏️ Çalışma Alanı → 🚀 Commit & PR`** | Değişikliklerini kaybetmeden yeni dal açar, otomatik önerilen mesajla commit'ler ve tek tıkla PR oluşturur. |

> **Kirli dosyalar varken `+ Yeni Dal` kullanırsam ne olur?**
> Hiçbir dosyan kaybolmaz. GitArc çalışma dizinine dokunmadan `git branch <ad>` çalıştırır; dosyaların `main`'de durur. Yeni dalın kartındaki **`🎯 Dala Geç`** düğmesine basarak o dala geçebilirsin.

---

## 3. Kırmızı CI Hatasını 3 Tıkta AI ile Çözme

![Hata Radarı](screenshots/hata-radari.png)

Bir PR'ın CI testi kırmızıya düştüğünde (örneğin 20+ dakikalık test sonrası):

1. Alt çekmecedeki **Hata Radarı** sekmesine bak.
2. CI hata kartındaki **`🤖 AI İstemi Kopyala`** düğmesine tıkla.
   - Dal adı, PR `#N`, başarısız workflow/adım, run bağlantısı ve hata logu tek tıkla panoya kopyalanır (yeni PR açmadan mevcut dalı düzeltme talimatıyla).
3. Panodaki istemi yapay zekâ asistanına (Antigravity, Cursor, Claude vb.) yapıştır.
4. Düzeltme yerelde yapıldığında alt rayda kesik **`⬆ PR #N`** okuyla bağlı eşlik kartındaki **`⬆ Pushla (PR güncellenir)`** düğmesine bas.
   - GitArc değişen dosyaları otomatik stage/commit edip doğrudan mevcut PR'a pushlar ve CI'ı yeniden tetikler.

---

## 4. Çalışma Dizinine Dokunmadan Çakışma Çözme

![Çakışma Çözüm Stüdyosu](screenshots/cakisma-studyosu.svg)

1. Radar'daki çakışma kartından veya dal kapsülünden **`⚡ Çakışma Stüdyosu`**'nu aç.
2. Her dosya için ayrı strateji seç (**İkisini Koru**, **Main'deki Kod**, **Bu Dalın Kodu** veya sağ panelde **Elle Düzenle**).
3. **Uygula ve Pushla**'ya tıkla.
   - GitArc çözümü geçici ve izole bir **`git worktree`** içinde yapar (aktif çalışma dizinine hiç dokunmaz), `go.mod` varsa `go vet ./...` çalıştırır ve `--force` olmadan pushlar.

---

## 5. Birden Fazla PR'ı Merge Kuyruğuyla Güvenle Birleştirme

![Merge Kuyruğu penceresi](screenshots/kuyruk.svg)

1. Üst çubuktan **`🚦 Kuyruk`** düğmesine tıkla.
2. Birleştirmek istediğin açık PR'ları seç ve sırasını belirle.
3. GitArc hiçbir dala dokunmadan seçili sırayı **bellekte simüle eder** (`git merge-tree --write-tree`) ve hangi PR'ların temiz birleşeceğini, hangisinde Cross-PR çakışması çıkacağını önceden gösterir.
4. İster adım adım onayla, ister denetimli otomatik koşuyu başlat (ilk çakışmada, CI hatasında veya dal dışarıdan değişirse kendiliğinden durur).

---

## 6. Dal Koruması, Unutulmuş Stash'ler ve MCP

![Dal Koruması penceresi](screenshots/koruma.svg)

- **Dal Koruması (`🛡️ Koruma`)**: Canlı GitHub kurallarını okur; **Temel**, **CI Zorunlu** veya **Sıkı** profillerle kıyaslayıp yalnızca değişecek satırları gösterir ve senin onayınla uygular.
- **Unutulmuş Stash'ler (Radar → `Stash`)**: Yerel `stash@{N}` kayıtlarını listeler. Silmeden önce **`🔍 İçeriği Gör`** ile tam diff'ine bakabilir, ardından onay vererek **`🗑️ Sil`**ebilirsin.
- **AI / MCP (`🔌 MCP`)**: Antigravity, Claude Desktop veya Cursor için hazır yapılandırmayı tek tıkla kopyala. Salt okunur araçlar hemen çalışır; riskli yazma araçları sen açmadıkça kapalı kalır.

![MCP penceresi](screenshots/mcp.svg)
