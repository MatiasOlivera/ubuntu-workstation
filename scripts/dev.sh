#!/usr/bin/env bash
# dev.sh — named commands for the declared development environment.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CLI=${DEVCONTAINER:-devcontainer}

usage() {
	printf 'Usage: %s <config|check|compose|e2e> [vm-flags...]\n' "$0" >&2
}

case "${1:-}" in
config)
	exec "$CLI" read-configuration --workspace-folder "$ROOT"
	;;
check)
	"$CLI" up --workspace-folder "$ROOT"
	exec "$CLI" exec --workspace-folder "$ROOT" \
		bash -c 'TESTS_IN_CONTAINER=1 ./tests/test.sh && bash tests/docker/chezmoi-ignore-check.sh'
	;;
compose)
	exec docker compose -f "$ROOT/tests/compose.yml" run --rm test
	;;
e2e)
	shift
	exec bash "$ROOT/tests/test.sh" --vm "$@"
	;;
*)
	usage
	exit 1
	;;
esac
