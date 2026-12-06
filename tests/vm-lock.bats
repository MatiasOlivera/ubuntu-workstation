#!/usr/bin/env bats
#
# vm-lock.bats — hermetic checks for tests/vm-lock.sh. No Multipass or network.

# Positional parameters in bash -c strings expand inside that shell, not here.
# shellcheck disable=SC2016

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
SRC="$ROOT/tests/vm-lock.sh"

start_holder() {
	ready="$TMP/ready"
	release="$TMP/release"
	bash -c '
		src=$1; vm=$2; ready=$3; release=$4
		source "$src" || exit 9
		vm_lock_acquire "$vm" || exit 8
		: > "$ready"
		for ((i = 0; i < 100; i++)); do
			[[ -e $release ]] && exit 0
			sleep 0.05
		done
		exit 7
	' _ "$SRC" "$VM" "$ready" "$release" &
	holder=$!

	for ((i = 0; i < 100; i++)); do
		[[ -e $ready ]] && break
		sleep 0.05
	done
}

setup() {
	TMP="$(mktemp -d "${TMPDIR:-/tmp}/vm-lock-test.XXXXXX")"
	holder=
	export TMPDIR="$TMP"
	mkdir -p "$TMP/no-flock"

	VM="one-run-per-vm-$$"
	OTHER_VM="other-worktree-$$"
}

teardown() {
	[[ -n $holder ]] && kill "$holder" 2>/dev/null || true
	rm -rf "$TMP"
}

@test 'sourcing the lock helper has no CLI side effects' {
	run bash -c 'source "$1"' _ "$SRC"
	if [[ $status -ne 0 || -n $output ]]; then
		printf 'FAIL: source has no side effects (out=%s)\n' "$output" >&2
		return 1
	fi
}

@test 'the first run acquires the VM' {
	start_holder
	if [[ ! -e $ready ]]; then
		printf 'FAIL: first run acquires the VM\n' >&2
		return 1
	fi
}

@test 'a second run against the same VM is rejected with a VM-naming message' {
	start_holder
	run bash -c 'source "$1"; vm_lock_acquire "$2"' _ "$SRC" "$VM"
	if [[ $status -eq 0 ]]; then
		printf 'FAIL: second run is rejected (rc=0)\n' >&2
		return 1
	fi
	if [[ $output != *"$VM"* ]]; then
		printf 'FAIL: second run is rejected with a VM-naming message (out=%s)\n' "$output" >&2
		return 1
	fi
}

@test 'a different VM can be acquired while one is held' {
	start_holder
	run bash -c 'source "$1"; vm_lock_acquire "$2"' _ "$SRC" "$OTHER_VM"
	if [[ $status -ne 0 ]]; then
		printf 'FAIL: a different VM can be acquired while one is held\n' >&2
		return 1
	fi
}

@test 'a missing lock facility fails closed with a message' {
	start_holder
	run env PATH="$TMP/no-flock" /bin/bash -c 'source "$1"; vm_lock_acquire "$2"' _ "$SRC" "$VM"
	if [[ $status -eq 0 ]]; then
		printf 'FAIL: missing lock facility fails closed (rc=0)\n' >&2
		return 1
	fi
	if [[ $output != *flock* ]]; then
		printf 'FAIL: missing lock facility fails closed with a message\n' >&2
		return 1
	fi
}

@test 'the holder exits cleanly when released' {
	start_holder
	: > "$release"
	wait "$holder"
	holder_rc=$?
	holder=
	if [[ $holder_rc -ne 0 ]]; then
		printf 'FAIL: holder exits cleanly (rc=%s)\n' "$holder_rc" >&2
		return 1
	fi
}

@test 'a later run can use the VM without manual cleanup' {
	start_holder
	: > "$release"
	wait "$holder"
	holder=
	run bash -c 'source "$1"; vm_lock_acquire "$2"' _ "$SRC" "$VM"
	if [[ $status -ne 0 ]]; then
		printf 'FAIL: a later run can use the VM without manual cleanup\n' >&2
		return 1
	fi
}
