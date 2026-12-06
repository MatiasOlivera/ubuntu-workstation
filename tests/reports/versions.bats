#!/usr/bin/env bats
# versions.bats — hermetic test for the report-only version table.
# A closed PATH leaves every tool missing except curl, which is stubbed.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
SRC="$ROOT/reports/versions.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/sysbin"
	for b in bash cat dirname grep head; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done

	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
[[ ${1:-} == --version ]] || exit 1
[[ ${CURL_OK:-0} == 1 ]] || exit 1
printf 'curl 9.9.9 (fixture)\n'
EOF
	chmod +x "$T/bin/curl"
}

teardown() {
	rm -rf "$T"
}

run_report() {
	run --separate-stderr env PATH="$T/bin:$T/sysbin" CURL_OK="$1" \
		UW_REPORT_RESULTS="$T/results" bash "$SRC"
	printf '%s\n' "$output" > "$T/out"
	printf '%s\n' "$stderr" > "$T/err"
}

rows() {
	tail -n +3 "$T/out" | grep -c '^| .* | .* |$' || true
}

@test 'a tool with no version is reported as MISSING with a zero exit' {
	run_report 0
	[[ $status -eq 0 ]] || diagnose "missing tool (rc=$status)"
	grep -Fxq '| curl | MISSING |' "$T/out" ||
		diagnose "missing tool (rc=$status out=$(grep -F '| curl |' "$T/out"))"
}

@test 'a reporting tool shows its version unchanged' {
	run_report 1
	[[ $status -eq 0 ]] || diagnose "present tool (rc=$status)"
	grep -Fxq '| curl | curl 9.9.9 (fixture) |' "$T/out" ||
		diagnose "present tool (rc=$status out=$(grep -F '| curl |' "$T/out"))"
}

@test 'the report appends an apps result line counting every row' {
	run_report 0
	[[ $status -eq 0 ]] || diagnose "result line (rc=$status)"
	grep -Eq $'^apps\t[0-9]+\t'"$(rows)"$'\t0\t0\t.+' "$T/results" ||
		diagnose "result line (out=$(cat "$T/results"))"
}

@test 'the version report no longer prints configuration rows' {
	run_report 0
	[[ $status -eq 0 ]] || diagnose "no config rows (rc=$status)"
	! grep -qE '^\| Config \||^\| git-config \|' "$T/out"
}

@test 'the version report excludes support packages such as ydotool' {
	run_report 0
	[[ $status -eq 0 ]] || diagnose "no package rows (rc=$status)"
	! grep -qE '^\| ydotool \|' "$T/out"
}
