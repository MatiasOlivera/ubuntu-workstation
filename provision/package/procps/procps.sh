#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_procps() {
	if dpkg-query -W -f='${Status}' procps 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: procps already installed\n'
		return 0
	fi
	sudo apt install -y procps
}

procps_version() {
	dpkg-query -W -f='${Version}' procps 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
