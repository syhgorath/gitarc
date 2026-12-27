# GitArc Nasıl Kullanılır? (Görselli Rehber)

**[English](HOW_TO.md)** · **[Türkçe](HOW_TO.tr.md)** · **[Yol Haritası](../ROADMAP.md)** · **[README'ye Dön](../README.tr.md)**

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

## 5. Yerel Dalları Yayınla & PR'ları Kuyrukla Birleştir (`🚦 Kuyruk`)

![Yayınla, Merge Kuyruğu ve Hızlı Birleştir penceresi](screenshots/kuyruk.svg)

1. Üst çubuktan **`🚦 Kuyruk`** düğmesine tıkla (üzerindeki rozet yayınlanacak yerel dal + açık PR toplamını gösterir).
2. **Sekme ① (`Yayınla · Yerel → PR`)**: 3 kipten birini seç: **⚡ Tek Tek Yayınla & Birleştir** (varsayılan, aynı anda 1 PR/CI), **📤 Yalnızca PR Aç** veya **🚀 Hepsini Aç → Kuyruğa Al**.
3. **Sekme ② (`Merge Kuyruğu · PR → main`)**: Birleştirmek istediğin açık PR'ları seç, sırasını belirle ve gerekirse **proje başına dinamik limitleri** (`PR çek` / `Parti planla`) ayarla. GitArc hiçbir dala dokunmadan seçili sırayı **bellekte simüle eder** (`git merge-tree --write-tree`) ve hangi PR'ların temiz birleşeceğini, hangisinde Cross-PR çakışması çıkacağını önceden gösterir. Adım adım onayla veya denetimli otomatik koşuyu başlat (`CANCELLED` runner iptallerinde en fazla 1 otomatik yeniden deneme yapar; gerçek çakışma, CI hatası veya dış değişiklikte durur).
4. **Sekme ③ (`⚡ Hızlı Birleştir`)**: Zaten yeşil olan PR'larda yalnızca zorunlu GitHub kontrollerini denetler (zorunlu olmayan kırmızı/`CANCELLED` işleri bilgi olarak gösterir), kurallar okunamazsa veya 0 zorunlu kontrol varsa engeller ve dal güncellemeden/CI beklemeden `sha` kilidiyle birleştirir.

---

## 6. Release Stüdyosu, Başarısız CI'ı Yeniden Çalıştırma ve `⬆ Push main`

![Release Stüdyosu penceresi](screenshots/release.svg)

- **Release Stüdyosu (`🏷️ Release`)**: Tag & GitHub Release, Release PR veya `.gitarc.json` özel imzalama betiği çalıştır. `main` CI kapısı testler bitmeden yayınlamayı engeller; yayın sonrası otomatik `chore/changelog-<sürüm>` arşiv PR'ı açılır, **4 adımlı canlı boru hattı**, taslaklarda **Durdur & Sil** / **Yeniden Kes** ve tek-tık **Release Kurulum Sihirbazı** + AI promptu (`release-setup` skill'i) bulunur.
- **Başarısız İşleri Yeniden Çalıştır (`↻ Yeniden Çalıştır`)**: Radar, `main CI`, PR CI ve Release CI hata kartlarında **`🤖 AI İstemi Kopyala`** ile yan yana yer alır (`gh run rerun <id> --failed`).
- **Doğrudan `main` Push (`⬆ Push main`)**: Yerel `main` uzak dalın önündeyken hem sağ üstteki kısayol hem alt yarı-küredeki **`main (yerel)`** parabol kartı pushlanmamış tüm commit'leri tek tek diff ile inceleyip güvenle pushlamanı sağlar.

---

## 7. Çoklu-Proje Dashboard, Local Test Stüdyosu, Karşılaştırma ve Temizle

![Çoklu-proje Genel Bakış Panosu](screenshots/dashboard.svg)

- **Dashboard (`📊 Genel Bakış`)**: SVG tuvalinden ayrıdır; tüm kayıtlı depoların sağlığını, açık/kırık PR'larını, aktif kuyruklarını, kirli dosyalarını ve 7 günlük commit sayısını ağ bombardımanı yapmadan gösterir. Her karttaki `🔄 Tazele` yalnızca o depoyu günceller.
- **Local Test Stüdyosu (`🧪 Test`)**: `quick`, `full` (CI eşleniği) veya `run` (canlı önizleme + Durdur) kiplerini aktif çalışma alanında ya da izole `git worktree` içinde canlı `::step::` akışıyla çalıştır (`scripts/local-test.sh` kurulum sihirbazı dahil).
- **Karşılaştır (`🔀 Karşılaştır`)**: İki dal veya ortam rayı arasındaki benzersiz commit'leri ve gerçek içerik farkını (`+/-`) salt okunur gösterir.
- **Temizle Raporu (`🧹 Temizle`)**: Silmeden önce temizlenecek dalları, `git worktree` kilitli kalıntıları (kopyalanabilir `git worktree remove` komutuyla) ve kirli korunan dalları ayrı ayrı listeler.

![Local Test Stüdyosu](screenshots/local-test.svg)

![Dal ve Kanal Karşılaştırma](screenshots/compare.svg)

![Temizle ve Kalıntı Raporu](screenshots/prune.svg)

---

## 8. Dal Koruması, Unutulmuş Stash'ler ve MCP

![Dal Koruması penceresi](screenshots/koruma.svg)

- **Dal Koruması (`🛡️ Koruma`)**: Canlı GitHub kurallarını okur; **Temel**, **CI Zorunlu** veya **Sıkı** profillerle kıyaslayıp yalnızca değişecek satırları gösterir ve senin onayınla uygular.
- **Unutulmuş Stash'ler (Radar → `Stash`)**: Yerel `stash@{N}` kayıtlarını listeler. Silmeden önce **`🔍 İçeriği Gör`** ile tam diff'ine bakabilir, ardından onay vererek **`🗑️ Sil`**ebilirsin.
- **AI / MCP (`🔌 MCP`)**: Antigravity, Claude Desktop veya Cursor için hazır yapılandırmayı tek tıkla kopyala. Salt okunur araçlar hemen çalışır; riskli yazma araçları sen açmadıkça kapalı kalır.

![MCP penceresi](screenshots/mcp.svg)
