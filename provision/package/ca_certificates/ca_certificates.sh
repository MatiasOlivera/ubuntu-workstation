#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_ca_certificates() {
	if dpkg-query -W -f='${Status}' ca-certificates 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: ca-certificates already installed\n'
		return 0
	fi
	sudo apt install -y ca-certificates
}

ca_certificates_version() {
	dpkg-query -W -f='${Version}' ca-certificates 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
