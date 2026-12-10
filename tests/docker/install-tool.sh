#!/usr/bin/env bash
# install-tool.sh — shared container-only functions for checksummed archives.
# Sourced by install-go.sh and install-chezmoi.sh; never executed on its own.

# Download a release archive and verify it against its published SHA-256.
fetch_verified_tarball() {
	local url=$1 sha256=$2 tarball=$3
	curl -fsSL -o "$tarball" "$url"
	echo "${sha256}  ${tarball}" | sha256sum -c -
}

# Extract one member of a verified archive into an install directory.
extract_member() {
	local tarball=$1 dest=$2 member=$3 strip=${4:-0}
	tar -xzf "$tarball" -C "$dest" --strip-components="$strip" "$member"
}
