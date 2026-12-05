#!/usr/bin/env bats
#
# cursor.bats — hermetic use-case tests for issue #80.
# The Cursor .deb postinst registers the same apt source with a different
# Signed-By; a rerun must leave one canonical entry. curl, gpg, sudo, tee and rm
# are local stubs and all paths are sandboxed under FAKE_ROOT: no network, no
# real apt directories, no host changes. CURSOR_SRC overrides the script.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${CURSOR_SRC:-$ROOT/provision/application/cursor-ide/cursor-ide.sh}"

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
	export STUB_DIR FAKE_ROOT

	# Closed set of real tools the script and stubs use. Everything else that
	# touches the network or the system is replaced by a stub in $T/bin.
	for b in awk basename bash cat cmp dirname find grep head mkdir mktemp sort tr wc; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done

	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
url=""
for arg in "$@"; do
	case $arg in https://*) url=$arg ;; esac
done
printf '%s\n' "$url" >> "$STUB_DIR/curl-calls"
[[ $url == https://downloads.cursor.com/keys/anysphere.asc ]] || exit 22
printf 'fixture armored key\n'
EOF

	cat > "$T/bin/gpg" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/gpg-calls"
printf 'fixture dearmored key bytes\n'
EOF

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
"$REAL_RM" "${args[@]}"
EOF

	chmod +x "$T/bin/"*

	cat > "$T/source-only.sh" <<'EOF'
#!/usr/bin/env bash
source "$1"
EOF

	CANON="$FAKE_ROOT/etc/apt/sources.list.d/cursor.sources"
	LEGACY="$FAKE_ROOT/etc/apt/sources.list.d/cursor.list"
	KEY="$FAKE_ROOT/usr/share/keyrings/anysphere.gpg"
	OLD_KEY="$FAKE_ROOT/etc/apt/keyrings/cursor.gpg"
}

teardown() {
	"$REAL_RM" -rf "$T"
}

reset_case() {
	"$REAL_RM" -rf "$FAKE_ROOT"
	mkdir -p "$FAKE_ROOT"
	"$REAL_RM" -f "$STUB_DIR/curl-calls" "$STUB_DIR/gpg-calls" \
		"$STUB_DIR/sudo-calls" "$STUB_DIR/first"
}

@test 'sourcing the script writes nothing' {
	reset_case
	mkdir -p "$(dirname "$CANON")"
	printf 'sentinel\n' > "$FAKE_ROOT/etc/apt/sources.list.d/other.list"
	env PATH="$T/bin:$T/sysbin" STUB_DIR="$STUB_DIR" FAKE_ROOT="$FAKE_ROOT" \
		REAL_RM="$REAL_RM" bash "$T/source-only.sh" "$SRC" >/dev/null 2>&1
	source_rc=$?
	[[ $source_rc -eq 0 && ! -e $CANON && ! -e $KEY && ! -e $LEGACY ]] &&
		grep -Fxq 'sentinel' "$FAKE_ROOT/etc/apt/sources.list.d/other.list" ||
		diagnose "source-only (rc=$source_rc)"
}

