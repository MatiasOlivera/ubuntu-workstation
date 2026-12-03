#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_spotify() {
	local installed_ver
	if installed_ver="$(spotify_version 2>/dev/null)"; then
		printf 'skip: spotify already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo apt-get install -y spotify-client
}

spotify_version() {
	dpkg -s spotify-client 2>/dev/null | grep "^Version:"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
