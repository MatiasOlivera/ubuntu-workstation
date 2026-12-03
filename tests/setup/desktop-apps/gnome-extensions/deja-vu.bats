#!/usr/bin/env bats
#
# deja-vu.bats — use-case tests for the Deja Vu GNOME extension installer.
# Black-box: only exit codes, stdout markers and filesystem state are asserted,
# never helper names or code layout. Hermetic: stubbed sudo/curl/unzip/
# glib-compile-schemas/gnome-extensions/dpkg, fixture archive built with
# python3 stdlib, sandboxed HOME and TMPDIR. DEJA_VU_SRC overrides the script
# under test so the same suite runs against temporal mutants. No real network,
# apt, keyring or session is ever touched. Fail-closed: any failure exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../../.." && pwd)"
SRC="${DEJA_VU_SRC:-$ROOT/setup/desktop-apps/gnome-extensions/deja-vu.sh}"
UUID="deja-window@mcast.gnomext.com"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/home" "$T/tmp"
	export HOME="$T/home"
	export TMPDIR="$T/tmp"
	STUB_DIR="$T/stubs"
	mkdir -p "$STUB_DIR"
	export STUB_DIR
	EXT_ROOT="$HOME/.local/share/gnome-shell/extensions"
	export EXT_ROOT
	LIVE="$EXT_ROOT/$UUID"

	# Stub sudo: always succeeds, logs invocations (proves apt runs iff needed).
	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
exit 0
EOF
	# Stub curl: serves the fixture archive; fails when fail-curl exists.
	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
dest=""
prev=""
for a in "$@"; do
		[[ $prev == "-o" || $prev == "--output" ]] && dest="$a"
	prev="$a"
done
	printf '%s\n' "$*" >> "$STUB_DIR/curl-calls"
[[ -f $STUB_DIR/fail-curl ]] && exit 1
cp "$STUB_DIR/fixture.zip" "$dest"
EOF
	# Stub unzip: extracts via python3 stdlib (real unzip is absent from the
	# Docker test image); fails when fail-unzip exists.
	cat > "$T/bin/unzip" <<'EOF'
#!/usr/bin/env bash
zip=""
dir=""
prev=""
for a in "$@"; do
	if [[ $prev == "-d" ]]; then
		dir="$a"
	elif [[ $a != -* && -z $zip ]]; then
		zip="$a"
	fi
	prev="$a"
done
[[ -f $STUB_DIR/fail-unzip ]] && exit 1
python3 - "$zip" "$dir" <<'PYEOF'
import sys, zipfile
zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])
PYEOF
EOF
	# Stub glib-compile-schemas: logs the directory it compiles (proves
	# pre-publish ordering: stage, not live) plus both filesystem IDs (proves
	# same-filesystem staging), then ships a compiled file.
	cat > "$T/bin/glib-compile-schemas" <<'EOF'
#!/usr/bin/env bash
[[ -f $STUB_DIR/fail-compile ]] && exit 1
printf '%s\n' "$1" >> "$STUB_DIR/compile-calls"
stat -c %d "$1" >> "$STUB_DIR/compile-fs"
stat -c %d "$EXT_ROOT" >> "$STUB_DIR/compile-fs"
touch "$1/gschemas.compiled"
EOF
	# Stub gnome-extensions: logs enablement; fails when fail-enable exists.
	cat > "$T/bin/gnome-extensions" <<'EOF'
#!/usr/bin/env bash
[[ -f $STUB_DIR/fail-enable ]] && exit 1
printf '%s\n' "$*" >> "$STUB_DIR/enable-calls"
exit 0
EOF
	# Stub dpkg (for the versions.sh wiring check).
	cat > "$T/bin/dpkg" <<'EOF'
#!/usr/bin/env bash
[[ $1 == "-s" && $2 == "gnome-browser-connector" ]] || exit 1
[[ -f $STUB_DIR/dpkg-missing ]] && exit 1
printf 'Package: gnome-browser-connector\nVersion: 42.1-7\n'
EOF
	chmod +x "$T/bin/"*

	# Minimal coreutils PATH without gnome-extensions: proves the headless
	# no-op even on hosts that have the real binary, and keeps the versions.sh
	# wiring check hermetic (no real app CLI like cursor can hang the suite).
	mkdir -p "$T/sysbin"
	for b in awk bash basename cp dirname grep head mkdir mktemp mv python3 rm stat touch tr; do
		p="$(command -v "$b")" && ln -s "$p" "$T/sysbin/$b"
	done

	# Fixture EGO-like archive: version 17 plus one gschema file.
	python3 - "$STUB_DIR" <<'EOF'
import os, sys, zipfile
base = os.path.join(sys.argv[1], "src")
os.makedirs(os.path.join(base, "schemas"))
with open(os.path.join(base, "extension.js"), "w") as f:
    f.write("// fixture")
with open(os.path.join(base, "metadata.json"), "w") as f:
    f.write('{"uuid": "deja-window@mcast.gnomext.com", "version": 17}')
with open(os.path.join(base, "schemas", "org.gnome.shell.extensions.deja-window.gschema.xml"), "w") as f:
    f.write("<schemalist></schemalist>")
with zipfile.ZipFile(os.path.join(sys.argv[1], "fixture.zip"), "w") as z:
    for root, _, files in os.walk(base):
        for fn in files:
            p = os.path.join(root, fn)
            z.write(p, os.path.relpath(p, base))
EOF
}

teardown() {
	rm -rf "$T"
}

call() { # documented standalone interface: install|version|config
	PATH="$T/bin:$PATH" bash "$SRC" "$@" </dev/null
}

call_restricted() { # sysbin only: gnome-extensions is truly absent here
	PATH="$T/sysbin" bash "$SRC" "$@" </dev/null
}

