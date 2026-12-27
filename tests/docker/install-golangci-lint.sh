#!/usr/bin/env bash
# install-golangci-lint.sh — container-only helper: install a checksummed golangci-lint.
set -eu

# shellcheck source=install-tool.sh
. "$(dirname "$0")/install-tool.sh"

TARBALL="${TMPDIR:-/tmp}/golangci-lint.tar.gz"
trap 'rm -f "$TARBALL"' EXIT

install_golangci_lint() {
	local install_dir=${GOLANGCI_LINT_INSTALL_DIR:-/usr/local/bin}
	: "${GOLANGCI_LINT_VERSION:?GOLANGCI_LINT_VERSION must be set}"
	: "${GOLANGCI_LINT_SHA256:?GOLANGCI_LINT_SHA256 must match the pinned tarball}"

	# shortcut: linux/amd64 only, upgrade when CI runs on arm64
	fetch_verified_tarball \
		"https://github.com/golangci/golangci-lint/releases/download/v${GOLANGCI_LINT_VERSION}/golangci-lint-${GOLANGCI_LINT_VERSION}-linux-amd64.tar.gz" \
		"$GOLANGCI_LINT_SHA256" "$TARBALL"
	extract_member "$TARBALL" "$install_dir" \
		"golangci-lint-${GOLANGCI_LINT_VERSION}-linux-amd64/golangci-lint" 1
	"${install_dir}/golangci-lint" version
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
	install_golangci_lint "$@"
fi
