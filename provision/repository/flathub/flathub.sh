#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

register_flathub() {
	sudo flatpak remote-add --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
