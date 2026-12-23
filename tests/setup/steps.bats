#!/usr/bin/env bats
#
# steps.bats — functional tests for the shared setup step runner (issue #30).
# Hermetic: sources the helper and drives generated runners with stubbed steps;
# no sudo, network, keyring, or system changes. Fail-closed.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
SRC="$ROOT/tests/observability/steps.sh"
export SRC

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/stubs"
	export STUB_DIR="$T/stubs"

	# Every runner sources the real helper and defines stub steps that only write
	# a marker (and return a chosen status). The runner body is supplied per case.
	cat > "$T/preamble.sh" <<'EOF'
#!/usr/bin/env bash
# shellcheck disable=SC1090 # SRC is set by the harness
source "$SRC"
ok1() { : > "$STUB_DIR/ok1"; }
ok4() { : > "$STUB_DIR/ok4"; }
bad2() { : > "$STUB_DIR/bad2"; return 2; }
bad3() { : > "$STUB_DIR/bad3"; return 3; }
advisory_bad() { : > "$STUB_DIR/advisory_bad"; return 9; }
argcmd() { printf '%s\n' "${1:-}" > "$STUB_DIR/argcmd"; [[ ${1:-} == expected ]]; }
EOF
}

teardown() {
	rm -rf "$T"
}

check_status() {
	local name=$1 expected=$2 actual=$3
	[[ $actual -eq $expected ]] || diagnose "$name: expected status $expected, got $actual"
}

check_has() {
	local name=$1 file=$2 pattern=$3
	grep -Eq -- "$pattern" "$file" || diagnose "$name: missing /$pattern/"
}

check_absent() {
	local name=$1 file=$2 pattern=$3
	! grep -Eq -- "$pattern" "$file" || diagnose "$name: unexpected /$pattern/"
}

check_file() {
	local name=$1 path=$2
	[[ -f $path ]] || diagnose "$name: missing marker $(basename "$path")"
}

check_no_file() {
	local name=$1 path=$2
	[[ ! -e $path ]] || diagnose "$name: unexpected marker $(basename "$path")"
}

