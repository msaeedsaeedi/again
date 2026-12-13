#!/bin/sh
# Installs the again binary from a GitHub release and checks its SHA-256.
#
#   curl -fsSL https://raw.githubusercontent.com/msaeedsaeedi/again/master/scripts/install.sh | sh
#
# Environment:
#   AGAIN_VERSION  release to install, such as 1.0.0 (default: latest)
#   AGAIN_PREFIX   install directory (default: /usr/local/bin, or ~/.local/bin without write access)
#   AGAIN_BASE_URL base URL holding the release files (testing and mirrors)
set -eu

REPO="msaeedsaeedi/again"

fail() {
	echo "install.sh: $*" >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || fail "missing required command: $1"
}

need uname
need mkdir
need chmod

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
linux | darwin) ;;
*) fail "unsupported operating system: $os (see https://github.com/$REPO#installation)" ;;
esac

arch=$(uname -m)
case "$arch" in
x86_64 | amd64) arch=amd64 ;;
arm64 | aarch64) arch=arm64 ;;
*) fail "unsupported architecture: $arch" ;;
esac

if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -qO "$2" "$1"; }
else
	fail "need curl or wget"
fi

if command -v sha256sum >/dev/null 2>&1; then
	sha256() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
	sha256() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
	fail "need sha256sum or shasum to verify the download"
fi

version="${AGAIN_VERSION:-}"
if [ -z "$version" ]; then
	# The latest release tag, without the leading "v".
	version=$(fetch "https://api.github.com/repos/$REPO/releases/latest" /dev/stdout 2>/dev/null |
		sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n 1)
	[ -n "$version" ] || fail "could not find the latest release; set AGAIN_VERSION"
fi
version="${version#v}"

base="${AGAIN_BASE_URL:-https://github.com/$REPO/releases/download/v$version}"
asset="again-v$version-$os-$arch"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Downloading again $version for $os/$arch"
fetch "$base/$asset" "$tmp/again" || fail "download failed: $base/$asset"
fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS" || fail "download failed: $base/SHA256SUMS"

expected=$(grep " $asset\$" "$tmp/SHA256SUMS" | cut -d' ' -f1)
[ -n "$expected" ] || fail "$asset is not listed in SHA256SUMS"
actual=$(sha256 "$tmp/again")
[ "$expected" = "$actual" ] || fail "checksum mismatch for $asset (expected $expected, got $actual)"

if [ -n "${AGAIN_PREFIX:-}" ]; then
	prefix="$AGAIN_PREFIX"
elif [ -w /usr/local/bin ]; then
	prefix=/usr/local/bin
else
	prefix="$HOME/.local/bin"
fi

mkdir -p "$prefix" || fail "cannot create $prefix"
chmod 755 "$tmp/again"
mv "$tmp/again" "$prefix/again" 2>/dev/null || cp "$tmp/again" "$prefix/again" || fail "cannot write to $prefix"

echo "Installed again $version to $prefix/again"
case ":$PATH:" in
*":$prefix:"*) ;;
*) echo "Note: $prefix is not on your PATH." ;;
esac
