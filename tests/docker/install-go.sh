#!/usr/bin/env bash
# install-go.sh — container-only helper: install the toolchain pinned in go.mod.
set -eu

# shellcheck source=install-tool.sh
. "$(dirname "$0")/install-tool.sh"

TARBALL="${TMPDIR:-/tmp}/go.tar.gz"
trap 'rm -f "$TARBALL"' EXIT

install_go() {
	local go_mod=${GO_MOD:-/tmp/go.mod}
	local install_dir=${GO_INSTALL_DIR:-/usr/local}
	local version
	: "${GO_SHA256:?GO_SHA256 must match the pinned tarball}"

	version="$(sed -n 's/^toolchain //p' "$go_mod")"
	if [[ -z "$version" ]]; then
		printf 'FAIL: no toolchain pin in %s\n' "$go_mod" >&2
		return 1
	fi

	# shortcut: linux/amd64 only, upgrade when CI runs on arm64
	fetch_verified_tarball \
		"https://go.dev/dl/${version}.linux-amd64.tar.gz" "$GO_SHA256" "$TARBALL"
	extract_member "$TARBALL" "$install_dir" go
	"${install_dir}/go/bin/go" version
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
	install_go "$@"
fi
