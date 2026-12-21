# GitArc Release Sözleşmesi — TASLAK

> **Durum: taslak; açık sorular karara bağlandı (bölüm 12), henüz uygulanmadı.** Bu belge, Release Stüdyosu'nun "Özel Script" modunun herhangi bir projede (Go olması şart değil) kullanılabilmesi için gereken sözleşmeyi tanımlar.
> Her madde şu işaretlerden birini taşır:
> - **✔ Bugün** — `internal/gitengine/release.go` içinde bugün böyle çalışır (kodla doğrulandı).
> - **◻ Öneri** — henüz UYGULANMADI; karar verilirse yapılacak.
>
> İşaretsiz metin açıklamadır. Bugünkü davranışı bilmeden öneriye güvenme.

## 1. Amaç ve sınır

GitArc **sözleşmeyi, kapıları ve görünürlüğü** sağlar; projeye özgü **yayın işini script yapar**.

| GitArc'ın işi | Script'in işi |
| :--- | :--- |
| Sürüm numarasını doğrulamak, etiket çakışmasını önlemek | Derlemek, paketlemek, imzalamak |
| Çalışma alanı temiz mi, `main` CI yeşil mi, Team modu kapalı mı denetlemek | Yayın yerine (GitHub Release, npm, PyPI, Docker…) göndermek |
| Plan göstermek, parmak iziyle onay almak | Kendi hatasını anlamlı çıkış koduyla bildirmek |
| İlerlemeyi akıtmak, günlüğe yazmak | Adımlarını `::step::` ile duyurmak |

**Kapsam dışı:** GitArc genel bir CI/CD motoru olmayacak. Bulutta, sürekli ve ekip çapında yayın gerekiyorsa GitHub Actions kullanılır; bu sözleşme **yerel, onaylı, görünür** yayın içindir.

## 2. Ayar dosyası: `.gitarc.json`

Depo kökünde, `release` anahtarı altında.

### 2.1 ✔ Bugün (v0)

```json
{
  "release": {
    "mode": "run_script",
    "script": "./scripts/release.sh",
    "changelog": "CHANGELOG.md",
    "preCheck": "go vet ./...",
    "params": [
      { "key": "DRY_RUN", "label": "Deneme (yayınlama)", "type": "boolean", "default": "true" },
      { "key": "SIGN_KEY_PATH", "label": "İmza anahtarı yolu", "type": "text", "default": "~/.config/x/key" }
    ]
  }
}
```

| Alan | Anlam (bugün) |
| :--- | :--- |
| `mode` | `tag_release` \| `release_pr` \| `run_script` (arayüzde seçilen eylem belirler) |
| `script` | Depo içi göreli yol. **Depo dışına çıkamaz** (sembolik bağlar dahil); dosya olmalı, klasör olamaz |
| `changelog` | Varsayılan `CHANGELOG.md` |
| `preCheck` | Okunur ama **hiçbir yerde çalıştırılmaz ve arayüzde gösterilmez** (ölü alan) |
| `params[]` | `key` (`^[A-Z][A-Z0-9_]{0,40}$`), `label`, `type` (`text` \| `boolean`), `default` |

Geçersiz anahtarlı parametreler okunurken sessizce atılır; kaydederken hata verilir.

### 2.2 ◻ Öneri (v1)

```json
{
  "schemaVersion": 1,
  "release": {
    "command": ["npm", "run", "release", "--"],
    "isolate": true,
    "timeoutSeconds": 1800,
    "tagPrefix": "v",
    "changelog": { "file": "CHANGELOG.md", "archive": true },
    "preCheck": ["npm", "test"],
    "verify": ["./scripts/verify-release.sh"],
    "params": [
      { "key": "NPM_TOKEN", "label": "npm token", "type": "secret" },
      { "key": "CHANNEL", "label": "Kanal", "type": "choice", "choices": ["latest", "next"], "default": "latest" }
    ]
  }
}
```

