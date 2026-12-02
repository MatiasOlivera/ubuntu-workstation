#!/usr/bin/env bash
# One-time bootstrap for the verified CLI. Safe to rerun from the same clone.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
BINARY="$ROOT/uw"
ASSET="uw-linux-amd64"
BASE="https://github.com/MatiasOlivera/ubuntu-workstation/releases/latest/download"

die() {
	printf 'uw: %s\n' "$1" >&2
	exit 1
}

if [[ -x "$BINARY" ]]; then
	printf 'uw: already installed at %s\n' "$BINARY"
	exit 0
fi

for cmd in curl sha256sum install mktemp; do
	command -v "$cmd" >/dev/null 2>&1 || die "$cmd is required to install uw"
done

tmp="$(mktemp -d "${TMPDIR:-/tmp}/uw-bootstrap.XXXXXX")" || die "cannot create a temporary directory"
trap 'rm -rf "$tmp"' EXIT

curl -fsSL "$BASE/$ASSET" -o "$tmp/$ASSET" || die "cannot download $ASSET"
curl -fsSL "$BASE/$ASSET.sha256" -o "$tmp/$ASSET.sha256" || die "cannot download $ASSET.sha256"
(cd "$tmp" && sha256sum -c "$ASSET.sha256") || die "checksum verification failed"

install -m 755 "$tmp/$ASSET" "$BINARY"
printf 'uw: installed %s\n' "$BINARY"
