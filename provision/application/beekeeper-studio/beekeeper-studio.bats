#!/usr/bin/env bats
#
# beekeeper-studio.bats — use-case tests for the Beekeeper apt repository
# step (issue #81). Black-box: drives the script's public `repository` command
# and asserts status, output and fixture files. Hermetic: stubbed curl/sudo/
# gpg/chmod/tee, no network, apt or system changes. The gpg stub reproduces
# the overwrite prompt that fails without a TTY. Fail-closed: any failure
# exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${BEEKEEPER_SRC:-$ROOT/provision/application/beekeeper-studio/beekeeper-studio.sh}"
REPO_SRC="${BEEKEEPER_REPOSITORY_SRC:-$ROOT/provision/repository/beekeeper-studio/beekeeper-studio.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/stubs"
	STUB_DIR="$T/stubs"
	export STUB_DIR

	# curl serves the fixture key; content is swapped between runs.
	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/curl-calls"
cat "$STUB_DIR/key-content"
EOF

	# gpg mimics the no-TTY overwrite prompt: existing --output without --yes is
	# a hard failure. Output paths are mapped into the fixture directory.
	cat > "$T/bin/gpg" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/gpg-calls"
out="" yes=0
while (( $# )); do
	case $1 in
	-o|--output) out=$2; shift 2 ;;
	--yes) yes=1; shift ;;
	*) shift ;;
	esac
done
[[ -n $out ]] || exit 2
target="$STUB_DIR/$(basename "$out")"
if [[ -e $target && $yes -eq 0 ]]; then
	printf "gpg: cannot open '/dev/tty': No such device or address\n" >&2
	exit 2
fi
cat > "$target"
EOF

	# sudo runs the command locally; chmod is inert; tee captures the source line.
	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
exec "$@"
EOF
	cat > "$T/bin/chmod" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/chmod-calls"
EOF
	cat > "$T/bin/tee" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/tee-calls"
cat > "$STUB_DIR/sources.list"
EOF
	# rm only logs the stale path the shared writer prunes; no host file is touched.
	cat > "$T/bin/rm" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/rm-calls"
EOF
	chmod +x "$T/bin/"*
}

teardown() {
	rm -rf "$T"
}

call() {
	run env PATH="$T/bin:$PATH" bash "$REPO_SRC" repository </dev/null 2>&1
	rc=$status
	out=$output
}

fresh_and_rerun() {
	printf 'fixture-key-v1\n' > "$STUB_DIR/key-content"
	call
	printf 'fixture-key-v2\n' > "$STUB_DIR/key-content"
	call
}

@test 'a fresh run writes the key and the repository source' {
	printf 'fixture-key-v1\n' > "$STUB_DIR/key-content"
	call
	key=""
	src=""
	[[ -f $STUB_DIR/beekeeper.gpg ]] && key=$(<"$STUB_DIR/beekeeper.gpg")
	[[ -f $STUB_DIR/sources.list ]] && src=$(<"$STUB_DIR/sources.list")
	expected_src='deb [signed-by=/usr/share/keyrings/beekeeper.gpg] https://deb.beekeeperstudio.io stable main'
	[[ $rc -eq 0 && -f $STUB_DIR/beekeeper.gpg ]] &&
		[[ $key == fixture-key-v1 && $src == "$expected_src" ]] ||
		diagnose "fresh run writes key and source (rc=$rc out=$out)"
}

@test 'a rerun overwrites the key without a TTY prompt' {
	fresh_and_rerun
	[[ $rc -eq 0 && $(<"$STUB_DIR/beekeeper.gpg") == fixture-key-v2 && $out != *'/dev/tty'* ]] ||
		diagnose "rerun overwrites key without a TTY prompt (rc=$rc out=$out)"
}

@test 'the source file is rewritten rather than appended' {
	fresh_and_rerun
	[[ $(wc -l < "$STUB_DIR/sources.list") -eq 1 && $(wc -l < "$STUB_DIR/tee-calls") -eq 2 ]] ||
		diagnose "rerun rewrites source without appending (lines=$(wc -l < "$STUB_DIR/sources.list"))"
}

@test 'the stale same-stem DEB822 source is pruned' {
	fresh_and_rerun
	grep -Fxq -- '-f /etc/apt/sources.list.d/beekeeper-studio-app.sources' "$STUB_DIR/rm-calls" ||
		diagnose 'stale source variant is pruned'
}
