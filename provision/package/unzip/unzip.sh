#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_unzip() {
	if dpkg-query -W -f='${Status}' unzip 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: unzip already installed\n'
		return 0
	fi
	sudo apt install -y unzip
}

unzip_version() {
	dpkg-query -W -f='${Version}' unzip 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
