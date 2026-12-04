#!/usr/bin/env bats
#
# fsearch.bats — hermetic use-case tests for issue #166. Black-box: drives
# the script's public `repository` command and asserts status, output and
# fixture files. curl/gpg/sudo/tee/rm are stubs; all writes stay under FAKE_ROOT
# and stdin is /dev/null so a real overwrite prompt cannot be answered. The gpg
# stub reproduces the no-TTY prompt failure (existing output without --yes).
# Fail-closed: any failure exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${FSEARCH_SRC:-$ROOT/provision/application/fsearch/fsearch.sh}"
REPO_SRC="${FSEARCH_REPOSITORY_SRC:-$ROOT/provision/repository/fsearch/fsearch.sh}"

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

	# Closed set of real tools the script and stubs use. Everything touching the
	# network or the system is replaced by a stub in $T/bin.
	for b in awk basename bash cat cmp cp dirname env grep head mkdir mktemp sort tr wc; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done

	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/curl-calls"
[[ $* == *'keyserver.ubuntu.com/pks/lookup'* ]] || exit 22
cat "$STUB_DIR/key-content"
EOF

	# gpg maps -o/--output into FAKE_ROOT. An existing output without --yes is a
	# hard failure, mimicking gpg's overwrite prompt with no terminal.
	cat > "$T/bin/gpg" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/gpg-calls"
out="" yes=0
while (( $# )); do
	case $1 in
	-o | --output) out=$2; shift 2 ;;
	--yes) yes=1; shift ;;
	*) shift ;;
	esac
done
[[ -n $out ]] || exit 2
[[ ! -e $STUB_DIR/gpg-fail ]] || exit 2
target="$FAKE_ROOT$out"
if [[ -e $target && $yes -eq 0 ]]; then
	printf "gpg: cannot open '/dev/tty': No such device or address\n" >&2
	exit 2
fi
mkdir -p "$(dirname "$target")"
cat > "$target"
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

	KEY="$FAKE_ROOT/usr/share/keyrings/fsearch.gpg"
	SOURCE="$FAKE_ROOT/etc/apt/sources.list.d/fsearch.sources"
	SIBLING="$FAKE_ROOT/etc/apt/sources.list.d/fsearch.list"
	suites="$(. /etc/os-release && echo "${UBUNTU_CODENAME:-$VERSION_CODENAME}")"
	cat > "$T/expected" <<EOF
Types: deb
URIs: https://ppa.launchpadcontent.net/christian-boxdoerfer/fsearch-stable/ubuntu
Suites: $suites
Components: main
Signed-By: /usr/share/keyrings/fsearch.gpg
EOF
}

teardown() {
	"$REAL_RM" -rf "$T"
}

reset_case() {
	"$REAL_RM" -rf "$FAKE_ROOT"
	mkdir -p "$FAKE_ROOT"
	"$REAL_RM" -f "$STUB_DIR/curl-calls" "$STUB_DIR/gpg-calls" \
		"$STUB_DIR/sudo-calls" "$STUB_DIR/gpg-fail" "$STUB_DIR/first"
}

invoke() {
	run env PATH="$T/bin:$T/sysbin" STUB_DIR="$STUB_DIR" FAKE_ROOT="$FAKE_ROOT" \
		REAL_RM="$REAL_RM" bash "$REPO_SRC" repository </dev/null 2>&1
	rc=$status
	out=$output
}

fresh_then_rerun() {
	reset_case
	printf 'fixture-key-v1\n' > "$STUB_DIR/key-content"
	invoke
	cp "$SOURCE" "$STUB_DIR/first" 2>/dev/null || true
	printf 'fixture-key-v2\n' > "$STUB_DIR/key-content"
	invoke
}

@test 'a fresh run writes the key and the canonical source' {
	reset_case
	printf 'fixture-key-v1\n' > "$STUB_DIR/key-content"
	invoke
	[[ $rc -eq 0 && -f $KEY && -f $SOURCE ]] &&
		cmp -s "$T/expected" "$SOURCE" &&
		grep -Fq -- '--dearmor --yes -o /usr/share/keyrings/fsearch.gpg' "$STUB_DIR/gpg-calls" ||
		diagnose "fresh run (rc=$rc out=[$out])"
}

@test 'a rerun overwrites the key without a TTY prompt' {
	fresh_then_rerun
	[[ $rc -eq 0 && $(<"$KEY") == fixture-key-v2 ]] &&
		[[ $out != *'/dev/tty'* ]] && cmp -s "$STUB_DIR/first" "$SOURCE" ||
		diagnose "rerun (rc=$rc out=[$out])"
}

@test 'an unwritable key fails before the source is written' {
	reset_case
	printf 'fixture-key-v1\n' > "$STUB_DIR/key-content"
	: > "$STUB_DIR/gpg-fail"
	invoke
	[[ $rc -ne 0 && ! -e $SOURCE ]] ||
		diagnose "unwritable key (rc=$rc out=[$out] source=$([[ -e $SOURCE ]] && echo present || echo absent))"
}

@test 'sourcing the repository script writes nothing' {
	reset_case
	env PATH="$T/bin:$T/sysbin" STUB_DIR="$STUB_DIR" FAKE_ROOT="$FAKE_ROOT" \
		REAL_RM="$REAL_RM" bash "$T/source-only.sh" "$REPO_SRC" >/dev/null 2>&1
	source_rc=$?
	[[ $source_rc -eq 0 && ! -e $KEY && ! -e $SOURCE && ! -e $SIBLING ]] ||
		diagnose "source-only (rc=$source_rc)"
}