reset_markers() {
	rm -f "$STUB_DIR"/*
}

runner() {
	local name=$1
	shift
	{
		cat "$T/preamble.sh"
		printf '%s\n' "$@"
	} > "$T/$name.sh"
}

run_source_only() {
	source_out="$(bash -c 'source "$1"' _ "$SRC" 2>&1)"
	source_rc=$?
}

run_clean() {
	reset_markers
	runner clean \
		'step ok1' \
		'step ok4' \
		'report_failed_steps || exit 1'
	bash "$T/clean.sh" >"$T/clean.out" 2>"$T/clean.err"
	rc=$?
}

run_accumulate() {
	reset_markers
	runner accumulate \
		'step ok1' \
		'step bad2' \
		'step bad3' \
		'step ok4' \
		'report_failed_steps || exit 1'
	if bash "$T/accumulate.sh" >"$T/accumulate.out" 2>"$T/accumulate.err"; then rc=0; else rc=$?; fi
}

run_failfast() {
	reset_markers
	runner failfast \
		'export FAIL_FAST=1' \
		'step ok1' \
		'step bad2' \
		'step ok4' \
		'report_failed_steps || exit 1'
	if bash "$T/failfast.sh" >"$T/failfast.out" 2>"$T/failfast.err"; then rc=0; else rc=$?; fi
}

run_advisory() {
	reset_markers
	runner advisory \
		'export FAIL_FAST=1' \
		'step ok1' \
		'advisory_step advisory_bad' \
		'step ok4' \
		'report_failed_steps || exit 1'
	bash "$T/advisory.sh" >"$T/advisory.out" 2>"$T/advisory.err"
	rc=$?
}

run_args() {
	reset_markers
	# shellcheck disable=SC2016 # literals are written into the generated runner
	runner args \
		'step "arg cmd" argcmd expected' \
		'report_failed_steps || exit 1'
	bash "$T/args.sh" >"$T/args.out" 2>"$T/args.err"
	rc=$?
}

run_observability() {
	reset_markers
	# shellcheck disable=SC2016 # literals are written into the generated runner
	runner observability \
		'export OBSERVABILITY_INITIALIZED=1' \
		'OBSERVABILITY_CURRENT_LOG=$STUB_DIR/step.log' \
		'observability_step_begin() { :; }' \
		'observability_step_end() { :; }' \
		'set_state() { MARKER=set; printf "step output\n"; }' \
		'step set_state' \
		'[[ $MARKER == set ]] || exit 1' \
		'report_failed_steps || exit 1'
	bash "$T/observability.sh" >"$T/observability.out" 2>"$T/observability.err"
	rc=$?
}

@test 'sourcing the helper runs nothing' {
	run_source_only
	check_status source-only 0 "$source_rc"
}

@test 'sourcing the helper prints nothing' {
	run_source_only
	[[ -z $source_out ]] || diagnose "source-only: unexpected output: $source_out"
}

@test 'a clean run exits with status zero' {
	run_clean
	check_status clean 0 "$rc"
}

@test 'a clean run times ok1' {
	run_clean
	check_has clean "$T/clean.out" '^\[\+[0-9]+s\] ok1$'
}

@test 'a clean run times ok4' {
	run_clean
	check_has clean "$T/clean.out" '^\[\+[0-9]+s\] ok4$'
}

@test 'a clean run names no failed steps' {
	run_clean
	check_absent clean "$T/clean.err" 'FAILED:'
}

@test 'a clean run has no failure summary' {
	run_clean
	check_absent clean "$T/clean.err" 'step\(s\) failed'
}

@test 'a clean run executes ok1' {
	run_clean
	check_file clean "$STUB_DIR/ok1"
}

@test 'a clean run executes ok4' {
	run_clean
	check_file clean "$STUB_DIR/ok4"
}

@test 'an accumulating run exits with status one' {
	run_accumulate
	check_status accumulate 1 "$rc"
}

@test 'an accumulating run names the bad2 failure' {
	run_accumulate
	check_has accumulate "$T/accumulate.err" 'FAILED: bad2 \(status 2\)'
}

@test 'an accumulating run names the bad3 failure' {
	run_accumulate
	check_has accumulate "$T/accumulate.err" 'FAILED: bad3 \(status 3\)'
}

@test 'an accumulating run reports both failed steps' {
	run_accumulate
	check_has accumulate "$T/accumulate.err" '2 step\(s\) failed: bad2 bad3'
}

@test 'an accumulating run keeps failures off stdout' {
	run_accumulate
	check_absent accumulate "$T/accumulate.out" 'FAILED:'
}

@test 'an accumulating run executes bad2' {
	run_accumulate
	check_file accumulate "$STUB_DIR/bad2"
}

@test 'an accumulating run executes bad3' {
	run_accumulate
	check_file accumulate "$STUB_DIR/bad3"
}

@test 'an accumulating run still executes a later step' {
	run_accumulate
	check_file accumulate "$STUB_DIR/ok4"
}

@test 'fail fast exits with the failing step status' {
	run_failfast
	check_status failfast 2 "$rc"
}

@test 'fail fast names the failing step' {
	run_failfast
	check_has failfast "$T/failfast.err" 'FAILED: bad2 \(status 2\)'
}

@test 'fail fast has no end summary' {
	run_failfast
	check_absent failfast "$T/failfast.err" 'step\(s\) failed'
}

@test 'fail fast executes the earlier step' {
	run_failfast
	check_file failfast "$STUB_DIR/ok1"
}

@test 'fail fast executes the failing step' {
	run_failfast
	check_file failfast "$STUB_DIR/bad2"
}

@test 'fail fast does not execute a later step' {
	run_failfast
	check_no_file failfast "$STUB_DIR/ok4"
}

@test 'an advisory step does not fail the run' {
	run_advisory
	check_status advisory 0 "$rc"
}

@test 'an advisory step is still timed' {
	run_advisory
	check_has advisory "$T/advisory.out" '^\[\+[0-9]+s\] advisory_bad$'
}

@test 'an advisory failure is not named as a failed step' {
	run_advisory
	check_absent advisory "$T/advisory.err" 'FAILED:'
}

@test 'an advisory run has no failure summary' {
	run_advisory
	check_absent advisory "$T/advisory.err" 'step\(s\) failed'
}

@test 'an advisory step is executed' {
	run_advisory
	check_file advisory "$STUB_DIR/advisory_bad"
}

@test 'later steps still run after an advisory step' {
	run_advisory
	check_file advisory "$STUB_DIR/ok4"
}

@test 'a labelled command with arguments exits with status zero' {
	run_args
	check_status args 0 "$rc"
}

@test 'a labelled command is timed under its label' {
	run_args
	check_has args "$T/args.out" '^\[\+[0-9]+s\] arg cmd$'
}

@test 'a labelled command receives its argument' {
	run_args
	[[ -f $STUB_DIR/argcmd ]] && [[ $(<"$STUB_DIR/argcmd") == expected ]] ||
		diagnose 'args: command argument was not forwarded'
}

@test 'observability steps run in the caller shell' {
	run_observability
	check_status observability 0 "$rc"
}

@test 'observability step output reaches the caller' {
	run_observability
	check_has observability "$T/observability.out" 'step output'
}

@test 'observability step output reaches the step log' {
	run_observability
	grep -q 'step output' "$STUB_DIR/step.log" 2>/dev/null ||
		diagnose 'observability: step log not captured'
}
