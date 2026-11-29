#!/usr/bin/env bash
# install-chezmoi.sh — container-only helper: install a checksummed chezmoi.
set -eu

# shellcheck source=install-tool.sh
. "$(dirname "$0")/install-tool.sh"

TARBALL="${TMPDIR:-/tmp}/chezmoi.tar.gz"
trap 'rm -f "$TARBALL"' EXIT

install_chezmoi() {
	local install_dir=${CHEZMOI_INSTALL_DIR:-/usr/local/bin}
	: "${CHEZMOI_VERSION:?CHEZMOI_VERSION must be set}"
	: "${CHEZMOI_SHA256:?CHEZMOI_SHA256 must match the pinned tarball}"

	fetch_verified_tarball \
		"https://github.com/twpayne/chezmoi/releases/download/v${CHEZMOI_VERSION}/chezmoi_${CHEZMOI_VERSION}_linux_amd64.tar.gz" \
		"$CHEZMOI_SHA256" "$TARBALL"
	extract_member "$TARBALL" "$install_dir" chezmoi
	"${install_dir}/chezmoi" --version
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
	install_chezmoi "$@"
fi
