#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_minisign() {
	if dpkg-query -W -f='${Status}' minisign 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: minisign already installed\n'
		return 0
	fi
	sudo apt install -y minisign
}

minisign_version() {
	dpkg-query -W -f='${Version}' minisign 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
