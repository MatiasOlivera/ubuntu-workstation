#!/usr/bin/env bats
# app-paths.bats — regression for declared install paths (issue #168).
# The drift check lives here; disk-byte reporting and the manifest are untouched.
# Stub filesystem only: no installs, no network, no du or dpkg-query.
# shellcheck disable=SC2016 # declared $HOME paths are literal fixture text

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
MANIFEST="$ROOT/tests/observability/app-paths.tsv"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
}

teardown() {
	rm -rf "$T"
}

# Map a declared path into a stub state: $HOME under <root>/home, absolute
# paths under <root>/root. Pure bash, no path-resolution commands.
stub_path() {
	local root=$1 path=$2
	case $path in
	\$HOME/*) printf '%s/home/%s\n' "$root" "${path#\$HOME/}" ;;
	/*) printf '%s/root/%s\n' "$root" "${path#/}" ;;
	*) return 1 ;;
	esac
}

# Fail when any declared path does not resolve under the stub root.
check_declared_paths() {
	local root=$1 manifest=$2 label paths path stub rc=0
	while IFS=$'\t' read -r label paths; do
		[[ -z $label || $label == \#* ]] && continue
		for path in $paths; do
			if ! stub=$(stub_path "$root" "$path"); then
				printf 'unmapped declared path: %s\n' "$path" >&2
				rc=1
				continue
			fi
			if [[ ! -e $stub ]]; then
				printf 'missing declared path for %s: %s\n' "$label" "$path" >&2
				rc=1
			fi
		done
	done < "$manifest"
	return $rc
}

# Populate a stub state with every declared path of a manifest.
build_stubs() {
	local root=$1 manifest=$2 label paths path stub
	while IFS=$'\t' read -r label paths; do
		[[ -z $label || $label == \#* ]] && continue
		for path in $paths; do
			stub=$(stub_path "$root" "$path") || continue
			mkdir -p "${stub%/*}" && : > "$stub"
		done
	done < "$manifest"
}

missing_path_fixture() {
	printf 'install_uv\t$HOME/.local/bin/uv $HOME/.local/bin/uvx\n' > "$T/fixture.tsv"
	build_stubs "$T/fixture-state" "$T/fixture.tsv"
	rm -f "$T/fixture-state/home/.local/bin/uvx"
	run check_declared_paths "$T/fixture-state" "$T/fixture.tsv"
}

@test 'every declared path in the shipped manifest resolves in the stub state' {
	[[ -f $MANIFEST ]] || diagnose 'app-paths.tsv missing (red state)'
	build_stubs "$T/state" "$MANIFEST"
	run check_declared_paths "$T/state" "$MANIFEST"
	[[ $status -eq 0 ]] || diagnose "shipped manifest: $output"
}

@test 'a declared path missing after a step fails the check' {
	missing_path_fixture
	[[ $status -ne 0 ]] || diagnose 'missing declared path was not reported'
}

@test 'the missing path diagnostic names the label and the path' {
	missing_path_fixture
	[[ $output == *'missing declared path for install_uv: $HOME/.local/bin/uvx'* ]] ||
		diagnose "missing path diagnostic: $output"
}
