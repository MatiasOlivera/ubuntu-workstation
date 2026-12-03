#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_chrome() {
	local installed_ver
	if installed_ver="$(chrome_version 2>/dev/null)"; then
		printf 'skip: chrome already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo apt install -y google-chrome-stable
}

chrome_version() {
	if command -v google-chrome >/dev/null 2>&1; then
		google-chrome --version 2>/dev/null | head -n 1 | grep .
	elif command -v google-chrome-stable >/dev/null 2>&1; then
		google-chrome-stable --version 2>/dev/null | head -n 1 | grep .
	else
		return 1
	fi
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
