#!/bin/sh
# Örnek: Python paketi (pyproject.toml) için Release Stüdyosu betiği (sözleşme v0).
# $1 = sürüm (v1.2.3). Kimlik bilgisi (TWINE_PASSWORD vb.) ortamdan gelir; betik gizli bilgi yazmaz.
set -eu

VERSION="${1:?sürüm gerekli}"
NUM="${VERSION#v}"

echo "::step::pyproject.toml sürümü $NUM yapılıyor"
sed "s/^version = .*/version = \"$NUM\"/" pyproject.toml > pyproject.toml.tmp
mv pyproject.toml.tmp pyproject.toml

echo "::step::Paket derleniyor"
rm -rf dist
python3 -m build

echo "::step::twine check"
twine check dist/*

if [ "${DRY_RUN:-false}" = "true" ]; then
  echo "::step::Deneme: yükleme atlandı"
  exit 0
fi

echo "::step::Sürüm commit'i ve etiket"
git add pyproject.toml
# Idempotent: sürüm zaten yazılıysa commit atlanır; etiket varsa yeniden oluşturulmaz.
git diff --cached --quiet || git commit -m "chore(release): $VERSION"
git rev-parse -q --verify "refs/tags/$VERSION" >/dev/null || git tag -a "$VERSION" -m "Release $VERSION"

echo "::step::twine upload (${REPOSITORY:-testpypi})"
twine upload --repository "${REPOSITORY:-testpypi}" dist/*

if git remote get-url origin >/dev/null 2>&1; then
  echo "::step::Etiket ve commit uzağa gönderiliyor"
  git push origin HEAD "$VERSION"
fi
echo "✓ $VERSION yayınlandı"
