#!/usr/bin/env bats
# post-install-apt.bats — hermetic test for the pre-step apt failure path.
# sudo is stubbed and FAIL_FAST stops at the first failing step, so no install
# step runs. No network, no apt, no host changes.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
SRC="$ROOT/provision/post-install.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/stubs" "$T/home"
	STUB_DIR="$T/stubs"
	export STUB_DIR

	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
[[ $* == *'apt update'* ]] && exit 7
exit 0
EOF
	chmod +x "$T/bin/sudo"

	run env PATH="$T/bin:$PATH" HOME="$T/home" FAIL_FAST=1 \
		bash "$SRC" 2>&1
	rc=$status
	combined=$output
}

teardown() {
	rm -rf "$T"
}

@test 'a failed apt update exits with its status' {
	[[ $rc -eq 7 ]] || diagnose "exit status (rc=$rc)"
}

@test 'a failed apt update is named as a failed step' {
	grep -qF 'FAILED: apt_update (status 7)' <<<"$combined" || diagnose "no failed-step line (out=$combined)"
}

@test 'apt upgrade does not run after the failed update' {
	! grep -qF 'apt upgrade' "$STUB_DIR/sudo-calls" || diagnose 'apt upgrade ran after the failed update'
}
