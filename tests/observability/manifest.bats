#!/usr/bin/env bats
#
# manifest.bats — hermetic tests for per-app disk accounting.
# Uses fixture files and a stubbed package-query command only.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
OBSERVABILITY_SRC="$ROOT/tests/observability/observability.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/home/.local/bin" "$T/root"
	export HOME="$T/home"
	source "$OBSERVABILITY_SRC"

	# A fixture manifest from a real step label checks label coverage and roots.
	printf 'install_uv\t$HOME/.local/bin/uv $HOME/.local/bin/uvx\n' > "$T/good.tsv"
	printf 'install_uv\t/\n' > "$T/bad-path.tsv"
	printf 'install_missing_app\t$HOME/.local/bin/uv\n' > "$T/bad-label.tsv"

	# Known file sizes: 4096 + 8192 bytes across two declared paths.
	head -c 4096 /dev/zero > "$HOME/.local/bin/uv"
	head -c 8192 /dev/zero > "$HOME/.local/bin/uvx"

	cat > "$T/dpkg-query" <<'EOF'
#!/usr/bin/env bash
printf 'git\t1234\n'
if [[ ${ADD_PKG:-0} == 1 ]]; then printf 'newpkg\t2048\n'; fi
EOF
	chmod +x "$T/dpkg-query"
	export OBSERVABILITY_E2E_DPKG_QUERY="$T/dpkg-query"
}

teardown() {
	rm -rf "$T"
}

check_manifest_fixture() {
	local f=$1 expected=$2
	run --separate-stderr observability_check_manifest "$T/$f.tsv"
	printf '%s\n' "$output" > "$T/$f.out"
	printf '%s\n' "$stderr" > "$T/$f.err"
	[[ $status -eq $expected ]] ||
		diagnose "manifest $f: expected status $expected, got $status"
}

@test 'the shipped manifest validates against the setup step labels' {
	[[ -f $OBSERVABILITY_SRC ]] &&
		grep -q '^observability_check_manifest()' "$OBSERVABILITY_SRC" ||
		diagnose 'disk accounting helpers missing (red state)'
	[[ -f $ROOT/tests/observability/app-paths.tsv ]] ||
		diagnose 'app-paths.tsv missing (red state)'
	run observability_check_manifest "$ROOT/tests/observability/app-paths.tsv"
	[[ $status -eq 0 ]] ||
		diagnose "shipped manifest: expected status 0, got $status"
}

@test 'a fixture manifest with a real step label validates' {
	check_manifest_fixture good 0
}

@test 'a path outside the allowed roots is rejected' {
	check_manifest_fixture bad-path 1
}

@test 'an unknown step label is rejected' {
	check_manifest_fixture bad-label 1
}

@test 'the unknown label diagnostic explains why' {
	check_manifest_fixture bad-label 1
	grep -q 'not a step label' "$T/bad-label.err" ||
		diagnose 'unknown label not reported'
}

@test 'the unsafe path diagnostic explains why' {
	check_manifest_fixture bad-path 1
	grep -q 'path outside allowed roots' "$T/bad-path.err" ||
		diagnose 'unsafe path not reported'
}

@test 'disk bytes sum the declared paths' {
	run --separate-stderr observability_disk_bytes install_uv "$T/good.tsv"
	bytes=$output
	[[ $bytes -ge 12288 ]] || diagnose "disk bytes too small: $bytes"
}

@test 'disk bytes are marked approximate' {
	observability_disk_bytes install_uv "$T/good.tsv" > "$T/bytes"
	[[ ${OBSERVABILITY_DISK_BASIS:-} == approximate ]] ||
		diagnose 'disk basis missing'
}

@test 'the package snapshot reports a one-package delta in KiB' {
	ADD_PKG=0 observability_pkg_snapshot "$T/before.pkgs"
	ADD_PKG=1 observability_pkg_snapshot "$T/after.pkgs"
	delta=$(observability_pkg_delta "$T/before.pkgs" "$T/after.pkgs")
	[[ $delta -eq 2048 ]] || diagnose "apt delta: expected 2048, got $delta"
}

@test 'an unchanged package set has no delta' {
	ADD_PKG=0 observability_pkg_snapshot "$T/before.pkgs"
	[[ $(observability_pkg_delta "$T/before.pkgs" "$T/before.pkgs") -eq 0 ]] ||
		diagnose 'false delta on unchanged set'
}
