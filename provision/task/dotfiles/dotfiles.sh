#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

apply_dotfiles() {
	local source_dir=${DOTFILES_DIR:-"$(dirname "${BASH_SOURCE[0]}")/../../../dotfiles"}
	chezmoi apply --force --source "$source_dir"
}

dotfiles_guard() {
	local source_dir=${DOTFILES_DIR:-"$(dirname "${BASH_SOURCE[0]}")/../../../dotfiles"}
	command -v chezmoi >/dev/null 2>&1 || {
		printf 'NOT VERIFIABLE\n'
		return 0
	}
	if chezmoi verify --source "$source_dir" >/dev/null 2>&1; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
