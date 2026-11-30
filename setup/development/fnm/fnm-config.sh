#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

FNM_BIN_DIR="$HOME/.local/share/fnm"
FNM_NODE_VERSION=24

config_fnm() {
    # fnm binary dir is rc-file-only by default; needed for non-interactive shells
    export PATH="$FNM_BIN_DIR:$PATH"
    fnm install "$FNM_NODE_VERSION"
    fnm default "$FNM_NODE_VERSION"
}

fnm_binary() {
	if [[ -x $FNM_BIN_DIR/fnm ]]; then
		printf '%s\n' "$FNM_BIN_DIR/fnm"
	else
		command -v fnm 2>/dev/null
	fi
}

fnm_config_status() {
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
