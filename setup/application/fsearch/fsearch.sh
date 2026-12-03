#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_fsearch() {
	local installed_ver
	if installed_ver="$(fsearch_version 2>/dev/null)"; then
		printf 'skip: fsearch already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo apt install -y fsearch
}

fsearch_version() {
	dpkg -s fsearch 2>/dev/null | grep "^Version:"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
