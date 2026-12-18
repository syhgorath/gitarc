#!/bin/sh
# One-line Debian/Ubuntu installer for GitArc Desktop (.deb via apt).
# Usage: curl -fsSL https://raw.githubusercontent.com/syhgorath/gitarc/main/scripts/install-linux.sh | sh
set -eu

REPO="syhgorath/gitarc"
API_URL="https://api.github.com/repos/${REPO}/releases/latest"

echo "Checking latest GitArc release..."
TAG="$(curl -fsSL "$API_URL" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
if [ -z "$TAG" ]; then
  echo "error: could not determine latest release tag from GitHub" >&2
  exit 1
fi
VER="${TAG#v}"
DEB="GitArc_${VER}_amd64.deb"
URL="https://github.com/${REPO}/releases/download/${TAG}/${DEB}"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "Downloading ${DEB} (${TAG})..."
curl -fL "$URL" -o "${TMP}/${DEB}"

echo "Installing via apt (resolving WebKitGTK dependencies)..."
sudo apt-get update -qq
sudo apt-get install -y "${TMP}/${DEB}"

echo "✓ GitArc ${TAG} installed. Launch from your application menu or run 'gitarc-desktop'."
