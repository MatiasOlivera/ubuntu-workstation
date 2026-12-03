#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_oh_my_zsh_theme() {
    local installed_ver
    if installed_ver="$(oh_my_zsh_theme_version 2>/dev/null)"; then
        printf 'skip: powerlevel10k already installed (%s)\n' "$installed_ver"
        return 0
    fi
    git_clone_with_retry https://github.com/romkatv/powerlevel10k.git \
        "${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/themes/powerlevel10k" --depth=1
}

oh_my_zsh_theme_version() {
    [ -d "${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/themes/powerlevel10k" ] && echo present
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
