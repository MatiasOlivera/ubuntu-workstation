#!/usr/bin/env bats
#
# version-paths.bats — version checks must find per-user installs without
# relying on an interactive shell's PATH. Hermetic: fake binaries in a temp HOME.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	export HOME="$T"
	# Exclude host installations so only the fake per-user binaries can be found.
	export PATH=/usr/bin:/bin

	mkdir -p "$T/.opencode/bin"
	printf '#!/usr/bin/env bash\necho "opencode v2.4.1"\n' > "$T/.opencode/bin/opencode"
	chmod +x "$T/.opencode/bin/opencode"
}

teardown() {
	rm -rf "$T"
}

@test 'the opencode version check finds the per-user install' {
	actual=$(bash -c '
		source "$1"
		"$2"
	' _ "$ROOT/provision/application/opencode/opencode.sh" opencode_version 2>/dev/null)
	[[ $actual == *"v2.4.1"* ]] || diagnose "opencode: not detected (got: ${actual:-nothing})"
}
