#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

FNM_NODE_VERSION=24

config_fnm() {
    # fnm binary dir is rc-file-only by default; needed for non-interactive shells
    export PATH="$HOME/.local/share/fnm:$PATH"
    fnm install "$FNM_NODE_VERSION"
    fnm default "$FNM_NODE_VERSION"
}

fnm_config_status() {
	command -v fnm >/dev/null 2>&1 || {
		printf 'NOT VERIFIABLE\n'
		return 0
	}
	local default_version
	default_version="$(fnm default 2>/dev/null)"
	if [[ $default_version == *"$FNM_NODE_VERSION"* ]]; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

node_version() {
    node --version 2>/dev/null | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
    dispatch_command "$@"
fi
