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

APPLICATION_DIR="$SCRIPT_DIR/application"
source "$SCRIPT_DIR/shared/steps.sh"

if [[ -n ${OBSERVABILITY_RECORD_DIR:-} ]]; then
	source "$SCRIPT_DIR/shared/observability.sh"
	observability_init "${OBSERVABILITY_RUN_ID:-unknown}" "${OBSERVABILITY_COLLECTOR:-}" ||
		printf 'warning: e2e observability initialization failed\n' >&2
	observability_phase_begin post-install.sh
fi

# SKIP_UPGRADE=1 skips apt update and upgrade (fast path for test.sh --vm).
if [[ ${SKIP_UPGRADE:-0} != 1 ]]; then
  step apt_update sudo apt update
  step apt_upgrade sudo apt upgrade -y
fi

# ponytail: SECONDS wall-clock per step, no external profiler.
post_start=$SECONDS

source "$APPLICATION_DIR/oh-my-zsh/oh-my-zsh.sh"
source "$APPLICATION_DIR/oh-my-zsh-plugins/oh-my-zsh-plugins.sh"
source "$APPLICATION_DIR/powerlevel10k/powerlevel10k.sh"
source "$APPLICATION_DIR/antigravity-cli/antigravity-cli.sh"
source "$APPLICATION_DIR/fnm/fnm.sh"
source "$APPLICATION_DIR/node/node.sh"
source "$APPLICATION_DIR/fnm/fnm-config.sh"

# Development
step install_oh_my_zsh
step install_oh_my_zsh_plugins
step install_powerlevel10k
step install_antigravity_cli
step install_fnm
step install_node
step apply_fnm

step report bash "$SCRIPT_DIR/../reports/report.sh"

printf '[+%ds] post-install.sh total\n' "$((SECONDS - post_start))"
phase_status=0
[[ ${#FAILED_STEPS[@]} -gt 0 ]] && phase_status=1
observability_phase_end "$phase_status"
report_failed_steps || exit 1