| Yeni alan | Neden |
| :--- | :--- |
| `schemaVersion` | Sözleşmeyi bozmadan evrilmek. Alan yoksa **v0 davranışı** geçerli |
| `command` (dizi) | Script yolu yerine herhangi bir komut: `make release`, `npm run release`, `pwsh -File …`. Kabuk yorumlaması yok (dizi, dizge değil). Yoksa `script` v0 gibi çalışır |
| `isolate` | Komutu kullanıcının çalışma dizini yerine **izole `git worktree`**'de, varsayılan dal ucunda çalıştırmak (bkz. 6). **Varsayılan: kapalı** (bugünkü davranış korunur); `isolate: true` ile açılır |
| `timeoutSeconds` | Sabit 120 sn sınırı yerine ayarlanabilir süre (bkz. 8). **Varsayılan 120 sn'den yükseltilir** (değer uygulamada belirlenir) |
| `tagPrefix` | `v` dışındaki etiket önekleri (`release-`, boş) |
| `changelog.archive` | Gerçek yayın sonrası arşiv PR'ını **kapatılabilir** yapmak (bugün hep denenir). **Varsayılan: açık**; `archive: false` ile kapanır |
| `preCheck` (dizi) | Gerçekten çalışan, **salt okunur** ön kontrol; başarısızsa eylem engellenir |
| `verify` | Yayından sonra sonucu doğrulayan komut (dosyalar gerçekten yüklendi mi?) |
| `type: "secret"` | Kaydedilmez, günlükte maskelenir, yalnızca o koşunun ortamına verilir |
| `type: "choice"` | Önceden tanımlı seçenekler |

## 3. Çağrı sözleşmesi (GitArc → script)

### 3.1 ✔ Bugün

- **Argüman:** `$1` = sürüm (örn. `v0.11.0` ya da `v1.0.0-rc.1`).
- **Çalışma dizini:** kullanıcının depo kökü (**izole değil**, bkz. 6).
- **Ortam:** GitArc'ın ortamının TAMAMI + şunlar:

| Değişken | Değer |
| :--- | :--- |
| `GITARC_RELEASE_VERSION` | Sürüm, `v` önekiyle |
| `GITARC_RELEASE_NOTES` | Sürüm notları. Arayüzde düzenlenmediyse CHANGELOG'daki `[Yayımlanmamış]`/`[Unreleased]` gövdesi; yoksa son etiketten bu yana `git log --oneline -n 25` |
| `GITARC_DEFAULT_BRANCH` | Varsayılan dal adı |
| `<params[].key>` | Arayüzdeki değer (yoksa `default`) |

- **Yasak parametre anahtarları** (kaydedilemez, ortama verilmez): `PATH HOME USER SHELL IFS ENV BASH_ENV CDPATH TERM GOFLAGS GOTOOLCHAIN GOCACHE GOPATH GOROOT HTTP_PROXY HTTPS_PROXY NO_PROXY` ve `LD_*`, `DYLD_*`, `GIT_*`, `SSH_*` ile başlayanlar.
- **Sürüm biçimi:** `^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`. Etiket zaten varsa eylem engellenir.

### 3.2 ◻ Öneri (eklenecek değişkenler)

