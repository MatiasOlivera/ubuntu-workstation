#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

FNM_BIN_DIR="$HOME/.local/share/fnm"
FNM_NODE_VERSION=24

apply_fnm() {
	# fnm binary dir is rc-file-only by default; needed for non-interactive shells
	export PATH="$FNM_BIN_DIR:$PATH"
	fnm default "$FNM_NODE_VERSION"
}

fnm_binary() {
	if [[ -x $FNM_BIN_DIR/fnm ]]; then
		printf '%s\n' "$FNM_BIN_DIR/fnm"
	else
		command -v fnm 2>/dev/null
	fi
}

fnm_guard() {
	local fnm_bin default_version
	fnm_bin="$(fnm_binary)"
	if [[ -z $fnm_bin ]]; then
		printf 'NOT VERIFIABLE\n'
		return 0
	fi
	default_version="$("$fnm_bin" default 2>/dev/null)"
	if [[ $default_version == *"$FNM_NODE_VERSION"* ]]; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
