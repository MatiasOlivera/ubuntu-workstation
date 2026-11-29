#!/usr/bin/env bats
#
# vm-cleanup.bats — hermetic checks for the Orca archive hook.
# multipass and notify-send are stubbed; no VM, notification or network.

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
SRC="$ROOT/scripts/cleanup-worktree-vm.sh"

run_hook() {
	local out=$1
	shift
	run --separate-stderr env "$@" bash "$SRC"
	printf '%s\n' "$output" > "$out"
	printf '%s\n' "$stderr" > "$out.err"
}

setup() {
	if [[ ! -f $SRC ]]; then
		printf 'FAIL: %s missing (red state: no archive hook script)\n' "$SRC" >&2
		exit 1
	fi

	T="$(mktemp -d "${TMPDIR:-/tmp}/vm-cleanup-test.XXXXXX")" || exit 1
	mkdir -p "$T/stubs" "$T/worktree/tests" "$T/outside" "$T/xdg"
	git init -q "$T/worktree"
	cp "$ROOT/tests/vm-name.sh" "$T/worktree/tests/vm-name.sh"

	cat > "$T/stubs/multipass" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/multipass-calls"
case "$1" in
list)
	[[ ${STUB_LIST_RC:-0} -ne 0 ]] && exit "$STUB_LIST_RC"
	printf 'Name State IPv4 Image\n'
	[[ -n ${STUB_VM:-} ]] && printf '%s Running 127.0.0.1 Ubuntu\n' "$STUB_VM"
	printf 'other-worktree Running 127.0.0.1 Ubuntu\n'
	;;
delete) exit "${STUB_DELETE_RC:-0}" ;;
esac
exit 0
EOF
	cat > "$T/stubs/notify-send" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/notify-calls"
exit 0
EOF
	chmod +x "$T/stubs/multipass" "$T/stubs/notify-send"

	export STUB_DIR="$T/stubs"
	export XDG_STATE_HOME="$T/xdg"
	export PATH="$STUB_DIR:$PATH"

	VM="$(bash "$ROOT/tests/vm-name.sh" "$T/worktree")"
	OTHER="other-worktree"
	LOG="$XDG_STATE_HOME/ubuntu-workstation/vm-cleanup-failures.log"

	: > "$STUB_DIR/multipass-calls"
}

teardown() {
	rm -rf "$T"
}

@test 'a successful hook exit means the worktree VM was purged' {
	run_hook "$T/success.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM"
	if [[ $status -ne 0 ]]; then
		printf 'FAIL: success: hook exits 0\n' >&2
		return 1
	fi
}

@test 'a successful hook deletes only the worktree VM' {
	run_hook "$T/success.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM"
	if ! grep -qF "delete -p $VM" "$STUB_DIR/multipass-calls"; then
		printf 'FAIL: success: deletes the worktree'"'"'s VM (%s)\n' "$(cat "$STUB_DIR/multipass-calls")" >&2
		return 1
	fi
}

@test 'a successful hook leaves other worktrees untouched' {
	run_hook "$T/success.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM"
	if grep -qF "$OTHER" "$STUB_DIR/multipass-calls"; then
		printf 'FAIL: success: other worktrees'"'"' VMs untouched\n' >&2
		return 1
	fi
}

@test 'successful hook output names the VM' {
	run_hook "$T/success.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM"
	if ! grep -qF "$VM" "$T/success.out"; then
		printf 'FAIL: success: output names the VM\n' >&2
		return 1
	fi
}

@test 'a successful hook writes no failure report' {
	run_hook "$T/success.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM"
	if [[ -f $LOG ]]; then
		printf 'FAIL: success: no failure report written\n' >&2
		return 1
	fi
}

@test 'an absent VM is a no-op that exits successfully' {
	run_hook "$T/absent.out" ORCA_WORKTREE_PATH="$T/worktree"
	if [[ $status -ne 0 ]]; then
		printf 'FAIL: absent VM: hook exits 0\n' >&2
		return 1
	fi
}

@test 'an absent VM triggers no delete' {
	run_hook "$T/absent.out" ORCA_WORKTREE_PATH="$T/worktree"
	if grep -q '^delete' "$STUB_DIR/multipass-calls"; then
		printf 'FAIL: absent VM: no delete attempted\n' >&2
		return 1
	fi
}

