#!/usr/bin/env bats
#
# wrapper.bats — hermetic tests for the e2e observability host wrapper.
# multipass and curl are stubbed; no VM, network or system changes.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
WRAPPER="$ROOT/observability/e2e-observability.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/stubs" "$T/fixture" "$T/xdg" "$T/home"
	export STUB_DIR="$T/stubs" HOME="$T/home"
	records_root="$HOME/.local/share/ubuntu-workstation/observability"

	cat > "$STUB_DIR/curl" <<'EOF'
#!/usr/bin/env bash
exit 7
EOF
	cat > "$STUB_DIR/multipass" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/multipass-calls"
if [[ ${FAIL_COPY:-0} == 1 && $1 == exec ]]; then
	printf 'simulated record copy failure\n' >&2
	exit 2
fi
if [[ $1 == transfer ]]; then
	case $3 in
	*/.[!/.]*)
		printf 'snap confinement: hidden local path denied\n' >&2
		exit 2
		;;
	esac
	cp "$FIXTURE_ARCHIVE" "$3"
fi
exit 0
EOF
	chmod +x "$STUB_DIR/curl" "$STUB_DIR/multipass"
	export PATH="$STUB_DIR:$PATH"

	printf '{"kind":"step","name":"install_uv","status":"ok","duration_ms":42}\n' > "$T/fixture/spans.jsonl"
	mkdir -p "$T/fixture/install"
	printf '{"kind":"step","name":"install_fnm","status":"ok","duration_ms":7}\n' > "$T/fixture/install/spans.jsonl"
	tar -czf "$T/fixture.tgz" -C "$T/fixture" spans.jsonl install/spans.jsonl
	export FIXTURE_ARCHIVE="$T/fixture.tgz"
	printf 'not a tarball\n' > "$T/corrupt.tgz"
	mkdir -p "$T/empty"
	printf '{"kind":"phase","name":"install","status":"ok","duration_ms":1}\n' > "$T/empty/spans.jsonl"
	tar -czf "$T/empty.tgz" -C "$T/empty" spans.jsonl
}

teardown() {
	rm -rf "$T"
}

run_wrapper() {
	local out=$1
	shift
	run --separate-stderr env FAIL_COPY="${FAIL_COPY:-0}" \
		FIXTURE_ARCHIVE="${FIXTURE_ARCHIVE:-$T/fixture.tgz}" \
		E2E_OBSERVABILITY_DIR="$records_root" OBSERVABILITY_VM_NAME=fake-vm \
		OBSERVABILITY_VM_RECORD_DIR=/tmp/vm-records OBSERVABILITY_COLLECTOR=http://127.0.0.1:1 \
		bash "$WRAPPER" "$@"
	printf '%s\n' "$output" > "$out"
	printf '%s\n' "$stderr" > "$out.err"
}

expect_case() {
	local label=$1 expected=$2 out=$3 message=$4 actual=$5
	[[ $actual -eq $expected ]] || diagnose "$label: expected $expected, got $actual"
	grep -qF "$message" "$out.err" || diagnose "$label: no '$message'"
}

