#!/usr/bin/env bash
set -euo pipefail

REPO="toddsky04-alt/atompatch"
VERSION="${1:-latest}"
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported arch: $ARCH" >&2; exit 1 ;;
esac

if [ "$VERSION" = "latest" ]; then
  TAG="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | grep -m1 '"tag_name"' | cut -d'"' -f4)"
else
  TAG="$VERSION"
fi
VER="${TAG#v}"
URL="https://github.com/${REPO}/releases/download/${TAG}/atompatch_${VER}_${OS}_${ARCH}.tar.gz"
DEST="${ATOMPATCH_INSTALL_DIR:-/usr/local/bin}"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
echo "Downloading ${URL}..."
curl -fsSL "$URL" -o "${TMP}/atompatch.tar.gz"
tar -xzf "${TMP}/atompatch.tar.gz" -C "$TMP"
mkdir -p "$DEST"
install -m 0755 "${TMP}/atompatch" "${DEST}/atompatch"
echo "Installed atompatch ${TAG} to ${DEST}/atompatch"
