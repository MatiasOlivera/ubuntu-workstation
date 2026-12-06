#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

# Asked once, stored in ~/.config/chezmoi/chezmoi.toml so re-runs never prompt.
# Non-interactive runs use CHEZMOI_NAME / CHEZMOI_EMAIL.
apply_git_identity() {
	local config_file="$HOME/.config/chezmoi/chezmoi.toml" name email
	[[ -f $config_file ]] && {
		printf 'skip: git identity already configured\n'
		return 0
	}
	name=${CHEZMOI_NAME:-}
	email=${CHEZMOI_EMAIL:-}
	[[ -z $name ]] && read -rp "Git name: " name
	[[ -z $email ]] && read -rp "Git email: " email
	mkdir -p "$HOME/.config/chezmoi" || return 1
	printf '[data]\n\tname = "%s"\n\temail = "%s"\n' \
		"${name//\"/\\\"}" "${email//\"/\\\"}" >"$config_file"
}

git_identity_guard() {
	command -v git >/dev/null 2>&1 || {
		printf 'NOT VERIFIABLE\n'
		return 0
	}
	if git config --global --get user.name >/dev/null 2>&1 &&
		git config --global --get user.email >/dev/null 2>&1; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
