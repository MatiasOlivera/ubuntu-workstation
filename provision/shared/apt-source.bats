#!/usr/bin/env bats
#
# apt-source.bats — hermetic tests for the shared apt source writer (issue #100).
# sudo, tee and rm are stubs and every path is sandboxed under FAKE_ROOT: no
# network, no real apt directories, no host changes. APT_SOURCE_SRC overrides
# the helper under test.
# shellcheck disable=SC2016 # the bash -c snippets are intentionally literal

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
SRC="${APT_SOURCE_SRC:-$ROOT/provision/shared/apt-source.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	REAL_RM="$(command -v rm)"
	mkdir -p "$T/bin" "$T/sysbin" "$T/stubs" "$T/root"
	STUB_DIR="$T/stubs"
	FAKE_ROOT="$T/root"
	export STUB_DIR FAKE_ROOT REAL_RM

	# Closed set of real tools the helper and stubs use.
	for b in awk bash cat cmp cp dirname grep mkdir mktemp sort wc; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done

	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
exec "$@"
EOF

	cat > "$T/bin/tee" <<'EOF'
#!/usr/bin/env bash
path=""
for arg in "$@"; do
	[[ $arg == /* ]] && path=$arg
done
[[ -n $path ]] || exit 2
[[ ${TEE_FAIL:-0} != 1 ]] || exit 3
target="$FAKE_ROOT$path"
mkdir -p "$(dirname "$target")"
cat > "$target"
EOF

	cat > "$T/bin/rm" <<'EOF'
#!/usr/bin/env bash
args=()
for arg in "$@"; do
	if [[ $arg == /* ]]; then
		args+=("$FAKE_ROOT$arg")
	else
		args+=("$arg")
	fi
done
printf '%s\n' "${args[*]}" >> "$STUB_DIR/rm-calls"
"$REAL_RM" "${args[@]}"
EOF

	chmod +x "$T/bin/"*

	DEB822=$(cat <<'EOF'
Types: deb
URIs: https://example.test/aptrepo
Suites: stable
Components: main
Architectures: amd64,arm64
Signed-By: /usr/share/keyrings/vendor.gpg
EOF
	)
	ONELINE='deb [signed-by=/usr/share/keyrings/vendor.gpg] https://example.test/aptrepo stable main'

	CANON="$FAKE_ROOT/etc/apt/sources.list.d/vendor.sources"
	SIBLING="$FAKE_ROOT/etc/apt/sources.list.d/vendor.list"
	STALE_KEY="$FAKE_ROOT/etc/apt/keyrings/old-vendor.gpg"
}

teardown() {
	"$REAL_RM" -rf "$T"
}

run_write() {
	local args=("$@")
	RC=0
	if printf '%s\n' "$CONTENT" | env PATH="$T/bin:$T/sysbin" \
		STUB_DIR="$STUB_DIR" FAKE_ROOT="$FAKE_ROOT" REAL_RM="$REAL_RM" \
		TEE_FAIL="${TEE_FAIL:-0}" \
		bash -c 'source "$1"; shift; apt_source_write "$@"' bash "$SRC" "${args[@]}" \
		>"$T/stdout" 2>"$T/stderr"; then
		RC=0
	else
		RC=$?
	fi
	ERR="$(cat "$T/stderr")"
}

reset_case() {
	"$REAL_RM" -rf "$FAKE_ROOT"
	mkdir -p "$FAKE_ROOT"
	"$REAL_RM" -f "$STUB_DIR/sudo-calls" "$STUB_DIR/rm-calls"
}

# apt's conflicting-Signed-By error means more than one distinct value across
# source files for the same URI, so that is the invariant asserted here.
source_entries() {
	grep -rl 'example.test/aptrepo' \
		"$FAKE_ROOT/etc/apt/sources.list.d" 2>/dev/null | wc -l
}

signed_by_values() {
	grep -rhoE 'Signed-By: [^[:space:]]+|signed-by=[^[:space:]]+' \
		"$FAKE_ROOT/etc/apt/sources.list.d" 2>/dev/null | sort -u
}

@test 'a fresh write creates one canonical source' {
	reset_case
	CONTENT=$DEB822
	run_write vendor.sources
	[[ $RC -eq 0 && -f $CANON ]] && cmp -s <(printf '%s\n' "$CONTENT") "$CANON" ||
		diagnose "fresh write (rc=$RC err=[$ERR])"
}

@test 'a rerun over a package-rewritten source converges to one Signed-By' {
	reset_case
	mkdir -p "$(dirname "$CANON")" "$(dirname "$STALE_KEY")"
	cat > "$CANON" <<'EOF'
### THIS FILE IS AUTOMATICALLY CONFIGURED ###
Types: deb
URIs: https://example.test/aptrepo
Suites: stable
Components: main
Architectures: amd64,arm64
Signed-By: /etc/apt/keyrings/old-vendor.gpg
EOF
	printf 'deb [signed-by=/etc/apt/keyrings/older.gpg] https://example.test/aptrepo stable main\n' > "$SIBLING"
	printf 'old key bytes\n' > "$STALE_KEY"
	CONTENT=$DEB822
	run_write vendor.sources /etc/apt/keyrings/old-vendor.gpg
	[[ $RC -eq 0 && -f $CANON && ! -e $SIBLING && ! -e $STALE_KEY ]] &&
		cmp -s <(printf '%s\n' "$CONTENT") "$CANON" &&
		[[ $(source_entries) -eq 1 ]] && [[ $(signed_by_values | wc -l) -eq 1 ]] ||
		diagnose "package-rewritten rerun (rc=$RC err=[$ERR])"
}

@test 'a repeat write is byte-for-byte idempotent' {
	reset_case
	CONTENT=$DEB822
	run_write vendor.sources
	cp "$CANON" "$STUB_DIR/first"
	run_write vendor.sources
	[[ $RC -eq 0 ]] && cmp -s "$STUB_DIR/first" "$CANON" ||
		diagnose "idempotence (rc=$RC err=[$ERR])"
}

@test 'a one-line source prunes the stale DEB822 sibling' {
	reset_case
	mkdir -p "$(dirname "$CANON")"
	printf 'stale\n' > "$CANON"
	CONTENT=$ONELINE
	run_write vendor.list
	[[ $RC -eq 0 && -f $SIBLING && ! -e $CANON ]] &&
		cmp -s <(printf '%s\n' "$CONTENT") "$SIBLING" &&
		[[ $(source_entries) -eq 1 ]] && [[ $(signed_by_values | wc -l) -eq 1 ]] ||
		diagnose "one-line source (rc=$RC err=[$ERR])"
}

@test 'sourcing the helper writes nothing' {
	reset_case
	mkdir -p "$FAKE_ROOT/etc/apt/sources.list.d"
	printf 'sentinel\n' > "$FAKE_ROOT/etc/apt/sources.list.d/other.list"
	env PATH="$T/bin:$T/sysbin" STUB_DIR="$STUB_DIR" FAKE_ROOT="$FAKE_ROOT" \
		REAL_RM="$REAL_RM" bash -c 'source "$1"' bash "$SRC" >/dev/null 2>&1
	source_rc=$?
	[[ $source_rc -eq 0 && ! -e $CANON && ! -e $SIBLING ]] &&
		grep -Fxq 'sentinel' "$FAKE_ROOT/etc/apt/sources.list.d/other.list" ||
		diagnose "source-only (rc=$source_rc)"
}

@test 'other apt sources stay unchanged' {
	reset_case
	mkdir -p "$FAKE_ROOT/etc/apt/sources.list.d"
	printf 'sentinel\n' > "$FAKE_ROOT/etc/apt/sources.list.d/other.list"
	CONTENT=$DEB822
	run_write vendor.sources
	[[ $RC -eq 0 ]] && grep -Fxq 'sentinel' "$FAKE_ROOT/etc/apt/sources.list.d/other.list" &&
		[[ $(source_entries) -eq 1 ]] ||
		diagnose "other sources (rc=$RC err=[$ERR])"
}

@test 'a failed write fails the step and leaves existing sources intact' {
	reset_case
	mkdir -p "$(dirname "$CANON")" "$(dirname "$SIBLING")"
	printf 'keep me\n' > "$SIBLING"
	CONTENT=$DEB822
	TEE_FAIL=1
	run_write vendor.sources
	TEE_FAIL=0
	[[ $RC -eq 3 && ! -e $CANON ]] && grep -Fxq 'keep me' "$SIBLING" &&
		[[ ! -s $STUB_DIR/rm-calls ]] ||
		diagnose "failed write (rc=$RC err=[$ERR])"
}
