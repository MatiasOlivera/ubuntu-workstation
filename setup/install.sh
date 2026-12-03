#!/usr/bin/env bash
# [Architecture] Uses Template Method

# Ask for sudo once up front and keep the timestamp alive for the whole run.
if ! sudo -n true 2>/dev/null; then
	if [[ ! -t 0 ]]; then
		printf 'error: sudo authentication required, run in an interactive terminal\n' >&2
		exit 1
	fi
	sudo -v || exit 1
fi
while true; do sudo -n true 2>/dev/null; sleep 50; kill -0 "$$" || exit; done >/dev/null 2>&1 &
SUDO_KEEPALIVE=$!
trap 'kill "$SUDO_KEEPALIVE" 2>/dev/null' EXIT

SCRIPT_DIR=$(dirname "$0")

ESSENTIALS_DIR="$SCRIPT_DIR/essentials"
DESKTOP_APPS_DIR="$SCRIPT_DIR/desktop-apps"
DEVELOPMENT_DIR="$SCRIPT_DIR/development"
REPOSITORY_DIR="$SCRIPT_DIR/repository"
DOTFILES_DIR="$SCRIPT_DIR/../dotfiles"

# ponytail: SECONDS wall-clock per step, no external profiler.
install_start=$SECONDS
source "$SCRIPT_DIR/helpers/steps.sh"
if [[ -n ${OBSERVABILITY_RECORD_DIR:-} ]]; then
	source "$SCRIPT_DIR/helpers/observability.sh"
	observability_init "${OBSERVABILITY_RUN_ID:-unknown}" "${OBSERVABILITY_COLLECTOR:-}" ||
		printf 'warning: e2e observability initialization failed\n' >&2
	observability_phase_begin install.sh
fi

source "$REPOSITORY_DIR/chrome/chrome.sh"
source "$REPOSITORY_DIR/cursor/cursor.sh"
source "$REPOSITORY_DIR/docker/docker.sh"
source "$REPOSITORY_DIR/fsearch/fsearch.sh"
source "$REPOSITORY_DIR/github-cli/github-cli.sh"
source "$REPOSITORY_DIR/spotify/spotify.sh"
source "$REPOSITORY_DIR/vscode/vscode.sh"
source "$REPOSITORY_DIR/beekeeper-studio/beekeeper-studio.sh"

source "$ESSENTIALS_DIR/make.sh"
source "$ESSENTIALS_DIR/curl.sh"
source "$ESSENTIALS_DIR/chezmoi.sh"
source "$ESSENTIALS_DIR/flatpak.sh"
source "$ESSENTIALS_DIR/pulseaudio-utils.sh"
source "$ESSENTIALS_DIR/fuse.sh"
source "$ESSENTIALS_DIR/synaptic.sh"
source "$ESSENTIALS_DIR/pip.sh"
source "$ESSENTIALS_DIR/pipx.sh"
source "$ESSENTIALS_DIR/keyring.sh"

source "$DESKTOP_APPS_DIR/timeshift.sh"
source "$DESKTOP_APPS_DIR/fsearch.sh"
source "$DESKTOP_APPS_DIR/chrome.sh"
source "$DESKTOP_APPS_DIR/discord.sh"
source "$DESKTOP_APPS_DIR/obs.sh"
source "$DESKTOP_APPS_DIR/obsidian.sh"
source "$DESKTOP_APPS_DIR/anythingllm.sh"
source "$DESKTOP_APPS_DIR/spotify.sh"
source "$DESKTOP_APPS_DIR/handy/handy.sh"
source "$DESKTOP_APPS_DIR/handy/handy-config.sh"
source "$DESKTOP_APPS_DIR/orca.sh"
source "$DESKTOP_APPS_DIR/gnome-extensions/gnome-browser-connector.sh"
source "$DESKTOP_APPS_DIR/gnome-extensions/deja-vu.sh"

