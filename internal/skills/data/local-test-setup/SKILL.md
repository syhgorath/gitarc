---
name: local-test-setup
description: Bir projeyi GitArc Local Test Stüdyosu ile uyumlu hale getirirken kullan. Projenin dilini (Go, Node, Python, Rust, Genel) ve `.github/workflows/ci.yml` adımlarını inceleyip `.gitarc.json` (`localTest`) ve `scripts/local-test.sh` betiğini kurar. "Local test bağla", "yerel test ekle", "CI'ı yerelde çalıştır", "dene betiği oluştur" gibi isteklerde tetiklenir.
---

# GitArc Local Test Kurulum Rehberi (her proje için)

Amaç: herhangi bir depoda **tek tıkla yerel test** (`quick` / `full`) ve isteğe bağlı **canlı deneme** (`run`) çalıştırmayı standart, güvenli ve CI ile uyumlu hale getirmek.

## 1. Önce depoyu ve CI'ı incele
- Dil/çatı: `go.mod`, `Cargo.toml`, `package.json`, `pyproject.toml`, `Dockerfile` vb.
- Mevcut CI: `.github/workflows/*.yml` dosyalarını oku — **`full` kipi mümkün olduğunca CI ile birebir aynı doğrulamaları çalıştırmalıdır.**
- **Betik konumu kuralı:** Yeni bir yerel test betiği oluşturacaksan mutlaka `scripts/local-test.sh` altına koy (`chmod +x`). Depoda zaten başka bir klasörde test/deneme betiği varsa yerini değiştirmeden `.gitarc.json` içindeki `localTest.script` alanıyla bağla.
- Mevcut `.gitarc.json` varsa **tüm diğer anahtarları** (`release`, `noGitAddAll`, `secretPatterns`, `contentPatterns` vb.) koru; yalnızca `localTest` bölümünü ekle/güncelle.

## 2. `.gitarc.json` → `localTest` sözleşmesi

```json
{
  "localTest": {
    "script": "./scripts/local-test.sh",
    "presets": [
      { "id": "quick", "label": "⚡ Hızlı Test", "args": ["quick"] },
      { "id": "full", "label": "🧪 Tam Test (CI eşleniği)", "args": ["full"] },
      { "id": "run", "label": "▶ Canlı Dene", "args": ["run"], "longRunning": true }
    ],
    "params": [
      { "key": "RACE", "label": "Race detector (-race)", "type": "boolean", "default": "true" }
    ]
  }
}
```

- `script`: depo içinde göreceli yol olmak zorundadır (dışarı çıkan yol ve sembolik bağ reddedilir).
- `presets[].id`: kısa tanımlayıcı (`quick`, `full`, `run` gibi).
- `presets[].args`: betiğe geçirilen argümanlar (boşsa `[preset.id]` geçilir).
- `presets[].longRunning`: `true` ise uzun süren canlı önizleme/sunucu kipidir (arayüzde **🛑 Durdur** ile kapatılır).
- `params[].key`: yalnızca `^[A-Z][A-Z0-9_]{0,40}$`; `PATH`, `HOME`, `SHELL`, `GH_TOKEN`, `GITHUB_TOKEN`, `AWS_*`, `GIT_*`, `SSH_*`, `LD_*`, `DYLD_*`, `NODE_OPTIONS`, `PYTHONPATH` gibi anahtarlar yasaktır.

## 3. Betik sözleşmesi (`scripts/local-test.sh`)

GitArc betiğe şu ortam değişkenlerini geçirir:
- `$1` ve `GITARC_TEST_PRESET`: seçili kip (`quick`, `full`, `run`).
- `GITARC_TEST_BRANCH`: seçili dal adı (boşsa aktif çalışma alanı).
- `GITARC_TEST_SHA`: çalıştırılan commit SHA'sı.
- `GITARC_TEST_WORKTREE`: izole worktree içinde koşuyorsa `true`, aktif çalışma alanındaysa `false`.
- `.gitarc.json` `localTest.params` altında tanımlı güvenli parametreler.

İlerleme ve temiz kapanış:
- Stdout'a `::step::Adım açıklaması` (veya `✓ Adım açıklaması`) yazdığında GitArc arayüzünde canlı adım listesi güncellenir.
- `longRunning` (`run`) kipinde `trap 'cleanup' INT TERM EXIT` kullanarak alt süreçleri ve geçici dosyaları temiz kapat.

## 4. Güvenlik kuralları
- Token, parola veya özel anahtarları asla betiğe veya repoya yazma.
- Mevcut `scripts/local-test.sh` veya test dosyalarını kullanıcı onayı olmadan ezme.
- Kullanıcı istemeden commit/push yapma; oluşturduğun/güncellediğin dosyaları ve nasıl test ettiğini özetle.
