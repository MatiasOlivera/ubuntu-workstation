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

export DOTFILES_DIR="$SCRIPT_DIR/../dotfiles"

# ponytail: SECONDS wall-clock per step, no external profiler.
install_start=$SECONDS
source "$SCRIPT_DIR/shared/steps.sh"
if [[ -n ${OBSERVABILITY_RECORD_DIR:-} ]]; then
	source "$SCRIPT_DIR/shared/observability.sh"
	observability_init "${OBSERVABILITY_RUN_ID:-unknown}" "${OBSERVABILITY_COLLECTOR:-}" ||
		printf 'warning: e2e observability initialization failed\n' >&2
	observability_phase_begin install.sh
fi

source "$APPLICATION_DIR/chezmoi/chezmoi.sh"

source "$APPLICATION_DIR/anythingllm/anythingllm.sh"

source "$APPLICATION_DIR/uv/uv.sh"
source "$APPLICATION_DIR/pnpm/pnpm.sh"
source "$APPLICATION_DIR/bun/bun.sh"
source "$APPLICATION_DIR/opencode/opencode.sh"
source "$APPLICATION_DIR/bitwarden-cli/bitwarden-cli.sh"

# Essentials
step install_make "$SCRIPT_DIR/../uw" app install make
step install_curl "$SCRIPT_DIR/../uw" app install curl
step install_chezmoi
UW_FLATHUB_STATE_FILE="$(mktemp "${TMPDIR:-/tmp}/uw-flathub.XXXXXX")"
printf '1' >"$UW_FLATHUB_STATE_FILE"
step register_flathub "$SCRIPT_DIR/../uw" register flathub
FLATHUB_AVAILABLE="$(cat "$UW_FLATHUB_STATE_FILE")"
export FLATHUB_AVAILABLE
rm -f "$UW_FLATHUB_STATE_FILE"
step install_flatpak "$SCRIPT_DIR/../uw" app install flatpak
step install_pulseaudio_utils "$SCRIPT_DIR/../uw" app install pulseaudio-utils
step install_fuse "$SCRIPT_DIR/../uw" app install fuse
step install_synaptic "$SCRIPT_DIR/../uw" app install synaptic
step install_pip "$SCRIPT_DIR/../uw" app install pip
step install_pipx "$SCRIPT_DIR/../uw" app install pipx
step install_keyring "$SCRIPT_DIR/../uw" app install keyring

# Repositories (apt sources only, no installs, no apt update)
step register_fsearch "$SCRIPT_DIR/../uw" register fsearch
step register_spotify "$SCRIPT_DIR/../uw" register spotify
step register_chrome "$SCRIPT_DIR/../uw" register chrome
step register_cursor "$SCRIPT_DIR/../uw" register cursor
step register_vscode "$SCRIPT_DIR/../uw" register vscode
step register_docker "$SCRIPT_DIR/../uw" register docker
step register_beekeeper_studio "$SCRIPT_DIR/../uw" register beekeeper-studio
step register_github_cli "$SCRIPT_DIR/../uw" register github-cli

# Single update covering all repositories above.
step apt_update sudo apt update

# Desktop Apps
step install_timeshift "$SCRIPT_DIR/../uw" app install timeshift
step install_fsearch "$SCRIPT_DIR/../uw" app install fsearch
step install_chrome "$SCRIPT_DIR/../uw" app install chrome
step install_discord "$SCRIPT_DIR/../uw" app install discord
step install_obs "$SCRIPT_DIR/../uw" app install obs
step install_obs_plugins "$SCRIPT_DIR/../uw" app install obs-plugins
step install_obsidian "$SCRIPT_DIR/../uw" app install obsidian
step install_anythingllm
step install_spotify "$SCRIPT_DIR/../uw" app install spotify
step install_handy "$SCRIPT_DIR/../uw" app install handy
step apply_handy "$SCRIPT_DIR/../uw" app apply handy
step install_orca "$SCRIPT_DIR/../uw" app install orca
step install_gnome_browser_connector "$SCRIPT_DIR/../uw" app install gnome-browser-connector
step install_deja_vu "$SCRIPT_DIR/../uw" app install deja-vu
step apply_deja_vu "$SCRIPT_DIR/../uw" app apply deja-vu

# Development
step install_git "$SCRIPT_DIR/../uw" app install git
step install_github_cli "$SCRIPT_DIR/../uw" app install github-cli
step install_cursor_cli "$SCRIPT_DIR/../uw" app install cursor-cli
step install_cursor_ide "$SCRIPT_DIR/../uw" app install cursor-ide
step install_gitkraken "$SCRIPT_DIR/../uw" app install gitkraken
step install_vscode "$SCRIPT_DIR/../uw" app install vscode
step install_fonts "$SCRIPT_DIR/../uw" app install fonts
step install_docker "$SCRIPT_DIR/../uw" app install docker
step install_docker_compose "$SCRIPT_DIR/../uw" app install docker-compose
step install_sbx "$SCRIPT_DIR/../uw" app install sbx
step install_postman "$SCRIPT_DIR/../uw" app install postman
step install_beekeeper_studio "$SCRIPT_DIR/../uw" app install beekeeper-studio
step install_zsh "$SCRIPT_DIR/../uw" app install zsh
step apply_zsh "$SCRIPT_DIR/../uw" app apply zsh
step install_zoxide "$SCRIPT_DIR/../uw" app install zoxide
step install_uv
step install_pnpm
step install_bun
step install_opencode
step install_ghostty "$SCRIPT_DIR/../uw" app install ghostty
step apply_ghostty "$SCRIPT_DIR/../uw" app apply ghostty
step install_ollama "$SCRIPT_DIR/../uw" app install ollama
step install_homebrew "$SCRIPT_DIR/../uw" app install homebrew
step install_bitwarden_cli
step install_copilot "$SCRIPT_DIR/../uw" app install copilot

step apply_git_identity "$SCRIPT_DIR/../uw" task apply git-identity
step apply_dotfiles "$SCRIPT_DIR/../uw" task apply dotfiles

# Interactive when secrets are missing, silent skip otherwise; never fails
# a non-interactive run (reports pending and exits 0).
advisory_step apply_credential_sync "$SCRIPT_DIR/../uw" task apply credential-sync

step report "$SCRIPT_DIR/../uw" report

printf '[+%ds] install.sh total\n' "$((SECONDS - install_start))"
phase_status=0
[[ ${#FAILED_STEPS[@]} -gt 0 ]] && phase_status=1
observability_phase_end "$phase_status"
report_failed_steps || exit 1