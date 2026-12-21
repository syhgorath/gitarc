#!/bin/sh
# Örnek: npm paketi için Release Stüdyosu betiği (sözleşme v0, bkz. docs/RELEASE_CONTRACT.md).
# $1 = sürüm (v1.2.3). DRY_RUN=true iken uzak sisteme hiçbir şey yazılmaz.
set -eu

VERSION="${1:?sürüm gerekli}"
NUM="${VERSION#v}"

echo "::step::package.json sürümü $NUM yapılıyor"
npm version "$NUM" --no-git-tag-version --allow-same-version

echo "::step::Testler çalışıyor"
npm test

if [ "${DRY_RUN:-false}" = "true" ]; then
  echo "::step::Deneme: npm publish --dry-run"
  npm publish --dry-run --tag "${CHANNEL:-latest}"
  exit 0
fi

echo "::step::Sürüm commit'i ve etiket"
git add package.json
[ -f package-lock.json ] && git add package-lock.json
# Idempotent: sürüm zaten yazılıysa commit atlanır; etiket varsa yeniden oluşturulmaz.
git diff --cached --quiet || git commit -m "chore(release): $VERSION"
git rev-parse -q --verify "refs/tags/$VERSION" >/dev/null || git tag -a "$VERSION" -m "Release $VERSION"

echo "::step::npm publish ($CHANNEL)"
npm publish --tag "${CHANNEL:-latest}"

if git remote get-url origin >/dev/null 2>&1; then
  echo "::step::Etiket ve commit uzağa gönderiliyor"
  git push origin HEAD "$VERSION"
fi
echo "✓ $VERSION yayınlandı"
