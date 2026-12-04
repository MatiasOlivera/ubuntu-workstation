#!/usr/bin/env bats
# report.bats — hermetic black-box test for the report entry point.
# Child reports are stubbed in a copied reports/ directory, so no setup library
# is sourced and no host tool is consulted.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/reports"
	cp "$ROOT/reports/report.sh" "$T/reports/report.sh"
	CALLS="$T/calls"
	: > "$CALLS"

	stub() {
		local name=$1
		cat > "$T/reports/$name.sh" <<EOF
#!/usr/bin/env bash
printf '%s\n' '$name' >> "$CALLS"
if [[ -n \${UW_REPORT_RESULTS:-} ]]; then
	printf 'path=%s\n' "\$UW_REPORT_RESULTS" >> "$CALLS"
	printf 'line from %s\n' '$name' >> "\$UW_REPORT_RESULTS"
fi
if [[ '$name' == summary ]]; then
	cat "\$UW_REPORT_RESULTS" > "$T/result-content" 2>/dev/null || true
fi
exit \${CHILD_STATUS:-0}
EOF
		chmod +x "$T/reports/$name.sh"
	}
	stub versions
	stub config
	stub summary
	stub gaps
}

teardown() {
	rm -rf "$T"
}

run_entry() {
	run --separate-stderr env CALLS="$CALLS" CHILD_STATUS="${1:-0}" \
		bash "$T/reports/report.sh"
}

@test 'the entry point runs versions, config and summary in order' {
	run_entry
	[[ $status -eq 0 ]] || exit 1
	[[ $(grep -v '^path=' "$CALLS") == $'versions\nconfig\nsummary' ]]
}

@test 'the gaps inventory is not part of the entry point' {
	run_entry
	[[ $status -eq 0 ]] || exit 1
	! grep -qx 'gaps' "$CALLS"
}

@test 'children receive a results file that the entry point removes' {
	run_entry
	[[ $status -eq 0 ]] || exit 1
	local path_line result_file
	path_line="$(grep -m1 '^path=' "$CALLS")"
	result_file="${path_line#path=}"
	[[ $result_file == /* ]]
	[[ $(wc -l < "$T/result-content") -eq 3 ]]
	[[ ! -e $result_file ]]
}

@test 'a failing child report does not fail the entry point' {
	run_entry 1
	[[ $status -eq 0 ]]
}

@test 'both setup phases end with the entry point' {
	local phase
	for phase in install post-install; do
		grep -Fq "step report bash \"\$SCRIPT_DIR/../reports/report.sh\"" \
			"$ROOT/provision/$phase.sh" || exit 1
		! grep -q '^step versions ' "$ROOT/provision/$phase.sh" || exit 1
	done
}
