#!/bin/sh
# Multi-platform signed release script compatible with GitArc's built-in selfupdate (ssh-keygen -Y sign).
# Works for GitArc and any Go/CLI repository via GitArc Release Studio (.gitarc.json).
#
# Environment variables (configured visually in GitArc Release Studio):
#   GITARC_RELEASE_VERSION  e.g. v0.11.0
#   SIGN_KEY_PATH           local ssh-ed25519 private key path (NEVER stored inside the repo)
#   GENERATE_KEY            "true" to create an ssh-ed25519 key pair if missing
#   SIGN_NAMESPACE          SSHSIG namespace (default: gitarc-release)
#   DRY_RUN                 "true" to build & sign into dist/ without pushing/publishing
set -eu

VERSION="${GITARC_RELEASE_VERSION:-${1:-}}"
if [ -z "$VERSION" ]; then
  echo "error: release version required (e.g. v0.11.0)" >&2
  exit 1
fi
BARE_VER="${VERSION#v}"
NAMESPACE="${SIGN_NAMESPACE:-gitarc-release}"
KEY_PATH="${SIGN_KEY_PATH:-$HOME/.config/gitarc/gitarc_release_ed25519}"
KEY_PATH="$(echo "$KEY_PATH" | sed "s|^~|$HOME|")"
PUB_PATH="${KEY_PATH}.pub"
GEN_KEY="${GENERATE_KEY:-true}"
IS_DRY="${DRY_RUN:-true}"

echo "::step::Version $VERSION verified"

# 1. Ensure ssh-ed25519 signing key exists locally (private key stays strictly outside the repo with 0600)
if [ ! -f "$KEY_PATH" ]; then
  if [ "$GEN_KEY" = "true" ]; then
    mkdir -p "$(dirname "$KEY_PATH")"
    ssh-keygen -t ed25519 -N "" -C "$NAMESPACE" -f "$KEY_PATH" >/dev/null 2>&1
    chmod 600 "$KEY_PATH"
    echo "::step::ssh-ed25519 signing key generated ($PUB_PATH)"
  else
    echo "error: signing key not found at $KEY_PATH (enable GENERATE_KEY=true to create one)" >&2
    exit 1
  fi
else
  echo "::step::Existing ssh-ed25519 signing key verified"
fi

if [ -f "$PUB_PATH" ]; then
  PUB_KEY_LINE="$(awk '{print $1 " " $2}' "$PUB_PATH")"
  SIGNER_ENTRY="$NAMESPACE namespaces=\"$NAMESPACE\" $PUB_KEY_LINE"
  SIGNERS_FILE="internal/selfupdate/release_signers"
  if [ "${AUTO_REGISTER_SIGNER:-true}" = "true" ] && [ -f "$SIGNERS_FILE" ]; then
    if ! grep -Fq "$PUB_KEY_LINE" "$SIGNERS_FILE"; then
      printf '\n%s\n' "$SIGNER_ENTRY" >> "$SIGNERS_FILE"
      echo "::step::Public key auto-registered in $SIGNERS_FILE (commit & PR to activate self-update)"
    else
      echo "::step::Public key already registered in $SIGNERS_FILE"
    fi
  else
    echo "Allowed signers line:"
    echo "  $SIGNER_ENTRY"
  fi
fi

# 2. Cross-compile 5 platforms (matching selfupdate.Updater.AssetName: <repo>-<ver>-<os>-<arch>[.exe])
DIST_DIR="dist/$VERSION"
rm -rf "$DIST_DIR"
mkdir -p "$DIST_DIR"
# Dosya adı ÇALIŞMA KLASÖRÜNÜN adından türetilmez: kanal sürümleri izole bir klasörde (gitarc-release-channel-<id>) koşar ve adı dosyalara sızardı.
BIN_PREFIX="${GITARC_BIN_PREFIX:-gitarc}"

if [ -f "go.mod" ]; then
  for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
    GOOS="${target%/*}"
    GOARCH="${target#*/}"
    EXT=""
    if [ "$GOOS" = "windows" ]; then EXT=".exe"; fi
    OUT="$DIST_DIR/${BIN_PREFIX}-${BARE_VER}-${GOOS}-${GOARCH}${EXT}"
    CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath -ldflags "-s -w -X gitarc/internal/gitengine.AppVersion=${BARE_VER}" -o "$OUT" .
    ssh-keygen -Y sign -f "$KEY_PATH" -n "$NAMESPACE" "$OUT" >/dev/null 2>&1
  done
  echo "::step::5 platform binaries built & signed with ssh-keygen ($NAMESPACE)"
else
  OUT="$DIST_DIR/${BIN_PREFIX}-${BARE_VER}.txt"
  echo "$VERSION" > "$OUT"
  ssh-keygen -Y sign -f "$KEY_PATH" -n "$NAMESPACE" "$OUT" >/dev/null 2>&1
  echo "::step::Artifact built & signed ($OUT)"
fi

# 3. Checksums
(cd "$DIST_DIR" && shasum -a 256 * > SHA256SUMS.txt)
echo "::step::SHA256SUMS.txt generated"

if [ "$IS_DRY" = "true" ]; then
  echo "::step::Dry-run complete (signed artifacts ready in $DIST_DIR, nothing pushed)"
  exit 0
fi

git tag -a "$VERSION" -m "Release $VERSION"
git push origin "$VERSION"
if command -v gh >/dev/null 2>&1; then
  # Taslak (--draft) aç: Desktop Packages (macOS/Windows/Linux) yüklemeyi bitirince otomatik yayına alır.
  # Pre-release etiketlerinde (örn. v0.10.16-beta.1) --prerelease ile açılır, Stable kanalını etkilemez.
  # CI yarışına karşı release zaten varsa doğrudan upload --clobber kullanılır.
  if gh release view "$VERSION" >/dev/null 2>&1; then
    gh release upload "$VERSION" "$DIST_DIR/"* --clobber
    case "$VERSION" in
      *-*) gh release edit "$VERSION" --prerelease --latest=false >/dev/null 2>&1 || true ;;
    esac
    echo "::step::Existing GitHub Release $VERSION updated with signed 5-platform binaries"
  else
    case "$VERSION" in
      *-*) gh release create "$VERSION" "$DIST_DIR/"* --title "$VERSION" --notes "${GITARC_RELEASE_NOTES:-Release $VERSION}" --draft --prerelease || gh release upload "$VERSION" "$DIST_DIR/"* --clobber ;;
      *)   gh release create "$VERSION" "$DIST_DIR/"* --title "$VERSION" --notes "${GITARC_RELEASE_NOTES:-Release $VERSION}" --draft || gh release upload "$VERSION" "$DIST_DIR/"* --clobber ;;
    esac
    echo "::step::GitHub Release $VERSION draft created with signed 5-platform binaries (publishes when Desktop CI finishes)"
  fi
else
  echo "::step::Tag $VERSION pushed (gh CLI not found; upload $DIST_DIR manually)"
fi
