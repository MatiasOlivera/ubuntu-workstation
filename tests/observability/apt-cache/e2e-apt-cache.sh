#!/usr/bin/env bash
# e2e-apt-cache.sh — apt-cacher-ng cache lifecycle for e2e VM runs.
#
# Subcommands:
#   start        Start the cache container (unless E2E_APT_CACHE=0); echo the
#                host IP the VM should use, or nothing on failure/disabled.
#   stop         Stop and remove the cache container (idempotent).
#   cloud-init <ip>  Write cloud-init user-data configuring the apt proxy to a
#                temp file; echo its path (or nothing if no IP given).
#
# Intended to be called by tests/e2e-test.sh; keeps cache orchestration out of
# the e2e phase flow (single responsibility).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"
START="$SCRIPT_DIR/start-apt-cache.sh"
STOP="$SCRIPT_DIR/stop-apt-cache.sh"
PORT=3142

cmd=${1:-}
shift || true

case "$cmd" in
	start)
		if [[ ${E2E_APT_CACHE:-1} -ne 1 ]]; then
			exit 0
		fi
		bash "$START" 2>/dev/null
		;;
	stop)
		bash "$STOP" >/dev/null 2>&1 || true
		;;
	cloud-init)
		ip=${1:-}
		if [[ -z $ip ]]; then
			exit 0
		fi
		file="$(mktemp "$HOME/ubuntu-workstation-cloud-init.XXXXXX.yaml")"
		cat > "$file" <<EOF
#cloud-config
write_files:
  - path: /etc/apt/apt.conf.d/99apt-cache
    content: |
      Acquire::http::Proxy "http://${ip}:${PORT}";
EOF
		echo "$file"
		;;
	*)
		echo "usage: $0 {start|stop|cloud-init <ip>}" >&2
		exit 2
		;;
esac
