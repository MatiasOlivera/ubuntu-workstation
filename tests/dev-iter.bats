#!/usr/bin/env bats
#
# dev-iter.bats — hermetic test for the development shortcut. Uses a temp
# git checkout and a stubbed Multipass; no VM, network or sudo is touched.

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
HELPER="$ROOT/tests/dev-iter.sh"

setup() {
	T="$(mktemp -d)" || { printf 'error: mktemp failed\n' >&2; exit 1; }
	REPO="$T/repo"
	LOG="$T/multipass.log"

	mkdir -p "$REPO/provision/application/example" "$T/state"
	printf '#!/usr/bin/env bash\n' > "$REPO/provision/application/example/foo.sh"
	printf '#!/usr/bin/env bash\n' > "$REPO/provision/application/example/baz.sh"
	git -C "$REPO" init -q
	git -C "$REPO" add provision
	git -C "$REPO" -c user.name=Test -c user.email=test@example.com commit -qm init

	printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >> "$MULTIPASS_LOG"\n' > "$T/multipass"
	chmod +x "$T/multipass"

	export UBUNTU_CONFIG_ROOT="$REPO" VM_NAME=stub-vm MULTIPASS="$T/multipass"
	export MULTIPASS_LOG="$LOG" XDG_STATE_HOME="$T/state"

	run bash "$HELPER" seed
	seed_status=$status
	seed_output=$output

	printf '#!/usr/bin/env bash\necho changed\n' > "$REPO/provision/application/example/foo.sh"
	run bash "$HELPER"
	run_status=$status
	run_output=$output
}

teardown() {
	rm -rf "$T"
}

@test 'seed records a baseline checksum' {
	if [[ $seed_status -ne 0 ]]; then
		printf 'seed output:\n' >&2
		printf '%s\n' "$seed_output" >&2
		printf 'FAIL: seed: failed\n' >&2
		return 1
	fi
	if [[ ! -s $T/state/ubuntu-workstation/dev-iter-stub-vm.sha ]]; then
		printf 'FAIL: seed: no baseline\n' >&2
		return 1
	fi
}

@test 'an iteration exits successfully' {
	if [[ $run_status -ne 0 ]]; then
		printf 'iteration output:\n' >&2
		printf '%s\n' "$run_output" >&2
		printf 'FAIL: iteration: non-zero status\n' >&2
		return 1
	fi
}

@test 'an iteration re-runs a changed script' {
	if ! grep -q 'foo.sh install' "$LOG"; then
		printf 'FAIL: iteration: changed script missing\n' >&2
		return 1
	fi
}

@test 'an iteration refreshes apt metadata' {
	if ! grep -q 'sudo apt update' "$LOG"; then
		printf 'FAIL: iteration: apt update missing\n' >&2
		return 1
	fi
}

@test 'an iteration runs the smoke check' {
	if ! grep -q 'which git docker zsh curl' "$LOG"; then
		printf 'FAIL: iteration: smoke check missing\n' >&2
		return 1
	fi
}

@test 'an iteration skips an unchanged script' {
	if grep -q 'baz.sh' "$LOG"; then
		printf 'FAIL: iteration: unchanged script re-run\n' >&2
		return 1
	fi
}

@test 'a second iteration is a no-op' {
	run bash "$HELPER"
	if [[ $status -ne 0 ]] || ! grep -q 'no changed setup scripts' <<<"$output"; then
		printf 'FAIL: iteration: expected no-op after run\n' >&2
		return 1
	fi
}