@test 'a failed delete does not block workspace deletion' {
	run_hook "$T/failed.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM" STUB_DELETE_RC=7
	if [[ $status -ne 0 ]]; then
		printf 'FAIL: failed delete: hook exits 0 so workspace deletion completes\n' >&2
		return 1
	fi
}

@test 'a failed delete warning names the VM' {
	run_hook "$T/failed.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM" STUB_DELETE_RC=7
	if ! grep -qF "$VM" "$T/failed.out.err"; then
		printf 'FAIL: failed delete: warning names the VM\n' >&2
		return 1
	fi
}

@test 'a failed delete is written to the durable report' {
	run_hook "$T/failed.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM" STUB_DELETE_RC=7
	if ! grep -qF "$VM" "$LOG" 2>/dev/null; then
		printf 'FAIL: failed delete: leftover VM written to report\n' >&2
		return 1
	fi
}

@test 'a failed delete raises a desktop notification naming the VM' {
	run_hook "$T/failed.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM" STUB_DELETE_RC=7
	if ! grep -qF "$VM" "$STUB_DIR/notify-calls" 2>/dev/null; then
		printf 'FAIL: failed delete: desktop notification names the VM\n' >&2
		return 1
	fi
}

@test 'an unavailable Multipass daemon does not fail the hook' {
	rm -f "$LOG"
	run_hook "$T/list-failed.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM" STUB_LIST_RC=5
	if [[ $status -ne 0 ]]; then
		printf 'FAIL: list failure: hook exits 0\n' >&2
		return 1
	fi
}

@test 'an unavailable Multipass daemon is reported as a leftover VM' {
	rm -f "$LOG"
	run_hook "$T/list-failed.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM" STUB_LIST_RC=5
	if ! grep -qF "$VM" "$T/list-failed.out.err" || ! grep -qF "$VM" "$LOG" 2>/dev/null; then
		printf 'FAIL: list failure: leftover VM reported\n' >&2
		return 1
	fi
}

@test 'an unavailable Multipass daemon triggers no delete' {
	rm -f "$LOG"
	run_hook "$T/list-failed.out" ORCA_WORKTREE_PATH="$T/worktree" STUB_VM="$VM" STUB_LIST_RC=5
	if grep -q '^delete' "$STUB_DIR/multipass-calls"; then
		printf 'FAIL: list failure: no delete attempted\n' >&2
		return 1
	fi
}

@test 'the current directory identifies the worktree with no path variable' {
	if ! (cd "$T/worktree" && env -u ORCA_WORKTREE_PATH STUB_VM="$VM" bash "$SRC") >/dev/null 2>&1; then
		printf 'FAIL: no path variable: current directory identifies the worktree\n' >&2
		return 1
	fi
}

@test 'the current directory targets the same VM' {
	(cd "$T/worktree" && env -u ORCA_WORKTREE_PATH STUB_VM="$VM" bash "$SRC") >/dev/null 2>&1 || true
	if ! grep -qF "delete -p $VM" "$STUB_DIR/multipass-calls"; then
		printf 'FAIL: no path variable: same VM is targeted\n' >&2
		return 1
	fi
}

@test 'an ambiguous worktree path is a no-op that exits successfully' {
	run_hook "$T/ambiguous.out" ORCA_WORKTREE_PATH="$T/outside" STUB_VM="$VM"
	if [[ $status -ne 0 ]]; then
		printf 'FAIL: ambiguous worktree: hook exits 0\n' >&2
		return 1
	fi
}

@test 'an ambiguous worktree path triggers no delete' {
	run_hook "$T/ambiguous.out" ORCA_WORKTREE_PATH="$T/outside" STUB_VM="$VM"
	if grep -q '^delete' "$STUB_DIR/multipass-calls"; then
		printf 'FAIL: ambiguous worktree: no delete attempted\n' >&2
		return 1
	fi
}

@test 'orca.yaml declares the archive hook' {
	if [[ ! -f $ROOT/orca.yaml ]] || ! grep -qF 'archive:' "$ROOT/orca.yaml" ||
		! grep -qF 'scripts/cleanup-worktree-vm.sh' "$ROOT/orca.yaml"; then
		printf 'FAIL: orca.yaml declares the archive hook\n' >&2
		return 1
	fi
}
