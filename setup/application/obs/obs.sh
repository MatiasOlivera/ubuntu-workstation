#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_obs() {
	local installed_ver
	if installed_ver="$(obs_version 2>/dev/null)"; then
		printf 'skip: obs already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo flatpak install flathub -y com.obsproject.Studio
}

obs_version() {
	flatpak info com.obsproject.Studio 2>/dev/null | grep -i "Version:" | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
