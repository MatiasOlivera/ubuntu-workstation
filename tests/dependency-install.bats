#!/usr/bin/env bats

setup() {
	STUB_DIR="$(mktemp -d)/bin"
	mkdir -p "$STUB_DIR"
	PATH="$STUB_DIR:$PATH"
	STUB_LOG="$STUB_DIR/calls"
}

teardown() {
	rm -rf "${STUB_DIR%/bin}"
}

stub_dpkg() {
	local status=$1
	printf '#!/usr/bin/env bash\nprintf "%%s\\n" "%s"\n' "$status" >"$STUB_DIR/dpkg-query"
	chmod +x "$STUB_DIR/dpkg-query"
}

stub_sudo() {
	printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$*" >>"%s"\n' "$STUB_LOG" >"$STUB_DIR/sudo"
	chmod +x "$STUB_DIR/sudo"
}

@test "direct install phase without the dependency marker fails with the CLI instruction" {
	run env -u UW_DEPENDENCIES_SATISFIED bash "$BATS_TEST_DIRNAME/../provision/install.sh"
	[ "$status" -ne 0 ]
	[[ "$output" == *'uw install'* ]]
}

@test "package leaf skips an installed package" {
	stub_dpkg "install ok installed"
	stub_sudo

	run bash "$BATS_TEST_DIRNAME/../provision/package/unzip/unzip.sh" install
	[ "$status" -eq 0 ]
	[[ "$output" == *'skip: unzip'* ]]
	[[ ! -f $STUB_LOG ]]
}

@test "package leaf installs a missing package" {
	stub_dpkg "deinstall ok config-files"
	stub_sudo

	run bash "$BATS_TEST_DIRNAME/../provision/package/unzip/unzip.sh" install
	[ "$status" -eq 0 ]
	[ "$(cat "$STUB_LOG")" = "apt install -y unzip" ]
}
