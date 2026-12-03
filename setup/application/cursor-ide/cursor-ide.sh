#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_cursor() {
	local installed_ver
	if installed_ver="$(cursor_version 2>/dev/null)"; then
		printf 'skip: cursor already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo apt install -y cursor
}

cursor_version() {
	dpkg -s cursor 2>/dev/null | grep "^Version:"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
