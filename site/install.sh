#!/bin/sh
# vidlet installer: downloads the latest release binary for this machine.
#   curl -fsSL https://vidlet.srlgpta.xyz/install.sh | sh
# Options (env): VIDLET_VERSION=v0.2.0  VIDLET_INSTALL_DIR=/usr/local/bin
set -eu

REPO="saral-gupta7/vidlet"
VERSION="${VIDLET_VERSION:-latest}"
DIR="${VIDLET_INSTALL_DIR:-$HOME/.local/bin}"

bold() { printf '\033[1m%s\033[0m\n' "$1"; }
info() { printf '  \033[38;2;255;77;109m›\033[0m %s\n' "$1"; }
fail() { printf '  \033[31m✗\033[0m %s\n' "$1" >&2; exit 1; }

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  darwin|linux) ;;
  *) fail "unsupported OS '$os' — grab a build from https://github.com/$REPO/releases" ;;
esac
arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "unsupported architecture '$arch'" ;;
esac

asset="vidlet_${os}_${arch}.tar.gz"
if [ "$VERSION" = latest ]; then
  url="https://github.com/$REPO/releases/latest/download/$asset"
else
  url="https://github.com/$REPO/releases/download/$VERSION/$asset"
fi

bold "Installing vidlet ($os/$arch)"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
info "downloading $url"
curl -fsSL "$url" -o "$tmp/$asset" || fail "download failed"
tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$DIR"
install -m 0755 "$tmp/vidlet" "$DIR/vidlet" 2>/dev/null || { cp "$tmp/vidlet" "$DIR/vidlet"; chmod 0755 "$DIR/vidlet"; }
info "installed to $DIR/vidlet"

case ":$PATH:" in
  *":$DIR:"*) ;;
  *) info "add $DIR to your PATH:  export PATH=\"$DIR:\$PATH\"" ;;
esac

missing=""
command -v yt-dlp >/dev/null 2>&1 || missing="$missing yt-dlp"
command -v ffmpeg >/dev/null 2>&1 || missing="$missing ffmpeg"
if [ -n "$missing" ]; then
  info "vidlet needs:$missing"
  if command -v brew >/dev/null 2>&1; then
    info "install with: brew install$missing deno"
  else
    info "see https://github.com/yt-dlp/yt-dlp#installation and https://ffmpeg.org/download.html"
  fi
fi
bold "Done. Run: vidlet"
