#!/usr/bin/env bats
#
# phase-span.bats — hermetic tests for one root span per e2e phase.
# No network, sudo, apt or Multipass: the helper is sourced in a subshell and
# only its record files are inspected.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
OBSERVABILITY_SRC="$ROOT/tests/observability/observability.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/records"
}

teardown() {
	rm -rf "$T"
}

expect_line() {
	local file=$1 pattern=$2 label=$3
	grep -qF "$pattern" "$file" || diagnose "$label (missing: $pattern)"
}

run_phase() {
	local phase=$1 label=$2 status=$3
	mkdir -p "$T/records/$phase"
	ROOT="$ROOT" OBSERVABILITY_SRC="$OBSERVABILITY_SRC" \
	PHASE="$phase" PHASE_LABEL="$label" PHASE_STATUS="$status" \
	OBSERVABILITY_RECORD_DIR="$T/records/$phase" \
	OBSERVABILITY_E2E_HELPER="$OBSERVABILITY_SRC" \
	OBSERVABILITY_E2E_REAL_CURL=/bin/true \
	OBSERVABILITY_E2E_REAL_WGET=/bin/true \
	OBSERVABILITY_E2E_REAL_GIT=/bin/true \
	OBSERVABILITY_E2E_REAL_SUDO=/bin/true \
	bash -c '
		source "$OBSERVABILITY_SRC"
		source "$ROOT/tests/observability/steps.sh"
		export OBSERVABILITY_PHASE=$PHASE
		observability_init phase-test ""
		observability_phase_begin "$PHASE_LABEL"
		fake_step() { :; }
		step fake_step
		observability_phase_end "$PHASE_STATUS"
	' || return 1
}

@test 'an enabled install phase records exactly one phase span' {
	run_phase install install.sh 0 || diagnose 'install: phase run failed'
	spans="$T/records/install/spans.jsonl"
	[[ -f $spans ]] || diagnose 'install: no spans'
	count=$(grep -c '"kind":"phase"' "$spans")
	[[ $count -eq 1 ]] || diagnose "install: $count phase spans"
	expect_line "$spans" '"kind":"phase"' 'install: kind is phase'
	expect_line "$spans" '"name":"install.sh"' 'install: name matches'
	expect_line "$spans" '"phase":"install"' 'install: phase matches'
	expect_line "$spans" '"status":"ok"' 'install: ok status'
	expect_line "$spans" '"exit_code":0' 'install: exit code'
	expect_line "$spans" '"kind":"step"' 'install: step span still recorded'
}

@test 'a failing post-install phase records an error span' {
	run_phase post-install post-install.sh 1 || diagnose 'post-install: phase run failed'
	spans="$T/records/post-install/spans.jsonl"
	[[ -f $spans ]] || diagnose 'post-install: no spans'
	expect_line "$spans" '"name":"post-install.sh"' 'post-install: name matches'
	expect_line "$spans" '"phase":"post-install"' 'post-install: phase matches'
	expect_line "$spans" '"status":"error"' 'post-install: error status'
	expect_line "$spans" '"exit_code":1' 'post-install: exit code'
}

@test 'an uninitialized phase emits no span file' {
	mkdir -p "$T/disabled"
	run env OBSERVABILITY_SRC="$OBSERVABILITY_SRC" \
		OBSERVABILITY_RECORD_DIR="$T/disabled" \
		OBSERVABILITY_E2E_HELPER="$OBSERVABILITY_SRC" bash -c '
			source "$OBSERVABILITY_SRC"
			observability_phase_begin install.sh
			observability_phase_end 0
		'
	[[ $status -eq 0 ]] || diagnose 'disabled: helpers failed when observability off'
	[[ ! -e $T/disabled/spans.jsonl ]] || diagnose 'disabled: spans emitted'
}

@test 'the per-step summary filters on step spans' {
	grep -qF '"kind":"step"' "$ROOT/tests/e2e-observability.sh" ||
		diagnose 'summary: step filter missing'
}
