#!/usr/bin/env bash
# GitArc'ın "o ana kadar birleşen her şeyi" içeren güncel hâlini parametresiz dener.
#   ./scripts/dene.sh                 → origin/beta'nın ucunu (yoksa varsayılan dalı) çeker, geçici klasörde derler, çalıştırır
#   Ctrl+C                            → sunucuyu durdurur, geçici klasörü ve worktree'yi OTOMATİK siler (geriye hiçbir şey kalmaz)
# Notlar:
#   - Çalışma klasörüne (HEAD, kirli dosyalar) dokunmaz; her şey geçici bir `git worktree` + geçici klasörde olur.
#   - GitArc, betiği çalıştırdığın klasördeki depoyu açar (her zamanki `./gitarc` gibi) ve ~/.gitarc'taki projelerini görür.
#   - Yerel port rastgele seçilir (kurulu uygulamayla çakışmaz); tarayıcı kendiliğinden açılır.
#   - Başka bir dalı denemek için: GITARC_DENE_REF=origin/main ./scripts/dene.sh
#   - Ek bayraklar GitArc'a aynen geçer: ./scripts/dene.sh -open=false
set -euo pipefail

START="$PWD"
ROOT="$(cd "$(dirname "$0")/.." && git rev-parse --show-toplevel)"

echo "→ Uzak değişiklikler alınıyor…"
git -C "$ROOT" fetch -q origin || echo "  (ağ yok ya da fetch başarısız: yerel kayıtlı son hâl kullanılacak)" >&2

REF="${GITARC_DENE_REF:-}"
if [ -z "$REF" ]; then
  if git -C "$ROOT" rev-parse --verify -q origin/beta >/dev/null; then
    REF="origin/beta"
  elif git -C "$ROOT" rev-parse --verify -q origin/HEAD >/dev/null; then
    REF="origin/HEAD"
  else
    REF="origin/main"
  fi
fi
git -C "$ROOT" rev-parse --verify -q "$REF^{commit}" >/dev/null || { echo "Dal/commit bulunamadı: $REF" >&2; exit 1; }

TMP="$(mktemp -d "${TMPDIR:-/tmp}/gitarc-dene.XXXXXX")"
cleanup() {
  trap - EXIT INT TERM
  echo
  echo "→ Deneme temizleniyor…"
  git -C "$ROOT" worktree remove --force "$TMP/src" >/dev/null 2>&1 || true
  rm -rf "$TMP"
  git -C "$ROOT" worktree prune >/dev/null 2>&1 || true
  echo "  Temizlendi."
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

git -C "$ROOT" worktree add -q --detach "$TMP/src" "$REF"
SHA="$(git -C "$TMP/src" rev-parse --short HEAD)"
echo "→ Derleniyor: $REF ($SHA)…"
(cd "$TMP/src" && go build -o "$TMP/gitarc" .)

echo "→ Çalışıyor: $REF ($SHA). Kapatmak ve her şeyi silmek için Ctrl+C."
cd "$START"
set +e
"$TMP/gitarc" -addr 127.0.0.1:0 "$@"
