#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_beekeeper_studio() {
    local installed_ver
    if installed_ver="$(beekeeper_studio_version 2>/dev/null)"; then
        printf 'skip: beekeeper-studio already installed (%s)\n' "$installed_ver"
        return 0
    fi
    sudo apt install beekeeper-studio -y
}

beekeeper_studio_version() {
    dpkg -s beekeeper-studio 2>/dev/null | grep "^Version:"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
