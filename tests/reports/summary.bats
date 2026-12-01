#!/usr/bin/env bats
# summary.bats — hermetic tests for the conformance verdict.
# Only a result file is read; no report is re-run and no external tool is used.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
SRC="$ROOT/reports/summary.sh"

setup() {
	T="$(mktemp -d)"
	RESULTS="$T/results"
	BASH_BIN="$(command -v bash)"
}

teardown() {
	rm -rf "$T"
}

results() {
	printf '%b' "$1" > "$RESULTS"
}

@test 'all automated checks present yields a PRESENT verdict' {
	results 'apps\t2\t2\t0\t0\t\nconfig\t1\t1\t0\t2\t\n'
	run env PATH=/nonexistent "$BASH_BIN" "$SRC" "$RESULTS"
	[[ $status -eq 0 ]] || exit 1
	grep -Fxq 'Defined state: PRESENT (3/3 automated checks; 0 not verifiable; 2 informational)' <<< "$output"
}

@test 'missing items are named in the verdict' {
	results 'apps\t1\t2\t0\t0\tcurl\nconfig\t1\t1\t0\t0\t\n'
	run env PATH=/nonexistent "$BASH_BIN" "$SRC" "$RESULTS"
	[[ $status -eq 0 ]] || exit 1
	grep -Fxq 'Defined state: INCOMPLETE: curl' <<< "$output"
}

@test 'an absent results file is NOT REPORTED and still exits zero' {
	run env PATH=/nonexistent "$BASH_BIN" "$SRC" "$T/missing"
	[[ $status -eq 0 ]]
	grep -Fxq 'Defined state: NOT REPORTED' <<< "$output"
}

@test 'malformed result lines are ignored' {
	results 'garbage\napps\t1\t1\t0\t0\t\n'
	run env PATH=/nonexistent "$BASH_BIN" "$SRC" "$RESULTS"
	[[ $status -eq 0 ]] || exit 1
	grep -Fxq 'Defined state: PRESENT (1/1 automated checks; 0 not verifiable; 0 informational)' <<< "$output"
}

@test 'the results file is read from the environment when no argument is given' {
	results 'apps\t1\t1\t0\t0\t\n'
	run env PATH=/nonexistent UW_REPORT_RESULTS="$RESULTS" "$BASH_BIN" "$SRC"
	[[ $status -eq 0 ]] || exit 1
	grep -Fxq 'Defined state: PRESENT (1/1 automated checks; 0 not verifiable; 0 informational)' <<< "$output"
}
