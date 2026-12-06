#!/usr/bin/env bats

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${FONTS_SRC:-$ROOT/provision/application/fonts/fonts.sh}"

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/home" "$T/tmp" "$T/stubs"
	export STUB_DIR="$T/stubs" HOME="$T/home" TMPDIR="$T/tmp"

	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
dest="" remote=0 prev="" url=""
printf '%s\n' "$*" >> "$STUB_DIR/curl-args"
for arg in "$@"; do
	[[ $prev == -o || $prev == --output ]] && dest=$arg
	[[ $arg == -O || $arg == --remote-name ]] && remote=1
	case $arg in *://*) url=$arg ;; esac
	prev=$arg
done
printf '%s\n' "$url" >> "$STUB_DIR/curl-calls"
[[ ! -e $STUB_DIR/fail-curl ]] || exit 22
if [[ $remote -eq 1 ]]; then
	dest=${url##*/}
fi
[[ -n $dest ]] || exit 22
printf 'font fixture bytes\n' > "$dest"
EOF

	cat > "$T/bin/unzip" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/unzip-calls"
[[ ! -e $STUB_DIR/fail-unzip ]] || exit 1
EOF

	cat > "$T/bin/fc-list" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF

	cat > "$T/bin/fc-cache" <<'EOF'
#!/usr/bin/env bash
touch "$STUB_DIR/fc-cache-called"
EOF

	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
exit 0
EOF

	chmod +x "$T/bin/"*
	export PATH="$T/bin:$PATH"
}

teardown() {
	rm -rf "$T"
}

@test 'a font download failure stops before extraction and cache rebuild' {
	touch "$STUB_DIR/fail-curl"
	run bash "$SRC" install
	[[ $status -ne 0 && ! -s "$STUB_DIR/unzip-calls" &&
		! -e "$STUB_DIR/fc-cache-called" ]] ||
		{ printf 'FAIL: download failure was masked (status=%s output=[%s])\n' "$status" "$output" >&2; return 1; }
}

@test 'an invalid font archive stops before later downloads and cache rebuild' {
	touch "$STUB_DIR/fail-unzip"
	run bash "$SRC" install
	[[ $status -ne 0 && $(wc -l < "$STUB_DIR/unzip-calls") -eq 1 &&
		$(wc -l < "$STUB_DIR/curl-calls") -eq 1 &&
		! -e "$STUB_DIR/fc-cache-called" &&
		! -e "$T/home/.local/share/fonts/Iosevka/PkgTTF-Iosevka-34.8.1.zip" ]] ||
		{ printf 'FAIL: extraction failure was masked (status=%s output=[%s])\n' "$status" "$output" >&2; return 1; }
}

@test 'every font download uses the shared retry policy' {
	run bash "$SRC" install
	[[ $status -eq 0 && $(wc -l < "$STUB_DIR/curl-calls") -eq 6 &&
		$(grep -cF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-args") -eq 6 ]] ||
		{ printf 'FAIL: download policy or font install failed (status=%s calls=[%s])\n' \
			"$status" "$(cat "$STUB_DIR/curl-args" 2>/dev/null)" >&2; return 1; }
}
