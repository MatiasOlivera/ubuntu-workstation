#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_obs() {
	local installed_ver
	if installed_ver="$(obs_version 2>/dev/null)"; then
		printf 'skip: obs already installed (%s)\n' "$installed_ver"
		return 0
	fi
	[[ ${FLATHUB_AVAILABLE:-1} == 0 ]] && { printf 'skip: flathub unreachable\n'; return 0; }
	sudo flatpak install flathub -y com.obsproject.Studio || {
		printf 'skip: flathub unreachable\n'
		return 0
	}
}

obs_version() {
	flatpak info com.obsproject.Studio 2>/dev/null | grep -i "Version:" | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
