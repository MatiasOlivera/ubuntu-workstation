#!/usr/bin/env bats
# versions.bats — hermetic test for the report-only version table via `uw report`.
# A closed PATH leaves every tool missing except curl, which is stubbed.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup_file() {
	(cd "$ROOT/workstation" && GOPROXY=off GOSUMDB=off go build -buildvcs=false -o "$BATS_FILE_TMPDIR/uw" ./cmd/uw)
	ln -s "$ROOT/provision" "$BATS_FILE_TMPDIR/provision"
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
		"$BATS_FILE_TMPDIR/uw" report
	printf '%s\n' "$output" > "$T/full"
	awk '/^\| Package \|/{p=1} /^\| Config \|/{p=0} p' "$T/full" > "$T/out"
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

@test 'the report appends an apps summary row counting every row' {
	run_report 0
	[[ $status -eq 0 ]] || diagnose "summary line (rc=$status)"
	grep -Eq '^\| Apps and tools \| '"$(rows)"' \| [0-9]+ \| [0-9]+ \| 0 \|$' "$T/full" ||
		diagnose "summary line (full=$(cat "$T/full"))"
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
