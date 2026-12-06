#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

FNM_BIN_DIR="$HOME/.local/share/fnm"
FNM_NODE_VERSION=24

install_node() {
	local installed_ver
	if installed_ver="$(node_version 2>/dev/null)"; then
		printf 'skip: node already installed (%s)\n' "$installed_ver"
		return 0
	fi
	# fnm binary dir is rc-file-only by default; needed for non-interactive shells
	export PATH="$FNM_BIN_DIR:$PATH"
	fnm install "$FNM_NODE_VERSION"
}

node_version() {
	local node_bin candidate
	node_bin="$(command -v node 2>/dev/null)"
	if [[ -z $node_bin ]]; then
		for candidate in "$FNM_BIN_DIR"/node-versions/*/installation/bin/node; do
			if [[ -x $candidate ]]; then
				node_bin=$candidate
				break
			fi
		done
	fi
	[[ -n $node_bin ]] || return 1
	"$node_bin" --version 2>/dev/null | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
