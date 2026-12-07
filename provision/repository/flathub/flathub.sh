#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

register_flathub() {
	if ! sudo flatpak remote-add --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo 2>/dev/null; then
		printf 'skip: flathub unreachable (remote-add failed)\n'
		export FLATHUB_AVAILABLE=0
		return 0
	fi
	if ! flatpak remote-ls flathub >/dev/null 2>&1; then
		printf 'skip: flathub unreachable (no remote refs)\n'
		export FLATHUB_AVAILABLE=0
		return 0
	fi
	export FLATHUB_AVAILABLE=1
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
