# GitArc — Parabolik Git & PR Yaşam Döngüsü Kokpiti

**[English](README.md)** · **[Türkçe](README.tr.md)** · **[Kullanım Rehberi](docs/HOW_TO.tr.md)** · **[Yol Haritası](ROADMAP.md)**

[![CI](https://github.com/syhgorath/gitarc/actions/workflows/ci.yml/badge.svg)](https://github.com/syhgorath/gitarc/actions/workflows/ci.yml)
[![Sürüm](https://img.shields.io/github/v/release/syhgorath/gitarc)](https://github.com/syhgorath/gitarc/releases/latest)
[![Yıldız](https://img.shields.io/github/stars/syhgorath/gitarc?style=flat)](https://github.com/syhgorath/gitarc/stargazers)
[![Lisans: MIT](https://img.shields.io/badge/lisans-MIT-blue.svg)](LICENSE)
[![Canlı demo](https://img.shields.io/badge/canl%C4%B1%20demo-a%C3%A7-3fb950)](https://syhgorath.github.io/gitarc/)

**GitArc**, düz `git log` ağaçları yerine Git ve GitHub yaşam döngüsünü **parabolik ray topolojisiyle** gösteren, sıfır bağımlılıklı bir yerel kokpittir. Yerel dallarınızı (`HEAD`, uncommitted dosyalar, `origin` farkları) ile GitHub Remote, Pull Request, Review ve GitHub Actions CI durumlarını tek bir SVG tuvalinde birleştirir. [KeyLab (`sshpocket`)](https://github.com/syhgorath/keylab) tasarım ve güvenlik DNA'sını paylaşan bağımsız bir kardeş projedir.

![GitArc kokpiti: parabolik raylar, KPI çipleri ve alt çekmece](docs/screenshots/kokpit.svg)

> **Durum: aktif beta.** GitArc bağımsız olarak geliştirilmektedir; **SSH imzalı 5 platform CLI ikilileri** ve **yerel masaüstü kurucuları** (macOS `.dmg`, Windows `.msi`/`-setup.exe`, Linux `.deb`/`.AppImage` ve yerleşik imzalı otomatik güncelleme) [GitHub Releases](https://github.com/syhgorath/gitarc/releases) sayfasında yayınlanır. Arayüz **İngilizce (varsayılan) ve Türkçe** destekler (`EN/TR` düğmesi).
>
> **Güvenle denemek için:** önce [canlı demoyu](https://syhgorath.github.io/gitarc/) ya da `./gitarc -repo sim` (hiçbir depoya dokunmaz) açın. Gerçek depoda push/birleştirme gibi işlemler her zaman sizin onayınızla yapılır; zorla push (`--force`) yoktur. Bir şey ters giderse [issue açın](https://github.com/syhgorath/gitarc/issues).

## Parabolik metafor

| Bölge | Anlamı |
| :--- | :--- |
| **Merkez ray (`main`)** | Commit düğümleri, etiketler ve `origin/main ↑ / ↓` senkron farkı |
| **Uzak (üst yarı-küre)** | Uzak dala pushlanmış, açık Pull Request ve CI durumu taşıyan dallar |
| **Yerel (alt yarı-küre)** | Henüz pushlanmamış yerel dallar ve kirli çalışma ağacı (`wip/working-tree`), kesikli mor yay |
| **Kapalı yeşil yay** | `main`'e geri dönen, birleşmiş dallar |
| **Renkli yaylar** | Kırmızı: CI hatası · Turuncu: çakışma · Sarı nabız: CI çalışıyor |
| **Kesik iz** | Yerel dal pushlanıp PR olunca eski konumundan uzak konumuna giden kısa kesik çizgi ("uzağa gidiyor") |

Sol üst köşede `UZAK` ve sol alt köşede `YEREL` etiketleri süzgeç görevi görür; yanlarında omurga dalı seçici (`⚙ main`), `🗂 Geçmiş` ve `⏳ Uzun Ömürlü` çipleri durur.

![Köşe etiketleri ve çipler: Uzak / Yerel, omurga seçici, Geçmiş, Uzun Ömürlü](docs/screenshots/ust-cubuk-ve-cipler.png)

Dallar kalabalıklaştıkça şerit sayısı sınırsız artar, omurga düğümleri açılır ve dış yaylar iç yayları kapsayacak biçimde çizilir.

## Öne çıkanlar

### Yayınla & Merge Kuyruğu (birleşik 3 sekmeli pencere)
Üst çubuktaki tek **`🚦 Kuyruk`** düğmesi (canlı bekleyen öğe rozetiyle) yerel dalları toplu yayınlamayı, denetimli sıralı birleştirmeyi ve hızlı birleştirmeyi geniş 3 sekmeli tek pencerede toplar:

- **Sekme ① — Yayınla (`Yerel → PR`):** 3 net kip sunar: **⚡ Tek Tek Yayınla & Birleştir** (varsayılan: her dalı önce izole worktree'de güncel ana dal üstüne birleştirir, aynı anda yalnızca 1 PR/CI açar, yeşil olunca `--match-head-commit` ile birleştirip sonrakine geçer), **📤 Yalnızca PR Aç** (ekip incelemesi) ve **🚀 Hepsini Aç → Kuyruğa Al** (paralel CI). Yerel dallar **topolojik + FIFO** sıralanır (zincirli dallarda tabandaki dal `git merge-base --is-ancestor` ile öne alınır; bağımsız dallarda en eski commit önce gelir).
- **Sekme ② — Merge Kuyruğu (`PR → main`):** Korumalı `main`'de ("dal güncel olmalı" + zorunlu CI) birden çok PR'ı üç kademede birleştirir:

1. **Plan (salt okunur):** Seçtiğiniz PR'ları sırayla `main`'e birleştirilmiş gibi bellekte simüle eder (özyinelemeli `virtualBase` destekli `git merge-tree`); çalışma ağacınıza, indekse ve ref'lere dokunmaz. Hangi PR'ın çakıştığını, kuyruğun nerede durduğunu ve tahmini CI tur sayısını söyler. **Proje başına dinamik limitler** (`PR çek: 20/30/50/100`, `Parti planla: 10/20/30/50/100`, `~/.gitarc/queue-limits.json` içinde saklanır) ve şeffaf `planlanan/çekilen/toplam` rozetiyle büyük repolara kolayca uyum sağlar.
2. **Adım adım:** Sıradaki PR için `update` (dalı `main`'e göre güncelle, uzak PR dalına push) / `merge` / `wait` / `blocked` kararını gösterir; siz onaylayınca TEK adımı uygular.
3. **Otomatik koşu:** Planı onaylarsanız sunucu arka planda her PR için güncelle → CI yeşil olana kadar bekle → `--match-head-commit` ile birleştir → sıradakine geç. **Runner iptalleri (`CANCELLED`)** gerçek test hatalarından ayrılır ve en fazla 1 kez otomatik yeniden tetiklenir; **ilk gerçek sorunda durur** (çakışma, kırmızı CI, inceleme engeli, dışarıdan değişen dal ucu, zaman aşımı). Koşu kendi projesine sabittir: sürerken arayüzde **başka projeye geçebilirsiniz**, koşu arka planda sürer (proje seçicide ⏳ ile işaretlenir). GitArc kapanırsa koşu kendiliğinden devam etmez.

- **Sekme ③ — ⚡ Hızlı Birleştir:** Zaten yeşil olan PR'lar için bağımsız alternatif. GitHub Ruleset / klasik dal korumasından **yalnız zorunlu kontrolleri** okur (zorunlu olmayan kırmızı/`CANCELLED` işleri bilgi olarak gösterir, engellemez); kurallar okunamazsa veya 0 zorunlu kontrol varsa fail-closed engeller. Dal güncellemez ve CI beklemez; `PUT /pulls/N/merge` çağrısını `sha` kilidi ve depo merge yöntemiyle yapar, ilk 409/422'de durur ve uzak dal silme varsayılan kapalıdır.

Kartlarda koşudaki PR'lar `🚦 Kuyrukta 2/5` / `⏳ İşleniyor · CI bekleniyor` etiketi taşır (CI yeşile dönüp birleşme tamamlanana kadar `⏳ Birleştiriliyor… (İptal)` sabit kalır) ve işlenen PR'a sarı kesik bir "birleşecek" oku çizilir. CI bilinmiyorsa yeşil **varsayılmaz**; koruma atlatılmaz (`--admin` yok).

![Yayınla, Merge Kuyruğu ve Hızlı Birleştir 3 sekmeli penceresi](docs/screenshots/kuyruk.svg)

**Tekil PR için de aynı yol:** `⏳ CI Bitince Merge Et` artık sunucuda 1 PR'lık bir koşu başlatır (sayfayı yenileseniz de sürer; ikinci tıklama durdurur). Dal `main`'in gerisinde kaldıysa düğme `↻ Güncelle & Birleştir` olur ve aynı 1 PR'lık koşuyu planlar. Koşu yalnızca **merge commit** yapar.

### Çoklu-Proje Genel Bakış Panosu (`📊 Dashboard`)
Parabolik SVG tuvalinden tamamen ayrı bir penceredir. Tüm kayıtlı repoların özet metriklerini (sağlık, açık/hazır/bekleyen/kırık PR, canlı kuyruk, kirli dosya, 7 günlük commit), canlı operasyonları ve kart ızgarasını tek ekranda gösterir. GitHub'a ağ bombardımanı yapmadan hızlı yerel Git özeti + önbellekteki GitHub verisini okur; her karttaki `🔄 Tazele` düğmesi aktif tuvali değiştirmeden yalnızca o reponun verisini günceller.

![Çoklu-proje Genel Bakış Panosu](docs/screenshots/dashboard.svg)

### Dal & Kanal Karşılaştırma ve 2.5D Çoklu Ortam Rayları
Kalıcı ortam rayları (`main`, `beta`, `develop`, `staging`, `next`, `current`) arasında geçiş yapın, `+ Kanal` ile yeni kanal açın ve tek tıkla terfi PR'ı (`🚀 beta → main PR`) oluşturun. **`🔀 Karşılaştır`** penceresi iki dal arasındaki benzersiz commit'leri ve gerçek içerik farkını (`+eklenen / -silinen`) çalışma ağacına dokunmadan gösterir (MCP `gitarc_compare_branches` ile de erişilebilir).

![Dal ve Kanal Karşılaştırma penceresi](docs/screenshots/compare.svg)

### Local Test Stüdyosu (`🧪 Test`)
Proje testlerini veya canlı önizleme betiklerini doğrudan GitArc'tan üç kipte çalıştırın: **`quick`** (hızlı), **`full`** (CI eşleniği) ve **`run`** (uzun süren canlı deneme + **`🛑 Durdur`**). Aktif çalışma alanında ya da seçili dalın **izole `git worktree`** kopyasında canlı `::step::` ilerlemesi ve akan loglarla çalışır. `.gitarc.json` içinde `localTest` tanımı yoksa kurulum sihirbazı teknolojiyi algılayıp (`go`/`node`/`python`/`rust`/`generic`) mevcut dosyaları ezmeden `scripts/local-test.sh` şablonu ve projeye özel AI kurulum promptu üretir (`local-test-setup` skill'i).

![Local Test Stüdyosu penceresi](docs/screenshots/local-test.svg)

### Temizle & Kalıntı Raporu Penceresi (`🧹 Temizle`)
**`🧹 Temizle`** düğmesi silmeden önce ayrıntılı rapor açar: temizlenecek dallar, **başka klasörde (`git worktree`) açık olduğu için silinemeyen kalıntılar** (tek tık kopyalanabilir `git worktree remove` komutuyla) ve kaydedilmemiş dosyası olan korunan dallar ayrı ayrı gösterilir. Worktree kilitli birleşmiş kapsüllerde `📁 Local` ipucu nedeni açıklar ve geçersiz `🧹` butonu gizlenir.

![Temizle ve Kalıntı Raporu penceresi](docs/screenshots/prune.svg)

### Dal koruması (`main Korumalı`)
`🛡 main Korumalı` düğmesi korumanın durumunu (`Aktif` / `Korumasız` / `Bilinmiyor`) ayrı ayrı gösterir; okunamayan koruma "yok" sayılmaz. Plan **yalnızca güçlendirir**, yönetmediği alanları korur, parmak iziyle onaylanınca uygular.

![Dal koruması penceresi: Şu an → Profil → Değişecekler](docs/screenshots/koruma.svg)

### Yerel kalıntılar ve yeni yerel dallar
Pushlanmamış yeni dal alt yarı-kürede mor kesikli yay olarak durur (`Yarım Parabol · Local`, `🚀 Push & PR`). Uzakta birleşmiş ama yerelde duran dallar `💻 Local` rozetiyle ve `🧹` düğmesiyle kalıntı olarak işaretlenir; tamamen temiz yeşil kapsüllerde temizleme düğmesi gösterilmez.


### Son İşlemler ve işlem hataları
Alt çekmecedeki **Son İşlemler** sekmesi başarıyla tamamlanan işlemleri, **Hata Radarı** ise reddedilen yazan işlemleri (ör. `Merge başarısız`) kapatılabilir kartlar olarak, tekrar sayacıyla gösterir. Kuyruk koşusunun durması kritik karttır.

### Hata Radarı, Aktivite Monitörü ve 2 kolonlu alt çekmece
Sadeleştirilmiş 2 kolonlu alt çekmecede solda **Dal & CI/CD** hızlı aksiyonları, sağda geniş **Radar, Log & Aktivite** alanı yer alır. Canlı **`📈 Aktivite`** sekmesi Go sunucu RAM'ini (anlık/zirve/Sys), Unix sunucu + `git`/`gh` alt süreç CPU'sunu (`Getrusage`), goroutine sayısını, çalışan komutları, kuyruk koşularını, önbellek boyutlarını ve gizli bilgi maskeli son 150 komutluk filtrelenebilir akışı (`Tümü`, `gh API`, `git`, `Yavaş ≥500ms`, `Hatalar`) gösterir; sekme kapalıyken yoklama yapmaz. PR, `main` ve `v*` sürüm CI hataları **çoklu dil log özetleme** (`Go`, `Python`/`pytest`, `Node`/`tap`, `Ansible`) ile baştaki hata detayını ve sondaki özeti birlikte korur. Çakışmalar, Cross-PR dosya çarpışmaları, `origin: gone` kalıntıları, unutulmuş `git stash` kayıtları (içerik önizleme & silme), reddedilen işlem hataları ve ortam eksikleri (`gh` CLI, `gh auth login`, `git >= 2.38`) tam genişlikte kartlarla, **uygulama içi CI Detay paneli** (canlı yenilemede kapanmaz), tek tık **`↻ Yeniden Çalıştır`** (`gh run rerun --failed`) ve tek tık **`🤖 AI İstemi Kopyala`** düğmeleriyle listelenir.

![Hata radarı: CI hatası kartı, adımlar ve canlı diff](docs/screenshots/hata-radari.png)

### Birleşmiş PR'ın tam detayı ve dosya dosya diff
Birleşmiş bir dalı seçince GitHub'daki gerçek PR başlığı, açıklaması ve yazarı görünür; **Değişen Dosyalar** kartı her dosyayı durumu (`A`/`M`/`D`) ve `+eklenen / -silinen` satırlarıyla listeler. Bir dosyaya tıklamak, birleşme commit'inin getirdiği değişiklikleri dosya dosya gösteren tam diff penceresini açar (dal çoktan silinmiş olsa bile).

![Birleşmiş PR detayı ve değişen dosyalar](docs/screenshots/birlesmis-pr-detay.svg)

### Merge sonrası `main` ve sürüm (tag) testleri
Üst çubuktaki `main CI` rozeti, omurga ucunda (`origin/<varsayılan>` ve aynı commit'e atılan `v*` etiket iş akışları: `Desktop Packages`, `Release Artifacts`) çalışan testleri adım adım gösterir (`⏳ koşuyor` / `✓` / `❌ kırık`). Kırılırsa Hata Radarı'nda kritik kart belirir ve MCP `gitarc_ci_failure_digest` çıktısına da dahil olur. Veri okunamıyorsa rozet gizlenir; GitArc hiçbir yerde sahte yeşil göstermez.

### Release Stüdyosu, canlı sürüm takibi ve tek tıkla imzalı güncelleme
`🏷️ Release` penceresi üç modu destekler: **Tag & GitHub Release**, **Release PR (CHANGELOG)** ve yerel `ssh-ed25519` imzalamalı **Özel Script (`.gitarc.json`)**. **`main` CI kapısı** testler koşarken veya kırıkken yayınlamayı engeller; başarılı sürüm sonrası izole worktree'de otomatik **`chore/changelog-<sürüm>`** arşiv PR'ı açar, **4 adımlı canlı boru hattını** (`PR → main CI → Actions → Release Hazır`) gösterir ve taslak sürümlerde **Durdur & Sil** geri alması (önce süren koşuları durdurup bekler; yayınlanmış sürümü asla silmez) ile düşmüş taslağı kanalın ucundan **Yeniden Kes** özelliğini sunar. Kurulumu olmayan depolarda tek-tık **Release Kurulum Sihirbazı** mevcut dosyaları ezmeden `.gitarc.json`, `CHANGELOG.md` ve workflow/script iskeleti üretir ve projeye özel AI promptu (`release-setup` skill'i) sunar. Hem CLI (`internal/selfupdate`) hem Tauri v2 masaüstü uygulaması (`tauri-plugin-updater`, tek tıkla indirip otomatik yeniden başlatma) **Stable/Beta güncelleme kanallarını** destekler ve kurulum öncesi kriptografik imzayı doğrular.

![Release Stüdyosu penceresi](docs/screenshots/release.svg)

### Çakışma Çözüm Stüdyosu
Çakışan dosyalar sol tarafta (**şu an olan**) gerçek 3 yollu `git merge-file` blokları, sağ tarafta (**olacak olan**) canlı önizleme olarak yan yana gösterilir. Dosya türüne göre `★ ÖNERİLEN` strateji sunulur: `union`, `ours`, `theirs` veya elle/AI düzenleme. Çözüm, çalışma ağacınıza dokunmadan geçici bir `git worktree` içinde uygulanır; kökte ve alt klasörlerdeki (`go/go.mod`, derinlik ≤ 2) Go modüllerinde `go vet ./...` geçmeden pushlanmaz.

![Çakışma Çözüm Stüdyosu](docs/screenshots/cakisma-studyosu.svg)

### Etkileşimli tur
`?` düğmesi, kokpitin bölümlerini adım adım tanıtan iki dilli 5 adımlı bir rehber açar; sol üstteki sürüm rozeti **Sürüm & Güncelleme**, `🛡️ main Korumalı` düğmesi ise **Dal Koruması** penceresini açar.

![Kokpit turu](docs/screenshots/kokpit-turu.svg)

### Açık ve koyu tema
`◐` düğmesi temayı değiştirir; tüm paneller, stüdyo ve terminal kutuları iki temada da okunur.

![Açık tema](docs/screenshots/acik-tema.svg)

### Diğer yetenekler
- **Omurga dalı seçimi:** Varsayılan dal `origin/HEAD`'den bulunur (git-flow'da `develop` olabilir); yanlışsa `⚙` ile elle seçilir ve projeye kaydedilir.
- **Uzun ömürlü dallar:** `develop`, `release/*`, `1.x` gibi dallar kalıntı temizliğinden ve silmeden korunur, `⏳ Uzun Ömürlü` çipinde listelenir.
- **Temizle:** Uzakta silinmiş/birleşmiş kalıntı dalları tek tıkla, tek `git push --delete` ile temizler; sayaç ve temizlik aynı kuralı kullanır.
- **Hata geçirmezlik:** Ön koşulları kullanıcıya yüklemez, güvenli olduğunda kendisi çözer (silinecek dal aktifse `main`'e geçer, kirli ağaçla `Push & PR` basılırsa önce commit atar). Boş dalı GitHub'a göndermeden önce yerelde durdurur.
- **Taze yerel dal ayrımı:** `main`'e göre commit'i olmayan yeni dallar yanlışlıkla "silinmiş kalıntı" sayılmaz, `🌱 Yeni Yerel Dal` olarak gösterilir.
- **Konsolsuz commit & PR:** Kirli çalışma ağacını yeni dala alıp commit mesajı, PR başlığı ve açıklamasıyla tek tıkla push + PR açar.
- **CI çalışırken otomatik merge:** `CI: RUNNING` iken `⏳ CI Bitince Merge Et` sunucuda 1 PR'lık koşu başlatır (yukarıdaki Merge kuyruğu); CI başarısız olursa koşu durur.
- **Merge stratejileri:** `Merge`, `Squash`, `Rebase` ve `--auto` (Merge Queue).
- **PR başlık/açıklama ve son commit mesajı düzenleme** (`gh pr edit`, `git commit --amend --only`).
- **Doğrudan `main` push & pushlanmamış yerel omurga parabolü:** Yerel `main` üzerinde `origin/main`'in önünde commit biriktiğinde (`↑N > 0`) hem sağ üstte **`⬆ Push main (↑N)`** kısayolu hem alt yarı-kürede tıklanabilir commit listeli **`main (yerel)`** parabol kartı çıkar (korumalı dalda, `-team` modunda ve `↓N > 0` iken engellenir; `--force` yoktur).
- **Mega-repo ölçekleme:** SHA-bazlı değerlendirme önbelleği, 40 dallık sıralı pencere, ters indeksli Cross-PR motoru, `👤 Benim Dallarım`, klasör/dosya merceği (`📂`).
- **Takım sunucusu modu (`-team`):** Paylaşılan `HEAD`'i değiştiren işlemleri kilitler; izole worktree çözümü ve PR merge çalışmaya devam eder.
- **Çoklu proje:** Yerel Git depolarını ekleyip üst çubuktan seçebilirsiniz (`~/.gitarc/projects.json`).
- **Sunucusuz çalışma:** `web/index.html` doğrudan tarayıcıda açılırsa yerleşik `LocalFallbackEngine` ile simülasyon modunda çalışır.

## Kullanım senaryoları

**1. Günlük tek geliştirici akışı.** Klasörde `./gitarc` çalıştırın. Kirli dosyalarla bir dal açıp commit mesajı, PR başlığı ve açıklamasıyla `Push & PR` basın; GitArc önce commit atar, `go vet` gibi yerel doğrulamayı çalıştırır, boş dalı göndermez. PR'ın CI'ı sürerken `⏳ CI Bitince Merge Et` deyip başka işe geçin; CI yeşil olunca birleşir.

**2. AI ajanları PR yağdırıyor (korumalı repo).** Ajanlar 5 PR açtı; her biri `main`'in gerisinde ve CI bekliyor. `🚦 Kuyruk` → PR'ları seçin → planı okuyun (çakışan varsa nedeniyle birlikte görünür) → `▶ Kuyruğu çalıştır` ve onaylayın. Sunucu sırayla günceller, CI'ı bekler, birleştirir; çakışma ya da kırmızı CI'da durup Hata Radarı'nda size söyler. Siz sadece planı onaylarsınız.

**2b. Kuyrukta biri kırmızı yandı.** Koşu o PR'a sıra gelince durur (öncekiler zaten birleşmiştir); `Kuyruk` penceresi nedeni yazar, Hata Radarı'nda kritik kart düşer. `🔍 CI Hatasını Gör` ile ayıklanmış log ve yerel repro komutunu görün (AI ajanında `gitarc_ci_failure_digest`), kırmızı PR'ın dalına geçip düzeltmeyi push edin (ya da geçici bir hataysa GitHub'da CI'ı yeniden çalıştırın). Sonra `🚦 Kuyruk`'u açın: düzelttiyseniz PR seçili kalsın; beklemeden devam etmek istiyorsanız kutusunu kaldırıp kalanlarla `▶ Kuyruğu çalıştır`. Her birleşme sonrası sıradaki PR `main`'in gerisinde kalıp yeniden güncellenir ve CI yeniden koşar; kırmızı PR güncelleyince yeşile dönebilir.

**3. Tek bir PR geride kaldı.** Başka bir PR birleşince sizin PR'ınız "dal güncel olmalı" yüzünden birleşemez. Kartta `↻ Güncelle & Birleştir` çıkar: tek onayla dal `main`'e göre güncellenir, CI beklenir, birleştirilir.

**4. Çakışma çıktı.** `Çakışma Stüdyosu`'nu açın: dosya türüne göre önerilen strateji (`union`/`ours`/`theirs`/elle) seçilir, çözüm izole bir worktree'de hazırlanır ve çalışma ağacınıza dokunmadan doğrulanıp pushlanır.

**5. Temizlik.** Birleşen PR'lardan arta kalan yerel/uzak dalları `🧹 Temizle` ile tek tıkla silin; uzun ömürlü dallar (`develop`, `release/*`) korunur, sahte konuma çizilen parabol yoktur (`🗂 Geçmiş`).

**6. Kaç PR'ın hangi aşamada olduğuna bakmak.** Üst çubuktaki `main CI`, `main Korumalı` ve süzgeç çipleri ile Hata Radarı; CI'ı kırmızı olanı, çakışanı ve iki PR'ın aynı dosyaya dokunduğu Cross-PR çarpışmasını tek bakışta gösterir.

**7. AI ajanından yönetmek (MCP).** `gitarc -mcp` ile ajanınız durumu okur (`gitarc_status`), planı çıkarır (`gitarc_queue_run_plan`) ve size gösterir. Geri alınması zor işlemler (`gitarc_queue_run`, `gitarc_update_branch`, `gitarc_resolve_conflict`, koruma) varsayılan KAPALIDIR; ilgili `GITARC_MCP_ALLOW_*` ortam değişkeni ve plan `fingerprint`'i olmadan çalışmaz.

**8. Paylaşılan sunucu.** `gitarc -team` ile paylaşılan `HEAD`'i değiştiren işlemler (dal değiştirme, amend, commit) kilitlenir; izole worktree çözümü ve PR işlemleri çalışır.

**9. Denemek ve öğrenmek.** Gerçek depoya dokunmadan `./gitarc -repo sim` ile demo verisi açın. Kuyruğu gerçek GitHub'da güvenle denemek için kendi boş bir deneme deponuzda `scripts/deneme-pr.sh` ile istediğiniz sayıda deneme dalı/PR üretin (`-m local` yalnızca yerel dal, `-m remote` push + PR; betik yalnızca adında `gitarc-kuyruk-deneme` geçen depoda çalışır).

## Hızlı başlangıç

### Masaüstü uygulaması (macOS / Windows / Linux)
[Releases](https://github.com/syhgorath/gitarc/releases) sayfasından işletim sisteminize uygun paketi indirin (macOS `.dmg`, Windows `.msi`/`.exe`, Linux `.deb`/`.AppImage`) — **son kullanıcı için Go, Node, Python veya Rust gerekmez**.

- **macOS (Homebrew Cask — önerilen):**
  ```bash
  brew install --cask syhgorath/tap/gitarc
  ```
  *(Veya Releases'ten `.dmg` indirin. Paketler henüz Apple notarization sertifikalı olmadığı için ilk açılışta Gatekeeper uyarısı çıkarsa `GitArc.app` üzerine **sağ tık → Aç** deyin veya `xattr -cr /Applications/GitArc.app` çalıştırın.)*
- **Linux (Debian / Ubuntu tek komut `apt` kurulumu):**
  ```bash
  curl -fsSL https://raw.githubusercontent.com/syhgorath/gitarc/main/scripts/install-linux.sh | sh
  ```
  *(Veya `.deb` için `sudo apt install ./GitArc_*.deb`, `.AppImage` için `chmod +x GitArc_*.AppImage && ./GitArc_*.AppImage`.)*
- **Windows:** [Releases](https://github.com/syhgorath/gitarc/releases) sayfasından `GitArc_*_x64-setup.exe` veya `.msi` kurucusunu çalıştırın *(her sürümde Winget manifest dosyaları da otomatik üretilir)*. SmartScreen *"Windows kişisel bilgisayarınızı korudu"* uyarısı verirse **Ek bilgi → Yine de çalıştır** seçin. GitArc, Windows'taki standart Git ve GitHub CLI kurulum dizinlerini otomatik `PATH`'e ekler.
- **Ön koşullar:**
  - **`git` 2.38+ (zorunlu):** Tüm yerel Git işlemleri, çalışma dizinine dokunmayan çakışma radarı (`git merge-tree --write-tree`) ve izole `worktree` çözümü için.
  - **[`gh` CLI](https://cli.github.com/) (`gh auth login`) — isteğe bağlı, önerilir:** `gh` olmadan da tüm yerel Git özellikleri çalışır; ancak GitHub PR, CI takibi, `↻ Yeniden Çalıştır`, Merge Kuyruğu, Dal Koruması ve Release için kurmanız deneyimi çok güçlendirir. Eksik varsa GitArc Hata Radarı'nda tek tıkla kopyalanabilir kurulum komutunu gösterir.

### Kaynaktan derleme (CLI / MCP / Team Server)

```bash
git clone https://github.com/syhgorath/gitarc.git && cd gitarc && go build -o gitarc .
```

Önce denemek isterseniz kurulum gerektirmeyen [canlı demoyu](https://syhgorath.github.io/gitarc/) açın.

Gereksinimler: Go (sürüm `go.mod` içinde; eski Go'larda `GOTOOLCHAIN` gerekeni kendiliğinden indirir), **`git` 2.38 veya üzeri** (çakışma/kuyruk planı `git merge-tree --write-tree` kullanır). GitHub özellikleri (PR, CI, branch protection) için [`gh` CLI](https://cli.github.com/) kurulu ve oturum açılmış olmalıdır; `gh` yoksa (veya uzak depo GitHub değilse) PR/CI/koruma bilgisi gösterilmez, yerel Git özellikleri çalışmaya devam eder.

```bash
# Derle ve bulunduğun Git deposunu canlı modda aç
go build -o gitarc .
./gitarc

# Demo simülasyon modunda aç (hiçbir depoya dokunmaz)
./gitarc -repo sim

# Belirli bir yerel depoyu aç
./gitarc -repo /yol/depo
```

| Bayrak | Varsayılan | Açıklama |
| :--- | :--- | :--- |
| `-addr` | `127.0.0.1:7432` | Dinlenecek adres |
| `-repo` | `.` | Açılacak depo (`sim` demo modu) |
| `-demo` | `false` | Örnek playground deposuyla başlat |
| `-open` | `true` | Tarayıcıyı otomatik aç |
| `-team` | `false` | Paylaşılan sunucu koruması |
| `-mcp` | `false` | stdio MCP sunucusu olarak çalış |

Başlangıçta GitArc, bulunduğunuz klasörün ait olduğu Git deposunu açar; bir alt klasörden, `git worktree` klasöründen ya da submodule'den başlatsanız da deponun kökünü kendisi bulur. Klasör bir depo değilse ve kayıtlı proje de yoksa **"Henüz proje yok"** paneli çıkar (`➕ Proje Ekle`); sahte veriyle sessizce açılmaz.

Demo verisi yalnızca bilerek istenince açılır: `./gitarc -repo sim`. Demo depolar **GitArc Sandbox** (temel) ve **MegaCorp Platform** (50 geliştirici, 4 ana hat, kurumsal senaryo); açıkken tuvalde belirgin bir **DEMO · sahte veri** şeridi durur ve üst çubuktaki depo seçiciden geçiş yapılabilir.

### Canlı demo (tarayıcıda, kurulumsuz)

**https://syhgorath.github.io/gitarc/** adresini açın: kurulum gerekmez, **demo verisiyle** (sahte depo) çalışır ve gerçek bir depoya dokunmaz. `web/` klasörü sunucusuz da çalıştığı için arayüz tarayıcı içi çevrimdışı motora (`LocalFallbackEngine`) düşer. Demo, `main`'de `web/` değiştikçe `.github/workflows/pages.yml` ile **kendiliğinden** yayınlanır (elle de tetiklenebilir: `gh workflow run pages.yml`). Kendi çatalınızda yayınlamak için: Settings → Pages → Source: **GitHub Actions**.

## MCP entegrasyonu (AI ajanları)

Arayüzdeki `🔌 MCP` düğmesi yapılandırmayı (çalışan GitArc ikilisinin yoluyla) üretir; uzağa yazan araçları onay kutusuyla açıp `env` olarak ekleyebilirsiniz:

![MCP penceresi: yapılandırma ve araç grupları](docs/screenshots/mcp.svg)

`./gitarc -mcp -repo .` komutu, sıfır bağımlılıklı bir `stdio` JSON-RPC 2.0 sunucusu açar (**28 araç**, `prompts/list` gömülü skill'leri: `ci-fix`, `release-setup`, `local-test-setup`, `gitarc-workflow` ve Claude Code / Gemini / Codex küresel skill kurucusu):

| Araç | Ne yapar |
| :--- | :--- |
| `gitarc_capabilities` | Desteklenen araçları, güvenlik kapılarını ve aktif depo yeteneklerini listeler |
| `gitarc_status` | Kokpit durumu. **Varsayılan KISA özet** (`detail=compact`: aktif dal, kirli dosyalar, koruma/main CI, kanallar, son sürüm, açık PR başına tek satır, tanılama, çalışan kuyruk koşusu; ~2 bin karakter). Tek dalın ayrıntısı için `branch=<ad>`; tam döküm için `detail=full` |
| `gitarc_compare_branches` | İki dal/rayı salt okunur karşılaştırır (`base → head`): benzersiz commit listesi, gerçek içerik farkı (`+/-`) ve birebir aynı (`identical`) bayrağı |
| `gitarc_check_conflicts` | `git merge-tree` çakışma ve Cross-PR kesişim raporu |
| `gitarc_ci_failure_digest` | Açık PR'lar ve `main`/etiket iş akışları için gürültüsüz CI hata özeti, check durumları ve log kesiti |
| `gitarc_sync_main` | Çalışma dizinini bozmadan `origin/main` eşitleme |
| `gitarc_queue_plan` | **Merge kuyruğu planı** (salt okunur): seçilen PR'ları verilen sırayla `main`'e birleştirilmiş gibi bellekte simüle eder; her PR öncekiler birleşmiş olarak denenir. Hangi PR'ın çakıştığını, nedenini, kuyruğun nerede durduğunu ve tahmini CI tur sayısını söyler; hiçbir şey birleştirmez/güncellemez/push etmez |
| `gitarc_update_branch_plan` | Bir PR dalını ana dala göre güncellemenin planı (ana dalı dalın içine merge): `ready` / `up_to_date` / `conflict` / `blocked`; dalın ve ana dalın ucundan oluşan `fingerprint` (salt okunur) |
| `gitarc_update_branch` | Planı uygular: ana dalı PR dalının içine merge eder ve **uzak PR dalına push eder** (açık PR'ı değiştirir, CI'ı yeniden başlatır). **Varsayılan KAPALI**: yalnızca sunucu `GITARC_MCP_ALLOW_UPDATE=1` ile başlatılırsa çalışır; plandan alınan `fingerprint` ister, uzak dal değiştiyse ya da çakışma varsa hiçbir şey yapmaz, force-push etmez |
| `gitarc_queue_step_plan` | Kuyruğun bir dalı için sıradaki adımın planı: `update` / `merge` / `wait` (CI sürüyor ya da bilinmiyor; yeşil varsayılmaz) / `blocked`; dal ucu + ana dal ucu + eylem + CI durumundan oluşan `fingerprint` (salt okunur) |
| `gitarc_queue_step` | Planın TEK adımını uygular: dalı günceller (uzak PR dalına push) ya da PR'ı `--match-head-commit` ile main'e birleştirir (koruma atlatmaz). **Varsayılan KAPALI**: yalnızca sunucu `GITARC_MCP_ALLOW_QUEUE=1` ile başlatılırsa çalışır; plandan alınan `fingerprint` ister, durum değiştiyse hiçbir şey yapmaz |
| `gitarc_queue_run_plan` | Kuyruğu OTOMATİK çalıştırmanın planı: yalnızca sorunsuz önek koşuya girer (`items`), sorunlu PR ve sonrakiler `excluded`'dadır; `startable`, sıralı dal + uç listesi + ana dal ucundan oluşan `fingerprint` (salt okunur) |
| `gitarc_queue_run` | Planı ARKA PLANDA çalıştırır: her PR için dalı main'e göre günceller (uzak PR dalına push), CI yeşil olana kadar bekler (zaman aşımı), `--match-head-commit` ile birleştirir ve sıradakine geçer; **ilk sorunda durur**. **Varsayılan KAPALI**: yalnızca sunucu `GITARC_MCP_ALLOW_QUEUE_RUN=1` ile başlatılırsa çalışır; plandan alınan `fingerprint` ister. Koşu MCP sunucusunun sürecinde çalışır |
| `gitarc_queue_run_status` | Son koşunun durumu: `running` / `completed` / `stopped` / `blocked` / `timeout` / `interrupted`, kaç PR birleşti, durma nedeni, olay günlüğü (salt okunur) |
| `gitarc_queue_run_stop` | Çalışan koşuyu durdurur (her zaman serbest; güvenliği artırır) |
| `gitarc_fast_merge_plan` | Hızlı birleştirme planı (salt okunur): ruleset/klasik korumadan yalnız zorunlu kontrol adlarını okur; zorunlu olmayan kırmızı/`CANCELLED` işleri bilgi olarak gösterir, `fingerprint` döner (kurallar okunamazsa veya 0 zorunlu kontrol varsa engeller) |
| `gitarc_fast_merge_run` | Planı uygular: birleştirilebilir PR'ları dal güncellemeden ve CI beklemeden `PUT /pulls/N/merge` (`sha` kilidiyle) sırayla birleştirir; ilk 409/422'de durur. Uzak dal silme varsayılan kapalıdır. **Varsayılan KAPALI**: yalnızca sunucu `GITARC_MCP_ALLOW_FAST_MERGE=1` ile başlatılırsa çalışır ve plan `fingerprint`'i ister |
| `gitarc_conflict_plan` | Bir daldaki çakışmayı salt okunur inceler: dosyalar, çakışma metni, stratejiler, riskler (salt okunur) |
| `gitarc_resolve_conflict` | İzole worktree içinde doğrulamalı çakışma çözümü; yerel dalı günceller ve dalı uzağa **push eder**. **Varsayılan KAPALI**: yalnızca sunucu `GITARC_MCP_ALLOW_RESOLVE=1` ile başlatılırsa çalışır ve plandan alınan `fingerprint` ister |
| `gitarc_release_plan` | Bir release'in planı (salt okunur): kanallar, önerilen sürüm, adımlar, engeller, uyarılar ve `fingerprint`. Kararlı kanal (`main`) düz sürüm, diğer kanallar kanal adıyla ön-sürüm (`v1.2.3-beta.1`) üretir |
| `gitarc_release_apply` | Planı uygular: etiketi atar ve uzağa iter, GitHub Release açar ya da release betiğini çalıştırır. **Varsayılan KAPALI** (`GITARC_MCP_ALLOW_RELEASE=1`), plan `fingerprint`'i ister |
| `gitarc_propose_commit` | Commit & PR öneri kartı (arayüzde onay bekler, doğrudan commit etmez) |
| `gitarc_cleanup_candidates` | Temizlenebilir birleşmiş/silinmiş dallar ve kanıtları (silmez). Arayüzdeki 🧹 ile aynı kural: uzun ömürlü dallar (develop, release/*) ve yalnızca PR geçmişinde kalan (ne yerelde ne uzakta olan) adlar aday sayılmaz |
| `gitarc_scan_secrets` | API anahtarı, özel anahtar, `.env` ve kişisel yol taraması |
| `gitarc_audit_log` | Kokpit ve MCP işlem kayıtları; her kayıt `repoId` + `repoName` taşır, varsayılan yalnızca seçili proje (`repoId="all"` ile tümü; projesi bilinmeyen eski kayıtlar yalnızca `all` ile "bilinmiyor" görünür) |
| `gitarc_protection_status` | Varsayılan dalın koruma durumu ve zorunlu yapılabilecek CI kontrolleri (salt okunur). Ruleset'le korunan depoda dala uygulanan kurallar (zorunlu CI, PR/onay, force-push, silme) salt okunur gösterilir (`source: ruleset`); okunamazsa `current: null` ve `reason` ("korumasız" DEĞİL) |
| `gitarc_protection_plan` | Bir koruma profilinin ne değiştireceği (salt okunur; yalnızca güçlendirir) |
| `gitarc_protection_apply` | Planı uygular. **Varsayılan KAPALI**: yalnızca sunucu `GITARC_MCP_ALLOW_PROTECTION=1` ile başlatılırsa çalışır ve plandan alınan `fingerprint` ister |

Geri alınması zor ya da güvenlik ayarı olan **7** uzak yazma aracı (`gitarc_protection_apply`, `gitarc_resolve_conflict`, `gitarc_update_branch`, `gitarc_queue_step`, `gitarc_queue_run`, `gitarc_fast_merge_run`, `gitarc_release_apply`) ajana kendiliğinden bırakılmaz; ilgili `GITARC_MCP_ALLOW_*=1` ortam değişkeni ve plandan alınan `fingerprint` olmadan çalışmaz. Çözüm için MCP yapılandırmasına `"env": {"GITARC_MCP_ALLOW_RESOLVE": "1"}` ekleyin; ajan önce `gitarc_conflict_plan`'ı çağırıp kullanıcıya göstermeli ve `fingerprint`'i vermelidir (çakışma değiştiyse reddedilir). `resolved` yalnızca çakışma gerçekten kalktıysa `true` döner; `ours`/`theirs` bir tarafın değişikliğini atar. Dal koruması için de aynısı geçerlidir: `"env": {"GITARC_MCP_ALLOW_PROTECTION": "1"}` ekleyin; araç açıkken bile yalnızca **güçlendirir**.

Ayrıntılı mimari şartname için [docs/PLAN.md](docs/PLAN.md) belgesine bakın.

## Güvenlik modeli

- Yalnızca `127.0.0.1` dinler; `Host` başlığı doğrulanır (DNS rebinding koruması).
- `HttpOnly; SameSite=Strict` oturum çerezi, `POST` isteklerinde `X-Requested-With: gitarc` ve `Origin` denetimi (CSRF).
- Katı `Content-Security-Policy` (`style-src-attr 'none'`): arayüzde satır içi `style` yoktur.
- Dal adları ve kimlikler girdi doğrulamasından geçer; secret desenli dosyalar ve `git add -A` varsayılan olarak engellenir (`.gitarc` ile genişletilebilir).
- Çakışma algılama ve çözümü, aktif çalışma ağacındaki kirli dosyalara asla dokunmaz.

## Geliştirme ve test

```bash
go vet ./...
go test -count=1 -race -cover ./...
go build -o gitarc .
for f in web/*.js web/modules/*.js; do node --check "$f"; done
```

- Yalnızca Go standart kütüphanesi kullanılır; `web/` dizini `//go:embed` ile ikiliye gömülür (arayüz değişikliğinden sonra yeniden derleyin).
- Yerel masaüstü kabuğu `desktop/` altındadır (Tauri v2 + Go sidecar): yerelde `npm --prefix desktop run build` ile derlenir (Rust + Node gerekir; kök Go ikilisi %100 sıfır bağımlılık kalır).
- Testler gerçek geçici Git depoları, sahte bir `gh` ikilisi ve yerel bare uzak depolarla çalışır; ağa veya gerçek GitHub hesabına dokunmaz, `~/.gitarc` dizinini de kirletmez.
- Arayüzün saf kuralları (yerleşim, süzgeç, kapsül kararları, kaydırma/yakınlaştırma) için Node'un yerleşik test koşucusuyla yazılmış testler (`tests/js/`) `go test` içinden de çalışır (node kuruluysa).

## Yol haritası

Önümüzdeki başlıca hedefler:

- **Docker ve Homelab Sunucusu:** tek kullanıcılı homelab (`-addr 0.0.0.0`) ve paylaşılan kontrol kulesi (`-team`, `?t=<token>` korumalı) için resmî `Dockerfile` ve `docker-compose.yml`.
- **Çoklu Platform Desteği (`Forge` arayüzü):** sıfır bağımlılıkla GitHub'ın yanına **Gitea / Forgejo** ve **GitLab** REST adaptörleri.
- **Dağıtık `GitArc Hub` + Yerel İstemciler (v2):** 7/24 çalışan merkez sunucunun tek paylaşılan API önbelleği ve resmî Merge Kuyruğu'nu yürütmesi; yerel masaüstü istemcilerinin kendi WIP/test/worktree akışını koruması.
- **İş Akışı İyileştirmeleri:** tek tık uçtan uca Release boru hattı, Çakışma Stüdyosu toplu akıllı öneriler, kuyruk satırı içi diff ve yerel masaüstü bildirimleri.

Ayrıntılar için **[ROADMAP.md](ROADMAP.md)** belgesine bakın.

Daha fazlası: [ROADMAP.md](ROADMAP.md), [HANDOVER.md](HANDOVER.md) (teknik devir teslim ve mimari harita), [AGENTS.md](AGENTS.md) (çalışma kuralları), [CHANGELOG.md](CHANGELOG.md), [docs/PLAN.md](docs/PLAN.md).

## Diğer projeler

- **[KeyLab (`keylab`)](https://github.com/syhgorath/keylab):** USB bellekte taşınabilen, Keychain destekli ve diske gizli veri yazmayan modüler macOS SSH başlatıcısı.
- **[Linux Hardening (`linux-hardening`)](https://github.com/syhgorath/linux-hardening):** Ansible tabanlı, genişletilebilir Linux sunucu sıkılaştırma (hardening) seti.
- **[Utility (`utility`)](https://github.com/syhgorath/utility):** Docker, Nginx, MariaDB ve Redis için hazır `sshpocket` / KeyLab kurulum paketleri.

## Lisans

GitArc [MIT lisansı](LICENSE) ile dağıtılır: kullanabilir, değiştirebilir ve dağıtabilirsiniz; telif ve lisans bildirimi korunmalıdır. Yazılım olduğu gibi, garanti verilmeden sunulur.

## Destek

GitArc ücretsiz ve açık kaynaktır. Faydalı bulduysanız [GitHub Sponsors](https://github.com/sponsors/syhgorath) üzerinden destek olabilirsiniz; yıldız, hata bildirimi ve katkı da en az onun kadar değerlidir.
