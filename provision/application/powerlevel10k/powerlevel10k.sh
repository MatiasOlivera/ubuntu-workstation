#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_powerlevel10k() {
	local installed_ver
	if installed_ver="$(powerlevel10k_version 2>/dev/null)"; then
		printf 'skip: powerlevel10k already installed (%s)\n' "$installed_ver"
		return 0
	fi
	git_clone_with_retry https://github.com/romkatv/powerlevel10k.git \
		"${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/themes/powerlevel10k" --depth=1
}

powerlevel10k_version() {
	[ -d "${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/themes/powerlevel10k" ] && echo present
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
