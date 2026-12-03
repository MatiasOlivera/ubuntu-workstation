#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_oh_my_zsh_plugins() {
    local base="${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/plugins"
    local installed_ver
    if installed_ver="$(oh_my_zsh_plugins_version 2>/dev/null)"; then
        printf 'skip: oh-my-zsh plugins already installed (%s)\n' "$installed_ver"
        return 0
    fi
    # zsh-autosuggestions
    [ -d "$base/zsh-autosuggestions" ] ||
        git_clone_with_retry https://github.com/zsh-users/zsh-autosuggestions "$base/zsh-autosuggestions" || return 1

    # zsh-syntax-highlighting
    [ -d "$base/zsh-syntax-highlighting" ] ||
        git_clone_with_retry https://github.com/zsh-users/zsh-syntax-highlighting "$base/zsh-syntax-highlighting" || return 1
}

oh_my_zsh_plugins_version() {
    [ -d "$HOME/.oh-my-zsh/custom/plugins/zsh-autosuggestions" ] && [ -d "$HOME/.oh-my-zsh/custom/plugins/zsh-syntax-highlighting" ] && echo present
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
