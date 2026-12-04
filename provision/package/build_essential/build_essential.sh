#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_build_essential() {
	if dpkg-query -W -f='${Status}' build-essential 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: build-essential already installed\n'
		return 0
	fi
	sudo apt install -y build-essential
}

build_essential_version() {
	dpkg-query -W -f='${Version}' build-essential 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
