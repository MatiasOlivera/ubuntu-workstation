#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_fonts_firacode() {
	if dpkg-query -W -f='${Status}' fonts-firacode 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: fonts-firacode already installed\n'
		return 0
	fi
	sudo apt install -y fonts-firacode
}

fonts_firacode_version() {
	dpkg-query -W -f='${Version}' fonts-firacode 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
