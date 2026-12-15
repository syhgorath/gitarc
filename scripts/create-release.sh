#!/bin/sh
# Reusable signed release script for GitArc (and any Go/CLI repository).
# Driven by GitArc Release Studio via environment variables:
#   GITARC_RELEASE_VERSION  e.g. v0.10.1
#   SIGN_KEY_PATH           local private key path (NEVER stored inside the repo)
#   GENERATE_KEY            "true" to generate an Ed25519 key pair if missing
#   DRY_RUN                 "true" to build & sign locally into dist/ without pushing/uploading
set -eu

VERSION="${GITARC_RELEASE_VERSION:-${1:-}}"
if [ -z "$VERSION" ]; then
  echo "error: release version required (e.g. v0.10.1)" >&2
  exit 1
fi

KEY_PATH="${SIGN_KEY_PATH:-$HOME/.config/gitarc/release_ed25519.pem}"
KEY_PATH="$(echo "$KEY_PATH" | sed "s|^~|$HOME|")"
PUB_PATH="${KEY_PATH}.pub"
GEN_KEY="${GENERATE_KEY:-true}"
IS_DRY="${DRY_RUN:-true}"

echo "::step::Version $VERSION verified"

# 1. Ensure signing key exists locally (private key stays strictly outside the repo with 0600)
if [ ! -f "$KEY_PATH" ]; then
  if [ "$GEN_KEY" = "true" ]; then
    mkdir -p "$(dirname "$KEY_PATH")"
    openssl genpkey -algorithm ED25519 -out "$KEY_PATH" >/dev/null 2>&1
    chmod 600 "$KEY_PATH"
    openssl pkey -in "$KEY_PATH" -pubout -out "$PUB_PATH" >/dev/null 2>&1
    echo "::step::Ed25519 signing key generated ($PUB_PATH)"
  else
    echo "error: signing key not found at $KEY_PATH (enable GENERATE_KEY=true to create one)" >&2
    exit 1
  fi
else
  echo "::step::Existing signing key verified"
fi

# 2. Build artifact into dist/
DIST_DIR="dist/$VERSION"
mkdir -p "$DIST_DIR"
BIN_NAME="$(basename "$(pwd)" | tr '[:upper:]' '[:lower:]')"
if [ -f "go.mod" ]; then
  go build -o "$DIST_DIR/$BIN_NAME" .
  echo "::step::Binary built ($DIST_DIR/$BIN_NAME)"
else
  echo "$VERSION" > "$DIST_DIR/RELEASE_VERSION.txt"
  echo "::step::Artifact prepared ($DIST_DIR)"
fi

# 3. Checksums + Ed25519 signature
(cd "$DIST_DIR" && shasum -a 256 * > SHA256SUMS.txt)
openssl pkeyutl -sign -inkey "$KEY_PATH" -rawin -in "$DIST_DIR/SHA256SUMS.txt" -out "$DIST_DIR/SHA256SUMS.txt.sig"
echo "::step::SHA256SUMS.txt signed with Ed25519"

if [ "$IS_DRY" = "true" ]; then
  echo "::step::Dry-run complete (artifacts ready in $DIST_DIR, nothing pushed)"
  exit 0
fi

git tag -a "$VERSION" -m "Release $VERSION"
git push origin "$VERSION"
if command -v gh >/dev/null 2>&1; then
  gh release create "$VERSION" "$DIST_DIR/"* --title "$VERSION" --notes "${GITARC_RELEASE_NOTES:-Release $VERSION}"
  echo "::step::GitHub Release $VERSION published with signed artifacts"
else
  echo "::step::Tag $VERSION pushed (gh CLI not found; upload $DIST_DIR manually)"
fi