| Değişken | Anlam |
| :--- | :--- |
| `GITARC_PROTOCOL` | Sözleşme sürümü (`1`) — script kendi desteklediği sürümü denetleyebilsin |
| `GITARC_DRY_RUN` | `true`/`false`: standart deneme bayrağı (bkz. 5) |
| `GITARC_PREVIOUS_TAG` | Önceki etiket (changelog/karşılaştırma için) |
| `GITARC_REPO_ROOT` | Komutun çalıştığı kök (izole worktree'de kullanıcı kökünden farklıdır) |

## 4. Çıktı sözleşmesi (script → GitArc)

### 4.1 ✔ Bugün

- **Başarı/başarısızlık:** yalnızca **çıkış kodu**. `0` = başarı; sıfırdan farklı = hata, çıktı hata mesajına eklenir.
- **stdout ve stderr TEK akışta birleşir** ve satır satır arayüze akar. Satır sınırı 512 KB.
- **Adım duyurusu:** `::step::<metin>` ile başlayan satırlar ya da `✓ <metin>` ile başlayan satırlar "adım" olarak listelenir.
- Başarıda `Tag` alanı sürüm olarak doldurulur; başka yapılandırılmış çıktı **yoktur**.

### 4.2 ◻ Öneri

Satır başı protokolü, mevcut `::step::` ile uyumlu genişletilir (bilinmeyen `::x::` satırları düz metin sayılır, eski script'ler bozulmaz):

| Satır | Anlam |
| :--- | :--- |
| `::step::<metin>` | (var) adım |
| `::warning::<metin>` | uyarı; yayını durdurmaz, arayüzde sarı |
| `::url::<adres>` | yayın adresi (arayüzde tıklanır, günlüğe yazılır) |
| `::artifact::<yol veya ad>` | üretilen dosya |
| `::error::<metin>` | çıkış koduyla birlikte kullanıcıya gösterilecek kısa hata |

Çıkış kodları: `0` başarı, `1` genel hata, `2` ön koşul eksik (kullanıcı düzeltebilir), `3` yayın yapıldı ama doğrulama başarısız (**kısmi yayın**; kullanıcıya özellikle belirtilir).

## 5. Deneme (dry-run)

- **✔ Bugün:** özel bir bayrak yok. Anahtarı **tam olarak `DRY_RUN`** olan bir parametre (`"true"` değeri) deneme sayılır; sayılınca GitArc CHANGELOG arşiv PR'ını **atlar** ve sonucu "deneme" diye işaretler. Script'in deneme sırasında yan etki üretmemesi script'in sorumluluğudur; GitArc bunu doğrulayamaz.
- **◻ Öneri:** `GITARC_DRY_RUN` standart değişken olur. Sözleşme: deneme modunda script **uzak sisteme hiçbir şey yazmaz** (push, publish, upload yok); yerel çıktı (örn. `dist/`) serbesttir.

## 6. Çalışma bağlamı ve kapılar

### 6.1 ✔ Bugün — GitArc tarafında, script'ten bağımsız kapılar

Plan şu durumlardan biri varsa **hazır değildir** ve uygulanamaz:

1. Sürüm biçimi geçersiz ya da etiket zaten var.
2. Team Server modu (`-team`) açık.
3. Çalışma alanında kaydedilmemiş dosya var.
4. Depoda hiç commit yok.
5. `main` testleri koşuyor ya da kırık (`releaseMainCIGate`) — `tag_release` ve `run_script` için engel; `release_pr` için yalnızca uyarı.
6. `run_script` için script yolu çözülemiyor / depo dışında / klasör.

Uyarı (engellemez): varsayılan daldan farklı daldasınız. Onay için plan **parmak izi** (`HEAD` sha + sürüm + eylem + script yolu) aynen geri gönderilmelidir; HEAD ilerlemişse ya da plan değişmişse uygulama reddedilir.

**Bilinen sınır:** parmak izi script'in *içeriğini* ayrıca hesaplamaz; temiz çalışma ağacı koşulu ve `HEAD` sha'sı içeriği dolaylı olarak bağlar (script değişirse HEAD değişir). Ancak arayüz script'in önceki yayından beri değişip değişmediğini **göstermez**.

### 6.2 ◻ Öneri

- `isolate: true` (karar: varsayılan **kapalı**, geriye dönük uyum için; isteyen açar): komut geçici bir `git worktree`'de **varsayılan dal ucunda** çalışır; kullanıcının dalı/kirli dosyaları etkilenmez, "Çalışma alanı temiz olmalı" kapısı gevşer. Koşu bitince worktree silinir. Bedeli: script'in yalnızca izlenen (commitli) dosyalara güvenmesi gerekir; yerel sır/anahtar dosyaları parametreyle (mutlak yol) verilmelidir.
- Plan ekranında: "Script, son yayından beri değişti" uyarısı ve değişikliğin özeti.
- Gerçek çalışan `preCheck` ve `verify` aşamaları (bölüm 2.2).

## 7. Güvenlik modeli

- **✔ Bugün:** script, deponun KENDİ kodudur ve **kullanıcının tüm ortamıyla** çalışır (anahtarlar, `gh` oturumu dahil). Bu yüzden: yol deponun dışına çıkamaz; yasak ortam anahtarları reddedilir; yalnızca `.gitarc.json`'da beyan edilen parametreler ortama girer; çalıştırma parmak iziyle onaylanır; MCP araçları arasında release uygulama aracı yoktur (yalnızca son sürüm durumu okunur). **Güven kararı kullanıcıdadır:** başkasının deposunda `.gitarc.json` + script varsa onları incelemeden çalıştırma.
- **◻ Öneri:** (a) `secret` parametre tipi (günlükte maskelenir, kaydedilmez); (b) `env: "minimal"` seçeneği: yalnızca beyan edilen değişkenler + `PATH`; (c) script değişimi uyarısı (bölüm 6.2).

## 8. Başarısızlık, yeniden deneme, zaman aşımı

- **✔ Bugün:** tüm uygulama **120 saniyelik tek bir zaman aşımına** bağlıdır; aşılırsa komut sonlandırılır. Çok platformlu derleme + imzalama bunu kolayca aşabilir. Yarım kalan yayın için GitArc'ın yeniden deneme/devam mekanizması **yoktur**.
- **◻ Öneri (karar verildi):** `timeoutSeconds`; varsayılan 120 sn'den yükseltilir. Script'ler **idempotent** yazılmalı: aynı sürümle yeniden çalıştırıldığında önceki yarım işi tanımalı (etiket var mı, dosya yüklendi mi) ve zararsız şekilde sürdürmeli ya da net hata vermeli. GitArc ayrıca "yayın kısmen yapıldı" durumunu (çıkış kodu `3`) açıkça gösterir.

## 9. Gerçek yayın sonrası GitArc'ın yaptıkları (script'ten bağımsız)

**✔ Bugün**, `run_script` başarıyla bitip deneme değilse: CHANGELOG'da `[Yayımlanmamış]`/`[Unreleased]` başlığı doluysa GitArc izole bir worktree'de `chore/changelog-<sürüm>` dalı açar, başlığı `## [X.Y.Z] - TARİH` yapar; `origin` ve `gh` varsa pushlar ve PR açar, yoksa dalı yerelde bırakır. CHANGELOG yoksa ya da bölüm boşsa **hiçbir şey yapmaz**. Şu an kapatma ayarı yoktur (◻ `changelog.archive: false`; karar: varsayılan açık kalır). Yayının başarısını asla bozmaz.

## 10. Uygunluk denetim listesi (script yazarı için)

- [ ] Sürümü `$1` ya da `GITARC_RELEASE_VERSION`'dan alıyor, yoksa net hata verip `1` ile çıkıyor.
- [ ] Her önemli adımı `::step::` ile duyuruyor.
- [ ] Sırrı depoya yazmıyor, günlüğe basmıyor.
- [ ] `DRY_RUN=true` iken uzak sisteme hiçbir şey yazmıyor.
- [ ] Aynı sürümle ikinci kez çalıştırılınca zarar vermiyor (idempotent) ya da net hata veriyor.
- [ ] 120 saniyeyi aşıyorsa bunu biliyor (şimdilik GitArc dışında, CI'da çalıştırılmalı).
- [ ] Başarıda `0`, hatada sıfırdan farklı kodla çıkıyor.

## 10b. Go dışı örnekler (denendi)

`docs/examples/release/npm/` ve `docs/examples/release/python/` altındaki iki örnek **yalnızca ✔ Bugün (v0)** özelliklerini kullanır. `TestReleaseExamplesRunThroughRealApplyRelease`, bunları gerçek `.gitarc.json` okuyucusundan ve gerçek `ApplyRelease`'ten geçirir (npm/python3/twine yerine sahte komutlarla; ağ yok): deneme modunda yayın komutu çağrılmaz ve etiket oluşmaz, gerçek koşuda yayın komutu çağrılır ve etiket oluşur, `::step::` satırları ayrıştırılır.

Bu deneme sözleşmeye şunu öğretti: sürüm dosyası zaten hedef sürümdeyse `git commit` hata verir ve betik aynı sürümle yeniden çalıştırılamaz. Örnekler artık commit'i yalnızca değişiklik varsa, etiketi yalnızca yoksa atar (bölüm 10'daki idempotent maddesi).

**Denenmedi:** gerçek `npm`/`twine` ve gerçek kayıt defterleri; Windows (betikler `sh` ister). Sözleşmeyi "donduruldu" saymak için bu iki örneğin gerçek bir projede de çalışması beklenmeli.

## 11. En küçük örnek

`.gitarc.json`:

```json
{
  "release": {
    "mode": "run_script",
    "script": "./scripts/release.sh",
    "params": [
      { "key": "DRY_RUN", "label": "Deneme (yayınlama)", "type": "boolean", "default": "true" }
    ]
  }
}
```

`scripts/release.sh` (çalıştırma izni gerekir: `chmod +x`):

```sh
#!/bin/sh
set -eu
VERSION="${GITARC_RELEASE_VERSION:-${1:-}}"
[ -n "$VERSION" ] || { echo "error: sürüm gerekli" >&2; exit 1; }
echo "::step::Sürüm $VERSION doğrulandı"
# ... projeye özgü derleme / paketleme ...
echo "::step::Paket hazırlandı"
if [ "${DRY_RUN:-true}" = "true" ]; then
  echo "::step::Deneme: yayınlanmadı"
  exit 0
fi
# ... gerçek yayın (npm publish, twine upload, gh release create …) ...
echo "::step::Yayınlandı"
```

## 12. Kararlar (2026-12-21)

Önceki açık soruların hepsi aşağıdaki gibi karara bağlandı. Hiçbiri henüz uygulanmadı.

1. **`isolate`:** varsayılan **kapalı**; `isolate: true` ile açılır. Bugünkü script'ler bozulmaz.
2. **`command` ve `script`:** `command` (dizi) eklenir; `script` alanı geçerli kalır (v0 uyumu).
3. **Zaman aşımı:** `timeoutSeconds` eklenir ve varsayılan 120 sn'den yükseltilir (değer uygulamada belirlenir).
4. **CHANGELOG arşiv PR'ı:** varsayılan **açık** kalır; `changelog.archive: false` ile kapatılır.
5. **Belgenin yeri:** şimdilik bu depoda kalır. Dondurmadan önce Go dışı en az iki örnek (ör. npm, Python) bu belgeye karşı yazılıp denenmeli; ikinci bir proje kullanmadıkça bu bir standart sayılmaz.
