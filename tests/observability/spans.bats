#!/usr/bin/env bats
#
# spans.bats — hermetic tests for e2e span emission (issue #77).
# Stubs curl and the step commands; no network, sudo or system changes.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
OBSERVABILITY_SRC="$ROOT/tests/observability/observability.sh"
STEPS_SRC="$ROOT/tests/observability/steps.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/stubs" "$T/records"
	export STUB_DIR="$T/stubs"

	# A failing curl stub proves forwarding is best effort and keeps the test
	# hermetic: no collector is contacted.
	cat > "$STUB_DIR/curl" <<'EOF'
#!/usr/bin/env bash
: > "$STUB_DIR/curl-called"
exit 7
EOF
	chmod +x "$STUB_DIR/curl"
	export PATH="$STUB_DIR:$PATH"

	cat > "$T/uninitialized.sh" <<EOF
#!/usr/bin/env bash
source "$OBSERVABILITY_SRC"
source "$STEPS_SRC"
ok_step() { printf 'step output\\n'; }
step ok_step
report_failed_steps || exit 1
EOF

	cat > "$T/initialized.sh" <<EOF
#!/usr/bin/env bash
source "$OBSERVABILITY_SRC"
source "$STEPS_SRC"
export OBSERVABILITY_RECORD_DIR="$T/records"
export OBSERVABILITY_PHASE=install
observability_init test-run http://127.0.0.1:1
ok_step() { printf 'step output\\n'; }
step ok_step
report_failed_steps || exit 1
EOF
}

teardown() {
	rm -rf "$T"
}

run_uninitialized() {
	run --separate-stderr bash "$T/uninitialized.sh"
	printf '%s\n' "$output" > "$T/uninit.out"
	printf '%s\n' "$stderr" > "$T/uninit.err"
}

run_initialized() {
	run --separate-stderr bash "$T/initialized.sh"
	printf '%s\n' "$output" > "$T/init.out"
	printf '%s\n' "$stderr" > "$T/init.err"
}

check_status() {
	local name=$1 expected=$2 actual=$3
	[[ $actual -eq $expected ]] ||
		diagnose "$name: expected status $expected, got $actual"
}

check_has() {
	local name=$1 file=$2 pattern=$3
	grep -Eq -- "$pattern" "$file" || diagnose "$name: missing /$pattern/"
}

check_absent() {
	local name=$1 file=$2 pattern=$3
	if grep -Eq -- "$pattern" "$file"; then
		diagnose "$name: unexpected /$pattern/"
	fi
}

check_file() {
	local name=$1 path=$2
	[[ -f $path ]] || diagnose "$name: missing marker $(basename "$path")"
}

check_no_file() {
	local name=$1 path=$2
	[[ ! -e $path ]] || diagnose "$name: unexpected marker $(basename "$path")"
}

@test 'sourcing the observability helper is silent and side-effect free' {
	[[ -f $OBSERVABILITY_SRC ]] ||
		diagnose "$OBSERVABILITY_SRC missing (red state: no observability helper)"
	run bash -c 'source "$1"' _ "$OBSERVABILITY_SRC"
	check_status 'source-only' 0 "$status"
	[[ -z $output ]] || diagnose "source-only: unexpected output: $output"
}

@test 'an uninitialized step runner keeps its original output and emits no spans' {
	run_uninitialized
	check_status 'uninitialized' 0 "$status"
	check_has 'uninitialized' "$T/uninit.out" 'step output'
	check_has 'uninitialized' "$T/uninit.out" '^\[\+[0-9]+s\] ok_step$'
	check_no_file 'uninitialized' "$T/records/spans.jsonl"
	check_no_file 'uninitialized' "$T/stubs/curl-called"
}

@test 'an initialized step runner keeps the console output' {
	run_initialized
	check_status 'initialized' 0 "$status"
	check_has 'initialized' "$T/init.out" 'step output'
	check_has 'initialized' "$T/init.out" '^\[\+[0-9]+s\] ok_step$'
}

@test 'an initialized step runner records durable spans and run metadata' {
	run_initialized
	check_file 'initialized' "$T/records/spans.jsonl"
	check_file 'initialized' "$T/records/run.json"
	check_has 'initialized' "$T/records/run.json" '"run_id":"test-run"'
	check_has 'initialized' "$T/records/spans.jsonl" '"name":"ok_step"'
	check_has 'initialized' "$T/records/spans.jsonl" '"kind":"step"'
	check_has 'initialized' "$T/records/spans.jsonl" '"phase":"install"'
	check_has 'initialized' "$T/records/spans.jsonl" '"status":"ok"'
	check_has 'initialized' "$T/records/spans.jsonl" '"exit_code":0'
	check_has 'initialized' "$T/records/spans.jsonl" '"run_id":"test-run"'
	check_has 'initialized' "$T/records/spans.jsonl" '"duration_ms":[0-9]'
	check_has 'initialized' "$T/records/spans.jsonl" '"log_ref":"[^"]+"'
}

@test 'the unreachable collector is best effort with one warning' {
	run_initialized
	check_file 'forwarding' "$T/stubs/curl-called"
	check_has 'initialized' "$T/init.err" 'live observability forwarding unavailable'
	[[ $(grep -c 'live observability forwarding unavailable' "$T/init.err") -eq 1 ]] ||
		diagnose 'initialized: expected exactly one forwarding warning'
	check_absent 'initialized' "$T/init.err" '^FAILED:'
}
