#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_file() {
	if dpkg-query -W -f='${Status}' file 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: file already installed\n'
		return 0
	fi
	sudo apt install -y file
}

file_version() {
	dpkg-query -W -f='${Version}' file 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
