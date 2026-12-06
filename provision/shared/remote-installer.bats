#!/usr/bin/env bats
# remote-installer.bats — hermetic tests for the shared remote installer runner.
# curl and the interpreter are stubs; TMPDIR is sandboxed. No network, no host changes.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
SRC="${REMOTE_INSTALLER_SRC:-$ROOT/provision/shared/remote-installer.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/tmp" "$T/stubs"
	STUB_DIR="$T/stubs"
	export STUB_DIR

	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/curl-calls"
out= prev=
for arg in "$@"; do
		[[ $prev == -o || $prev == --output ]] && out=$arg
	prev=$arg
done
[[ ${CURL_FAIL:-0} != 1 ]] || exit 22
[[ -n $out ]] || exit 2
printf 'fixture installer script\n' > "$out"
EOF

	cat > "$T/bin/installer" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/installer-calls"
cat "$1"
exit "${INSTALLER_RC:-0}"
EOF
	chmod +x "$T/bin/"*
}

teardown() {
	rm -rf "$T"
}

reset_case() {
	rm -f "$STUB_DIR/curl-calls" "$STUB_DIR/installer-calls"
}

run_install() {
	local curl_fail=${1:-0} installer_rc=${2:-0}
	reset_case
	run env PATH="$T/bin:$PATH" TMPDIR="$T/tmp" STUB_DIR="$STUB_DIR" \
		CURL_FAIL="$curl_fail" INSTALLER_RC="$installer_rc" \
		bash -c 'source "$(dirname "$1")/dispatcher.sh" && source "$1" && remote_install "https://example.test/install.sh" installer --flag value' \
		bash "$SRC" 2>&1
	rc=$status
	out=$output
}

tmp_empty() {
	[[ -z $(find "$T/tmp" -mindepth 1 -print -quit) ]]
}

@test 'a failed download never executes the installer and propagates curl status' {
	run_install 1 0
	[[ $rc -eq 22 && ! -e $STUB_DIR/installer-calls ]] && tmp_empty || diagnose "failed download (rc=$rc out=$out)"
}

@test 'a successful download runs the installer with the caller flags' {
	run_install 0 0
	[[ $rc -eq 0 ]] && grep -Fxq 'fixture installer script' <<<"$out" &&
		grep -q -- '--flag value' "$STUB_DIR/installer-calls" &&
		grep -qF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-calls" && tmp_empty ||
		diagnose "successful download (rc=$rc out=$out)"
}

@test 'an installer failure propagates to the step' {
	run_install 0 7
	[[ $rc -eq 7 ]] || diagnose "installer failure (rc=$rc out=$out)"
}

@test 'sourcing the helper writes nothing' {
	reset_case
	env PATH="$T/bin:$PATH" TMPDIR="$T/tmp" STUB_DIR="$STUB_DIR" \
		bash -c 'source "$1"' bash "$SRC" >"$T/source.out" 2>&1
	[[ ! -s $T/source.out && ! -e $STUB_DIR/curl-calls ]] || diagnose "source-only (out=$(cat "$T/source.out"))"
}
