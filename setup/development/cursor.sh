#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../helpers/dispatcher.sh"
source "$(dirname "${BASH_SOURCE[0]}")/../helpers/remote-installer.sh"

install_cursor_cli() {
	local installed_ver
	if installed_ver="$(cursor_cli_version 2>/dev/null)"; then
		printf 'skip: cursor-cli already installed (%s)\n' "$installed_ver"
		return 0
	fi
	remote_install https://cursor.com/install bash
}

install_cursor() {
	local installed_ver
	if installed_ver="$(cursor_version 2>/dev/null)"; then
		printf 'skip: cursor already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo apt install -y cursor
}

cursor_cli_version() {
	if command -v cursor >/dev/null 2>&1; then
		cursor --version 2>/dev/null | head -n 1 | grep .
	elif command -v cursor-agent >/dev/null 2>&1; then
		cursor-agent --version 2>/dev/null | head -n 1 | grep .
	else
		return 1
	fi
}

cursor_version() {
	dpkg -s cursor 2>/dev/null | grep "^Version:"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
