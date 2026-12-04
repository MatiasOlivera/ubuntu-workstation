#!/usr/bin/env bash
# [Architecture] Uses Template Method

if [[ ${UW_DEPENDENCIES_SATISFIED:-} != 1 ]]; then
	printf 'error: run the install phase through ./uw install; refresh the CLI with bash uw.sh if needed\n' >&2
	exit 1
fi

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

APPLICATION_DIR="$SCRIPT_DIR/application"

REPOSITORY_DIR="$SCRIPT_DIR/repository"
DOTFILES_DIR="$SCRIPT_DIR/../dotfiles"

# ponytail: SECONDS wall-clock per step, no external profiler.
install_start=$SECONDS
source "$SCRIPT_DIR/shared/steps.sh"
if [[ -n ${OBSERVABILITY_RECORD_DIR:-} ]]; then
	source "$SCRIPT_DIR/shared/observability.sh"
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

source "$APPLICATION_DIR/make/make.sh"
source "$APPLICATION_DIR/curl/curl.sh"
source "$APPLICATION_DIR/chezmoi/chezmoi.sh"
source "$APPLICATION_DIR/flatpak/flatpak.sh"
source "$APPLICATION_DIR/pulseaudio-utils/pulseaudio-utils.sh"
source "$APPLICATION_DIR/fuse/fuse.sh"
source "$APPLICATION_DIR/synaptic/synaptic.sh"
source "$APPLICATION_DIR/pip/pip.sh"
source "$APPLICATION_DIR/pipx/pipx.sh"
source "$APPLICATION_DIR/keyring/keyring.sh"

source "$APPLICATION_DIR/timeshift/timeshift.sh"
source "$APPLICATION_DIR/fsearch/fsearch.sh"
source "$APPLICATION_DIR/chrome/chrome.sh"
source "$APPLICATION_DIR/discord/discord.sh"
source "$APPLICATION_DIR/obs/obs.sh"
source "$APPLICATION_DIR/obs-plugins/obs-plugins.sh"
source "$APPLICATION_DIR/obsidian/obsidian.sh"
source "$APPLICATION_DIR/anythingllm/anythingllm.sh"
source "$APPLICATION_DIR/spotify/spotify.sh"
source "$APPLICATION_DIR/handy/handy.sh"
source "$APPLICATION_DIR/handy/handy-config.sh"
source "$APPLICATION_DIR/orca/orca.sh"
source "$APPLICATION_DIR/gnome-browser-connector/gnome-browser-connector.sh"
source "$APPLICATION_DIR/deja-vu/deja-vu.sh"

source "$APPLICATION_DIR/git/git.sh"
source "$APPLICATION_DIR/github-cli/github-cli.sh"
source "$APPLICATION_DIR/cursor-cli/cursor-cli.sh"
source "$APPLICATION_DIR/cursor-ide/cursor-ide.sh"
source "$APPLICATION_DIR/gitkraken/gitkraken.sh"
source "$APPLICATION_DIR/vscode/vscode.sh"
source "$APPLICATION_DIR/fonts/fonts.sh"
source "$APPLICATION_DIR/docker/docker.sh"
source "$APPLICATION_DIR/docker-compose/docker-compose.sh"
source "$APPLICATION_DIR/sbx/sbx.sh"
source "$APPLICATION_DIR/postman/postman.sh"
source "$APPLICATION_DIR/beekeeper-studio/beekeeper-studio.sh"
source "$APPLICATION_DIR/zsh/zsh.sh"
source "$APPLICATION_DIR/zsh/zsh-config.sh"
source "$APPLICATION_DIR/zoxide/zoxide.sh"
source "$APPLICATION_DIR/uv/uv.sh"
source "$APPLICATION_DIR/pnpm/pnpm.sh"
source "$APPLICATION_DIR/bun/bun.sh"
source "$APPLICATION_DIR/opencode/opencode.sh"
source "$APPLICATION_DIR/ghostty/ghostty.sh"
source "$APPLICATION_DIR/ghostty/ghostty-config.sh"
source "$APPLICATION_DIR/ollama/ollama.sh"
source "$APPLICATION_DIR/homebrew/homebrew.sh"
source "$APPLICATION_DIR/bitwarden-cli/bitwarden-cli.sh"
source "$APPLICATION_DIR/copilot/copilot.sh"
source "$SCRIPT_DIR/task/credential-sync/credential-sync.sh"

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
step install_obs_plugins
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
step install_docker_compose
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