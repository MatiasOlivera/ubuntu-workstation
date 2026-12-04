#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_fontconfig() {
	if dpkg-query -W -f='${Status}' fontconfig 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: fontconfig already installed\n'
		return 0
	fi
	sudo apt install -y fontconfig
}

fontconfig_version() {
	dpkg-query -W -f='${Version}' fontconfig 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
