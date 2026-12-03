#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_vscode() {
	local installed_ver
	if installed_ver="$(vscode_version 2>/dev/null)"; then
		printf 'skip: vscode already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo apt install -y code
}

vscode_version() {
	code --version 2>/dev/null | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
