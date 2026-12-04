#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_libglib2_0_bin() {
	if dpkg-query -W -f='${Status}' libglib2.0-bin 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: libglib2.0-bin already installed\n'
		return 0
	fi
	sudo apt install -y libglib2.0-bin
}

libglib2_0_bin_version() {
	dpkg-query -W -f='${Version}' libglib2.0-bin 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
