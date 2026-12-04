#!/usr/bin/env bats
#
# gnome-browser-connector.bats — use-case tests for the browser connector
# installer. Black-box: only exit codes, stdout markers and apt-invocation
# logs. Hermetic: stubbed sudo/dpkg, no real apt. CONNECTOR_SRC overrides the
# script under test so the same suite runs against temporal mutants.
# Fail-closed: any failure exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${CONNECTOR_SRC:-$ROOT/provision/application/gnome-browser-connector/gnome-browser-connector.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin"
	STUB_DIR="$T/stubs"
	mkdir -p "$STUB_DIR"
	export STUB_DIR

	# Stub sudo: always succeeds, logs invocations (proves apt runs iff needed).
	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
exit 0
EOF
	# Stub dpkg: reports the connector present unless dpkg-missing exists.
	cat > "$T/bin/dpkg" <<'EOF'
#!/usr/bin/env bash
[[ $1 == "-s" && $2 == "gnome-browser-connector" ]] || exit 1
[[ -f $STUB_DIR/dpkg-missing ]] && exit 1
printf 'Package: gnome-browser-connector\nVersion: 42.1-7\n'
EOF
	chmod +x "$T/bin/"*
}

teardown() {
	rm -rf "$T"
}

call() {
	run env PATH="$T/bin:$PATH" bash "$SRC" "$@" </dev/null
	rc=$status
	out=$output
}

@test 'the version command parses the dpkg record' {
	call version
	[[ $out == "Version: 42.1-7" ]] || diagnose 'version parses dpkg record'
}

@test 'a present package skips installation without apt' {
	rm -f "$STUB_DIR/sudo-calls"
	call install
	[[ $rc -eq 0 && $out == *skip:* && ! -f $STUB_DIR/sudo-calls ]] ||
		diagnose "present package skips without apt (rc=$rc out=$out)"
}

@test 'a missing package is installed through apt exactly once' {
	touch "$STUB_DIR/dpkg-missing"
	rm -f "$STUB_DIR/sudo-calls"
	call install
	rm -f "$STUB_DIR/dpkg-missing"
	[[ $rc -eq 0 && $(wc -l < "$STUB_DIR/sudo-calls") -eq 1 ]] ||
		diagnose "missing package installs via apt (rc=$rc out=$out)"
}
