#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_gnome_software_plugin_flatpak() {
	if dpkg-query -W -f='${Status}' gnome-software-plugin-flatpak 2>/dev/null | grep -q 'install ok installed'; then
		printf 'skip: gnome-software-plugin-flatpak already installed\n'
		return 0
	fi
	sudo apt install -y gnome-software-plugin-flatpak
}

gnome_software_plugin_flatpak_version() {
	dpkg-query -W -f='${Version}' gnome-software-plugin-flatpak 2>/dev/null
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
