#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_util_linux_extra() {
	if dpkg-query -W -f='${Status}' util-linux-extra 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: util-linux-extra already installed\n'
		return 0
	fi
	sudo apt install -y util-linux-extra
}

util_linux_extra_version() {
	dpkg-query -W -f='${Version}' util-linux-extra 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