seed_v16() { # downgrade live install + plant a stale file (upgrade fixture)
	sed -i 's/"version": 17/"version": 16/' "$LIVE/metadata.json"
	touch "$LIVE/stale-from-v16"
}

live_version() {
	bash "$SRC" version 2>/dev/null
}

litter() { # stale files or backup leftovers inside the live dir
	ls -A "$LIVE" 2>/dev/null | grep -E '~|^stage$' || true
}

capture() {
	if out=$(call install 2>&1); then rc=0; else rc=$?; fi
}

p1() { capture; }
p2() {
	rm -f "$STUB_DIR/sudo-calls"
	capture
}
p3() { seed_v16; capture; }
p4() {
	seed_v16
	touch "$STUB_DIR/fail-curl"
	capture
	rm -f "$STUB_DIR/fail-curl"
}
p5() {
	seed_v16
	touch "$STUB_DIR/fail-unzip"
	capture
	rm -f "$STUB_DIR/fail-unzip"
}
p6() {
	seed_v16
	touch "$STUB_DIR/fail-compile"
	capture
	rm -f "$STUB_DIR/fail-compile"
}
p7() {
	seed_v16
	mkdir -p "$LIVE.~1~"
	touch "$LIVE.~1~/marker"
	capture
}
p8() {
	seed_v16
	: > "$STUB_DIR/compile-fs"
	if out=$(TMPDIR=/dev/shm call install 2>&1); then rc=0; else rc=$?; fi
	mapfile -t fs < "$STUB_DIR/compile-fs"
}
p9() {
	if out=$(call_restricted config 2>&1); then rc=0; else rc=$?; fi
}
p10() {
	rm -f "$STUB_DIR/enable-calls"
	if out=$(call config 2>&1); then rc=0; else rc=$?; fi
}
p11() {
	touch "$STUB_DIR/fail-enable"
	if out=$(call config 2>&1); then rc=0; else rc=$?; fi
	rm -f "$STUB_DIR/fail-enable"
}
p12() {
	out=$(PATH="$T/bin:$T/sysbin" bash "$ROOT/reports/versions.sh" 2>/dev/null)
}

phases_through() {
	local n=$1 i
	for ((i = 1; i <= n; i++)); do
		"p$i"
	done
}

@test 'a fresh install ships a usable v17 extension' {
	phases_through 1
	[[ $rc -eq 0 && $(live_version) == "17" && -f $LIVE/extension.js && -f $LIVE/metadata.json && -f $LIVE/schemas/gschemas.compiled && -z $(litter) ]] &&
		grep -qF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-calls" ||
		diagnose "fresh install ships usable v17 (rc=$rc out=$out)"
}

@test 'a rerun skips without touching apt' {
	phases_through 2
	[[ $rc -eq 0 && $out == *skip:* && ! -f $STUB_DIR/sudo-calls ]] ||
		diagnose "re-run skips without apt (rc=$rc out=$out)"
}

@test 'an upgrade removes stale files' {
	phases_through 3
	[[ $rc -eq 0 && $(live_version) == "17" && ! -f $LIVE/stale-from-v16 && -z $(litter) ]] ||
		diagnose "upgrade removes stale files (rc=$rc out=$out)"
}

@test 'a curl failure keeps the old version' {
	phases_through 4
	[[ $rc -ne 0 && $(live_version) == "16" && -f $LIVE/stale-from-v16 && -z $(ls -A "$T/tmp") ]] ||
		diagnose "curl failure keeps old version (rc=$rc out=$out)"
}

@test 'an unzip failure keeps the old version' {
	phases_through 5
	[[ $rc -ne 0 && $(live_version) == "16" && -f $LIVE/stale-from-v16 ]] ||
		diagnose "unzip failure keeps old version (rc=$rc out=$out)"
}

@test 'a compile failure keeps the old version' {
	phases_through 6
	[[ $rc -ne 0 && $(live_version) == "16" && -f $LIVE/stale-from-v16 ]] ||
		diagnose "compile failure keeps old version (rc=$rc out=$out)"
}

@test 'a stale backup does not block an upgrade' {
	phases_through 7
	[[ $rc -eq 0 && $(live_version) == "17" && -z $(ls -A "$EXT_ROOT" | grep '~' || true) ]] ||
		diagnose "stale backup does not block upgrade (rc=$rc out=$out)"
}

@test 'staging shares the destination filesystem' {
	phases_through 8
	[[ -d /dev/shm ]] || return 0
	local n=${#fs[@]}
	[[ $rc -eq 0 && $n -ge 2 && ${fs[n-2]} == "${fs[n-1]}" && $(tail -n 2 "$STUB_DIR/compile-calls" | head -n 1) != "$LIVE" ]] ||
		diagnose "staging shares destination filesystem (rc=$rc out=$out)"
}

@test 'a headless config is a silent no-op' {
	phases_through 9
	[[ $rc -eq 0 ]] || diagnose "headless config is a silent no-op (rc=$rc out=$out)"
}

@test 'config enables the extension' {
	phases_through 10
	[[ $rc -eq 0 && $(cat "$STUB_DIR/enable-calls") == "enable $UUID" ]] ||
		diagnose "config enables the extension (rc=$rc out=$out)"
}

@test 'a failed enable surfaces' {
	phases_through 11
	[[ $rc -ne 0 ]] || diagnose "failed enable surfaces (rc=$rc out=$out)"
}

@test 'the versions report covers both packages' {
	phases_through 12
	[[ $out == *"| gnome-browser-connector | Version:"* && $out == *"| deja-vu | 17"* ]] ||
		diagnose "versions report covers both packages (out=$out)"
}
