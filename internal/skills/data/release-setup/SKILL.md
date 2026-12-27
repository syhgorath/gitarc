---
name: release-setup
description: Bir projeyi GitArc Release Stüdyosu ile uyumlu hale getirirken kullan. Projenin dilini (Go, Node, Python, Rust, Genel) ve mevcut workflow/betiklerini inceleyip `tag_release` (.github/workflows/release.yml + CHANGELOG.md) veya `run_script` (.gitarc.json + scripts/create-release.sh) kurulumunu güvenle hazırlar. "Release bağla", "GitArc release kur", "otomatik sürüm ekle", "create-release oluştur" gibi isteklerde tetiklenir.
---

# GitArc Release Kurulum Rehberi (her proje için)

Amaç: herhangi bir depoyu GitArc'ın **Release Stüdyosu** ve MCP release araçlarıyla (`gitarc_release_plan`, `gitarc_release_apply`) temiz, güvenli ve tekrarlanabilir biçimde çalıştırmak.

## 1. İki seviye arasından doğru olanı seç

| Seviye | Ne zaman? | Gereken dosyalar |
|---|---|---|
| **`tag_release`** (önerilen varsayılan) | Derleme ve paketleme GitHub Actions üzerinde yapılabiliyorsa | `.github/workflows/release.yml` (`v*.*.*` etiketi tetikleyicisi), `CHANGELOG.md` (`## [Yayımlanmamış]` veya `## [Unreleased]`), isteğe bağlı `.gitarc.json` |
| **`run_script`** (özel betik) | Yerelde imzalama, özel donanım/SDK derlemesi, Docker push veya çok adımlı yerel yayın gerekiyorsa | `.gitarc.json` (`release.mode: "run_script"`, `release.script`, `release.params`), çalıştırılabilir betik (örn. `scripts/create-release.sh`), isteğe bağlı `CHANGELOG.md` |

## 2. Önce depoyu incele (mevcut dosyaları ezme)
- Dil/çatı: `go.mod`, `Cargo.toml`, `package.json`, `pyproject.toml`, `Dockerfile` vb.
- Mevcut etiketler: `git tag --sort=-v:refname | head -n 10`.
- Mevcut otomasyon: `.github/workflows/*.yml`, `scripts/`, `tools/`, `Makefile`.
- Mevcut `.gitarc.json` varsa **tüm diğer anahtarları** (`noGitAddAll`, `secretPatterns`, `contentPatterns` vb.) koru; yalnızca `release` bölümünü ekle/güncelle.
- Mevcut `CHANGELOG.md` veya release workflow'u varsa kullanıcı onayı olmadan üzerine yazma; yalnızca eksik olanı öner veya hedefli düzenle.
- **Betik konumu kuralı:** Yeni bir release betiği oluşturacaksan mutlaka `scripts/create-release.sh` altına koy. Depoda zaten başka bir klasörde release betiği varsa yerini değiştirmeden `.gitarc.json` içindeki `release.script` alanıyla bağla.

## 3. `.gitarc.json` sözleşmesi

```json
{
  "release": {
    "mode": "run_script",
    "script": "./scripts/create-release.sh",
    "changelog": "CHANGELOG.md",
    "preCheck": "go vet ./... && go test -race ./...",
    "params": [
      {
        "key": "DRY_RUN",
        "label": "Dry-Run (push/yayın yapmadan dene)",
        "type": "boolean",
        "default": "true"
      }
    ]
  }
}
```

- `mode`: `"tag_release"` | `"release_pr"` | `"run_script"`.
- `script` ve `changelog` yolları **depo içinde** (göreceli) olmak zorundadır; dışarı çıkan yol veya sembolik bağ reddedilir.
- `params[].key`: yalnızca `^[A-Z][A-Z0-9_]{0,40}$` biçimindedir.
- `params[].type`: `"boolean"` (onay kutusu, `"true"`/`"false"`) veya `"text"` (varsayılan).
- Güvenlik nedeniyle `PATH`, `HOME`, `SHELL`, `GH_TOKEN`, `GITHUB_TOKEN`, `NPM_TOKEN`, `AWS_*`, `GIT_*`, `SSH_*`, `LD_*`, `DYLD_*`, `NODE_OPTIONS`, `PYTHONPATH` gibi anahtarlara izin verilmez.

## 4. Özel betik (`run_script`) sözleşmesi

GitArc betiği çalıştırırken şu argüman ve ortam değişkenlerini sağlar:
- Konumsal argüman `$1`: sürüm etiketi (`v1.2.3` veya ön-sürümde `v1.2.3-beta.1`).
- `GITARC_RELEASE_VERSION`: sürüm etiketi (`$1` ile aynı).
- `GITARC_RELEASE_NOTES`: `CHANGELOG.md` dosyasının `## [Yayımlanmamış]` / `## [Unreleased]` bölümünden çıkarılan (veya kullanıcının düzenlediği) sürüm notları.
- `GITARC_DEFAULT_BRANCH`: deponun varsayılan omurga dalı (örn. `main`).
- Kanal modunda ek olarak: `GITARC_RELEASE_CHANNEL` (örn. `beta`) ve `GITARC_RELEASE_PRERELEASE` (`true` | `false`).
- `.gitarc.json` içindeki `release.params` altında beyan edilen güvenli parametreler kendi adlarıyla aktarılır.

İlerleme bildirimi:
- Betik stdout'a `::step::Adım açıklaması` (veya `✓ Adım açıklaması`) yazdığında GitArc Release Stüdyosu bunu canlı ilerleme adımı olarak gösterir.
- `DRY_RUN` parametresi tanımlıysa `"true"` değerinde yalnızca derleme/doğrulama/imzalama yap; **tag atma, pushlama ve GitHub Release açma**. Dry-run hatasız biterse GitArc kullanıcıya gerçek sürüm için onay sorar.

## 5. GitHub Actions (`release.yml`) kuralları
- Tetikleyici: `on.push.tags: ['v*.*.*']` (ön-sürüm etiketlerini de kapsar: `v1.2.3-beta.1`).
- İzin: `permissions: { contents: write }`.
- Release'i **her zaman `--draft`** olarak oluştur; etiket `-` içeriyorsa (`v1.2.3-beta.1` vb.) **`--prerelease --latest=false`** bayraklarını ekle.
- Derlenen ikililer/paketler için `SHA256SUMS.txt` üret ve asset olarak ekle.

## 6. Güvenlik ve çalışma kuralları
- İmza anahtarı, token veya gizli dosyaları **asla repoya koyma** (ör. `~/.config/<proje>/` altında `0600` izinle tut).
- Çalışma ağacındaki ilgisiz değişikliklere dokunma.
- Kullanıcı açıkça istemedikçe commit/push yapma veya release kesme; önce planı ve oluşturulan/değiştirilen dosyaları özetle.