@test 'a successful run copies records, summarizes spans and cleans up staging' {
	[[ -f $WRAPPER ]] || diagnose "$WRAPPER missing (red state: no host wrapper)"
	run_wrapper "$T/success.out" install bash -c 'printf "hello from vm\n"'
	[[ $status -eq 0 ]] || diagnose "success: status $status"
	records=$(sed -n 's/^records: //p' "$T/success.out" | sed -n 1p)
	log=$(sed -n 's/^log: //p' "$T/success.out" | sed -n 1p)
	[[ $records == "$records_root"/* ]] || diagnose "success: bad records path '$records'"
	[[ -n $log && -f $log ]] || diagnose 'success: transcript missing'
	grep -q 'hello from vm' "$log" 2>/dev/null || diagnose 'success: output not teed'
	[[ -f $records/spans.jsonl ]] || diagnose 'success: records not copied'
	grep -q '^label' "$records/summary.tsv" 2>/dev/null || diagnose 'success: summary missing'
	grep -q 'install_uv' "$records/summary.tsv" 2>/dev/null || diagnose 'success: summary has no app row'
	grep -q $'install_fnm\tinstall' "$records/summary.tsv" 2>/dev/null ||
		diagnose 'success: nested phase rows missing'
	if compgen -G "$HOME/ubuntu-workstation-observability-*.tgz" >/dev/null; then
		diagnose 'success: staging archive left behind'
	fi
}

@test 'a failed VM command preserves its exit status and reports a tail' {
	run_wrapper "$T/failure.out" install bash -c 'printf "boom\n" >&2; exit 3'
	[[ $status -eq 3 ]] || diagnose "failure: expected 3, got $status"
	grep -q '^exit: 3$' "$T/failure.out" || diagnose 'failure: exit not reported'
	grep -q -- '--- tail ---' "$T/failure.out" || diagnose 'failure: tail missing'
}

@test 'an unreachable collector produces a best-effort warning' {
	run_wrapper "$T/success.out" install bash -c 'printf "hello from vm\n"'
	grep -q 'live observability collector unreachable' "$T/success.out.err" ||
		diagnose 'collector: no warning on unreachable endpoint'
}

@test 'the XDG data directory is the fallback records root' {
	run env E2E_OBSERVABILITY_DIR="$T/root2" XDG_DATA_HOME="$T/xdg" OBSERVABILITY_VM_NAME=fake-vm \
		OBSERVABILITY_VM_RECORD_DIR=/tmp/vm-records OBSERVABILITY_COLLECTOR='' \
		bash -c 'unset E2E_OBSERVABILITY_DIR; exec bash "$0" install true' "$WRAPPER"
	printf '%s\n' "$output" > "$T/xdg.out"
	xdg_records=$(sed -n 's/^records: //p' "$T/xdg.out" | sed -n 1p)
	[[ $xdg_records == "$T/xdg/ubuntu-workstation/observability/"* ]] ||
		diagnose "xdg: bad fallback path '$xdg_records'"
}

@test 'a failed record copy is reported without masking the command status' {
	FAIL_COPY=1 run_wrapper "$T/copy.out" install true
	expect_case 'copy failure' 1 "$T/copy.out" \
		'error: could not copy e2e records from the VM' "$status"
}

@test 'a corrupt archive is reported and kept for inspection' {
	FIXTURE_ARCHIVE="$T/corrupt.tgz" run_wrapper "$T/extract.out" install true
	expect_case 'extract failure' 1 "$T/extract.out" \
		'error: could not extract e2e records' "$status"
	extract_records=$(sed -n 's/^records: //p' "$T/extract.out" | sed -n 1p)
	[[ -f $extract_records/records.tgz ]] || diagnose 'extract failure: archive deleted'
}

@test 'records without step spans are rejected' {
	FIXTURE_ARCHIVE="$T/empty.tgz" run_wrapper "$T/empty.out" install true
	expect_case 'empty records' 1 "$T/empty.out" \
		'error: no step spans in e2e records' "$status"
}

@test 'missing VM record configuration is rejected' {
	run --separate-stderr env E2E_OBSERVABILITY_DIR="$T/no-vm-root" OBSERVABILITY_VM_NAME='' \
		OBSERVABILITY_VM_RECORD_DIR='' OBSERVABILITY_COLLECTOR='' bash "$WRAPPER" install true
	printf '%s\n' "$output" > "$T/no-vm.out"
	printf '%s\n' "$stderr" > "$T/no-vm.out.err"
	expect_case 'missing VM record config' 1 "$T/no-vm.out" \
		'error: e2e record collection is not configured' "$status"
}

@test 'a command failure is preserved when the record copy also fails' {
	FAIL_COPY=1 run_wrapper "$T/both.out" install bash -c 'exit 3'
	expect_case 'command and copy failure' 3 "$T/both.out" \
		'error: could not copy e2e records from the VM' "$status"
}
