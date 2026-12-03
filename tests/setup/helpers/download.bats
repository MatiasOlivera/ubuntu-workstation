#!/usr/bin/env bats

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
DISPATCHER="$ROOT/setup/helpers/dispatcher.sh"

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/home/themes"
	export STUB_DIR="$T/stubs"
	mkdir -p "$STUB_DIR"

	cat >"$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
	dest= prev= retry_count=0 all_errors=0
for arg in "$@"; do
	[[ $prev == -o || $prev == --output ]] && dest=$arg
		[[ $prev == --retry ]] && retry_count=$arg
		[[ $arg == --retry-all-errors ]] && all_errors=1
	prev=$arg
done
[[ -n $dest ]] || exit 2
	attempt=0
	while ((attempt <= retry_count)); do
		attempt=$((attempt + 1))
		printf '%s\n' "$*" >> "$STUB_DIR/curl-calls"
		printf '%s\n' "$attempt" > "$STUB_DIR/curl-attempts"
		printf 'partial\n' > "$dest"
		if [[ ${CURL_FAIL_ALL:-0} == 1 || $attempt -le ${CURL_FAILS:-0} ]]; then
			((all_errors == 1 && attempt <= retry_count)) || exit 92
			continue
		fi
		printf 'complete\n' > "$dest"
		exit 0
	done
	exit 92
EOF

	cat >"$T/bin/git" <<'EOF'
#!/usr/bin/env bash
attempt=0
[[ ! -f $STUB_DIR/git-attempts ]] || read -r attempt < "$STUB_DIR/git-attempts"
attempt=$((attempt + 1))
printf '%s\n' "$attempt" > "$STUB_DIR/git-attempts"
printf '%s\n' "$*" >> "$STUB_DIR/git-calls"
dest=
for arg in "$@"; do dest=$arg; done
mkdir -p "$dest/.git"
printf 'partial\n' > "$dest/partial"
if [[ ${GIT_FAIL_ALL:-0} == 1 || $attempt -le ${GIT_FAILS:-0} ]]; then
	exit 128
fi
rm -f "$dest/partial"
printf 'complete\n' > "$dest/complete"
EOF
	chmod +x "$T/bin/curl" "$T/bin/git"
	export PATH="$T/bin:$PATH"
	source "$DISPATCHER"
}

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

teardown() {
	rm -rf "$T"
}

count_calls() {
	local path=$1
	[[ ! -f $path ]] && { printf '0\n'; return; }
	wc -l < "$path"
}

@test 'a later file-transfer attempt succeeds and replaces partial output' {
	export CURL_FAILS=2
	run download_with_retry "$T/home/artifact" -fsSL https://example.test/artifact
	[[ $status -eq 0 && $(<"$T/home/artifact") == complete ]] &&
		[[ $(count_calls "$STUB_DIR/curl-calls") -eq 3 ]] &&
		grep -Fq -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-calls" ||
		diagnose "transfer recovery (status=$status output=$output)"
}

@test 'exhausted file-transfer attempts remove partial output' {
	export CURL_FAIL_ALL=1
	run download_with_retry "$T/home/artifact" -fsSL https://example.test/artifact
	[[ $status -ne 0 && ! -e $T/home/artifact ]] &&
		[[ $(count_calls "$STUB_DIR/curl-calls") -eq 4 ]] ||
		diagnose "transfer exhaustion (status=$status output=$output)"
}

@test 'a later Git clone attempt publishes only a complete checkout' {
	export GIT_FAILS=2
	run git_clone_with_retry https://example.test/theme.git "$T/home/themes/theme" --depth=1
	[[ $status -eq 0 && -f $T/home/themes/theme/complete &&
		! -e $T/home/themes/theme/partial ]] &&
		[[ $(count_calls "$STUB_DIR/git-calls") -eq 3 ]] &&
		[[ -z $(find "$T/home/themes" -mindepth 1 -maxdepth 1 -name '.clone.*' -print -quit) ]] ||
		diagnose "clone recovery (status=$status output=$output)"
}

@test 'exhausted Git clone attempts leave no partial checkout' {
	export GIT_FAIL_ALL=1
	run git_clone_with_retry https://example.test/theme.git "$T/home/themes/theme" --depth=1
	[[ $status -ne 0 && ! -e $T/home/themes/theme ]] &&
		[[ $(count_calls "$STUB_DIR/git-calls") -eq 4 ]] &&
		[[ -z $(find "$T/home/themes" -mindepth 1 -maxdepth 1 -name '.clone.*' -print -quit) ]] ||
		diagnose "clone exhaustion (status=$status output=$output)"
}

@test 'a pre-existing clone destination is not replaced' {
	mkdir -p "$T/home/themes/theme"
	printf 'keep\n' > "$T/home/themes/theme/keep"
	run git_clone_with_retry https://example.test/theme.git "$T/home/themes/theme" --depth=1
	[[ $status -eq 1 && $output == *"destination already exists"* &&
		$(<"$T/home/themes/theme/keep") == keep ]] &&
		[[ ! -e $STUB_DIR/git-calls ]] ||
		diagnose "existing checkout protection (status=$status output=$output)"
}
