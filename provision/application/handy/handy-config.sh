#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

config_handy() {
    local installed_ver
    if installed_ver="$(handy_config_version 2>/dev/null)"; then
        printf 'skip: ydotool already installed (%s)\n' "$installed_ver"
    else
        printf 'error: ydotool is required; refresh the CLI with bash uw.sh\n' >&2
        return 1
    fi
    sudo usermod -aG input "$USER"
    systemctl --user enable --now ydotool
}

handy_config_guard() {
	if ! id -nG "$USER" 2>/dev/null | grep -qw input; then
		printf 'MISSING\n'
		return 0
	fi
	if [[ -z ${XDG_RUNTIME_DIR:-} ]] || ! command -v systemctl >/dev/null 2>&1; then
		printf 'NOT VERIFIABLE\n'
		return 0
	fi
	if [[ $(systemctl --user is-enabled ydotool 2>/dev/null) == enabled ]]; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

handy_config_version() {
    command -v ydotool
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
