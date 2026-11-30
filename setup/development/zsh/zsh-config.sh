#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

DEFAULT_SHELL_NAME=zsh

config_zsh() {
    # make zsh the default shell
	sudo chsh -s "$(command -v "$DEFAULT_SHELL_NAME")" "$(id -un)"
}

zsh_config_status() {
	command -v getent >/dev/null 2>&1 || {
		printf 'NOT VERIFIABLE\n'
		return 0
	}
	local entry shell
	entry="$(getent passwd "$(id -un)" 2>/dev/null)"
	shell="${entry##*:}"
	if [[ $shell == *"/$DEFAULT_SHELL_NAME" ]]; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
