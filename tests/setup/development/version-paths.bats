#!/usr/bin/env bats
#
# version-paths.bats — version checks must find per-user installs without
# relying on an interactive shell's PATH. Hermetic: fake binaries in a temp HOME.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"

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
	export HOME="$T"
	export PATH=/usr/bin:/bin

	mkdir -p "$T/.opencode/bin"
	printf '#!/usr/bin/env bash\necho "opencode v2.4.1"\n' > "$T/.opencode/bin/opencode"
	chmod +x "$T/.opencode/bin/opencode"
}

teardown() {
	rm -rf "$T"
}

@test 'the opencode version check finds the per-user install' {
	actual=$("$BATS_FILE_TMPDIR/uw" app version opencode 2>/dev/null || true)
	[[ $actual == *"v2.4.1"* ]] || diagnose "opencode: not detected (got: ${actual:-nothing})"
}
