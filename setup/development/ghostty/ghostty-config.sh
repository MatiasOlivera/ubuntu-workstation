#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

GHOSTTY_TERMINAL=ghostty

config_ghostty() {
    # Set ghostty as the default terminal emulator
    # Open with shortcut `Ctrl + Alt + T`
    gsettings set org.gnome.desktop.default-applications.terminal exec "$GHOSTTY_TERMINAL"
}

ghostty_config_status() {
	command -v gsettings >/dev/null 2>&1 || {
		printf 'NOT VERIFIABLE\n'
		return 0
	}
	local current
	current="$(gsettings get org.gnome.desktop.default-applications.terminal exec 2>/dev/null)"
	if [[ $current == *"$GHOSTTY_TERMINAL"* ]]; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
