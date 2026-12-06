#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_cursor_ide() {
	local installed_ver
	if installed_ver="$(cursor_ide_version 2>/dev/null)"; then
		printf 'skip: cursor already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo apt install -y cursor
}

cursor_ide_version() {
	dpkg -s cursor 2>/dev/null | grep "^Version:"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