source "$DEVELOPMENT_DIR/git.sh"
source "$DEVELOPMENT_DIR/github-cli.sh"
source "$DEVELOPMENT_DIR/cursor.sh"
source "$DEVELOPMENT_DIR/gitkraken.sh"
source "$DEVELOPMENT_DIR/vscode.sh"
source "$DEVELOPMENT_DIR/fonts.sh"
source "$DEVELOPMENT_DIR/docker.sh"
source "$DEVELOPMENT_DIR/sbx.sh"
source "$DEVELOPMENT_DIR/postman.sh"
source "$DEVELOPMENT_DIR/beekeeper-studio.sh"
source "$DEVELOPMENT_DIR/zsh/zsh.sh"
source "$DEVELOPMENT_DIR/zsh/zsh-config.sh"
source "$DEVELOPMENT_DIR/zoxide.sh"
source "$DEVELOPMENT_DIR/uv.sh"
source "$DEVELOPMENT_DIR/pnpm.sh"
source "$DEVELOPMENT_DIR/bun.sh"
source "$DEVELOPMENT_DIR/opencode.sh"
source "$DEVELOPMENT_DIR/ghostty/ghostty.sh"
source "$DEVELOPMENT_DIR/ghostty/ghostty-config.sh"
source "$DEVELOPMENT_DIR/ollama.sh"
source "$DEVELOPMENT_DIR/homebrew.sh"
source "$DEVELOPMENT_DIR/bitwarden-cli.sh"
source "$DEVELOPMENT_DIR/copilot.sh"
source "$SCRIPT_DIR/security/credential-sync.sh"

# Essentials
step install_make
step install_curl
step install_chezmoi
step install_flatpak
step install_pulseaudio_utils
step install_fuse
step install_synaptic
step install_pip
step install_pipx
step install_keyring

# Repositories (apt sources only, no installs, no apt update)
step install_fsearch_repository
step install_spotify_repository
step install_chrome_repository
step install_cursor_repository
step install_vscode_repository
step install_docker_repository
step install_beekeeper_studio_repository
step install_github_cli_repository

# Single update covering all repositories above.
step apt_update sudo apt update

# Desktop Apps
step install_timeshift
step install_fsearch
step install_chrome
step install_discord
step install_obs
step install_obsidian
step install_anythingllm
step install_spotify
step install_handy
step config_handy
step install_orca
step install_gnome_browser_connector
step install_deja_vu
step config_deja_vu

# Development
step install_git
step install_github_cli
step install_cursor_cli
step install_cursor
step install_gitkraken
step install_vscode
step install_fonts
step install_docker
step install_sbx
step install_postman
step install_beekeeper_studio
step install_zsh
step config_zsh
step install_zoxide
step install_uv
step install_pnpm
step install_bun
step install_opencode
step install_ghostty
step config_ghostty
step install_ollama
step install_homebrew
step install_bitwarden_cli
step install_copilot

# Dotfiles identity (git user.name/email). Asked once, stored in
# ~/.config/chezmoi/chezmoi.toml so re-runs never prompt again.
# Non-interactive: CHEZMOI_NAME / CHEZMOI_EMAIL.
CHEZMOI_CONFIG="$HOME/.config/chezmoi/chezmoi.toml"
if [[ ! -f $CHEZMOI_CONFIG ]]; then
	name=${CHEZMOI_NAME:-}
	email=${CHEZMOI_EMAIL:-}
	[[ -z $name ]] && read -rp "Git name: " name
	[[ -z $email ]] && read -rp "Git email: " email
	mkdir -p "$HOME/.config/chezmoi"
	printf '[data]\n\tname = "%s"\n\temail = "%s"\n' \
		"${name//\"/\\\"}" "${email//\"/\\\"}" >"$CHEZMOI_CONFIG"
fi

step chezmoi chezmoi apply --force --source "$DOTFILES_DIR"

# Interactive when secrets are missing, silent skip otherwise; never fails
# a non-interactive run (reports pending and exits 0).
advisory_step config_sync_credentials

step report bash "$SCRIPT_DIR/../reports/report.sh"

printf '[+%ds] install.sh total\n' "$((SECONDS - install_start))"
phase_status=0
[[ ${#FAILED_STEPS[@]} -gt 0 ]] && phase_status=1
observability_phase_end "$phase_status"
report_failed_steps || exit 1