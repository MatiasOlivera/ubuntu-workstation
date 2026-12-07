#!/usr/bin/env bash
# [Architecture] Uses Facade
#
# test.sh — Docker static gate by default, plus Multipass e2e with --vm.
# Fail-closed: any failure exits 1.

UBUNTU_IMAGE="26.04"
SNAPSHOT="base"

RUN_VM=0
KEEP=0
REUSE=0

usage() {
	printf 'Usage: %s [--vm [--keep] [--reuse]]\n' "$0" >&2
}

while [[ $# -gt 0 ]]; do
	case $1 in
	--vm) RUN_VM=1 ;;
	--keep) KEEP=1 ;;
	--reuse) REUSE=1 ;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		usage
		exit 1
		;;
	esac
	shift
done

if [[ $KEEP -eq 1 || $REUSE -eq 1 ]] && [[ $RUN_VM -eq 0 ]]; then
	usage
	exit 1
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PROVISION_DIR="$ROOT/provision"
FAILURES=0

# shellcheck source=tests/vm-lock.sh
source "$ROOT/tests/vm-lock.sh"

VM_NAME=
if [[ $RUN_VM -eq 1 ]]; then
	VM_NAME="$(bash "$ROOT/tests/vm-name.sh" "$ROOT")"
	# Reject a contender before any VM work or static check runs.
	if ! vm_lock_acquire "$VM_NAME"; then
		exit 1
	fi
	printf 'e2e VM for this worktree: %s\n' "$VM_NAME"
fi

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	FAILURES=$((FAILURES + 1))
}

pass() {
	printf 'ok: %s\n' "$1"
}

# ponytail: SECONDS wall-clock only, no per-command profiling; use
# `systemd-analyze` in-VM if finer data is ever needed.
phase_start=0
phase_begin() {
	phase_start=$SECONDS
}
phase_end() {
	printf '[+%ds] %s\n' "$((SECONDS - phase_start))" "$1"
}

# Source the phase implementations.
# shellcheck source=tests/static-test.sh
source "$ROOT/tests/static-test.sh"
# shellcheck source=tests/e2e-test.sh
source "$ROOT/tests/e2e-test.sh"

# Phase 1 — static/functional checks (container by default, host when TESTS_IN_CONTAINER=1).
if [[ ${TESTS_IN_CONTAINER:-0} != 1 ]]; then
	if [[ $RUN_VM -eq 1 ]]; then
		if docker compose -f "$ROOT/tests/compose.yml" run --rm test; then
			pass "Docker test gate"
		else
			fail "Docker test gate"
		fi
	else
		exec docker compose -f "$ROOT/tests/compose.yml" run --rm test
	fi
elif [[ $RUN_VM -eq 1 ]]; then
	fail "Multipass e2e must be started outside the test container"
else
	run_static_checks
fi

# Phase 2 — Multipass e2e on a fresh Ubuntu VM (only with --vm).
# Skipped when Phase 1 failed: never boot a VM on a broken tree.
if [[ $RUN_VM -eq 1 && $FAILURES -eq 0 ]]; then
	run_e2e_phase
elif [[ $RUN_VM -eq 1 ]]; then
	printf 'skip: Multipass e2e (Phase 1 failed)\n'
fi

if [[ $FAILURES -gt 0 ]]; then
	printf '%d check(s) failed\n' "$FAILURES" >&2
	exit 1
fi
printf 'all checks passed\n'
