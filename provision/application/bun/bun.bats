#!/usr/bin/env bats
#
# bun.bats — hermetic use-case tests for issue #8.
# Black-box: asserts status, output, downloads and files, never helper names.
# curl, sudo and uname are local stubs; fixtures use real ZIP/sha256sum; HOME,
# TMPDIR and the install prefix are sandboxed. No network or system changes.
# BUN_SRC can override the script under test. Fail-closed: any failure exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${BUN_SRC:-$ROOT/provision/application/bun/bun.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/stubs" "$T/release" "$T/payload" "$T/home" "$T/tmp"
	export STUB_DIR="$T/stubs" STUB_RELEASE="$T/release"

	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
dest="" prev="" url=""
printf '%s\n' "$*" >> "$STUB_DIR/curl-args"
for a in "$@"; do
	[[ $prev == -o || $prev == --output ]] && dest=$a
	case $a in *://*) url=$a ;; esac
	prev=$a
done
[[ -n $dest ]] || exit 22
printf '%s\n' "$url" >> "$STUB_DIR/curl-calls"
case $url in
	*/repos/oven-sh/bun/releases/latest)
		[[ ! -f $STUB_DIR/fail-latest ]] || exit 22
		cp "$STUB_RELEASE/release.json" "$dest" ;;
	*/releases/download/*/SHASUMS256.txt)
		[[ ! -f $STUB_DIR/fail-sums ]] || exit 22
		[[ -f $STUB_RELEASE/SHASUMS256.txt ]] || exit 22
		cp "$STUB_RELEASE/SHASUMS256.txt" "$dest" ;;
	*/releases/download/*)
		[[ ! -f $STUB_DIR/fail-asset ]] || exit 22
		asset=${url##*/}
		[[ -f $STUB_RELEASE/$asset ]] || exit 22
		cp "$STUB_RELEASE/$asset" "$dest" ;;
	*) exit 22 ;;
esac
EOF

	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
[[ ! -f $STUB_DIR/fail-sudo ]] || exit 1
exit 0
EOF

	cat > "$T/bin/uname" <<'EOF'
#!/usr/bin/env bash
[[ $1 == -m ]] || exit 2
printf '%s\n' "${BUN_TEST_ARCH:-x86_64}"
EOF

	# unzip is stubbed with Python's zipfile so the suite runs where unzip/zip are
	# absent (the isolated Docker check). Handles exactly -tqq and -p <zip> <entry>.
	cat > "$T/bin/unzip" <<'EOF'
#!/usr/bin/env bash
case $1 in
-p)
	[[ $# -eq 3 ]] || exit 2
	python3 - "$2" "$3" <<'PYEOF'
import sys
import zipfile
try:
    with zipfile.ZipFile(sys.argv[1]) as archive:
        sys.stdout.buffer.write(archive.read(sys.argv[2]))
except (KeyError, OSError, zipfile.BadZipFile):
    sys.exit(1)
PYEOF
	;;
-tqq)
	[[ $# -eq 2 ]] || exit 2
	python3 - "$2" <<'PYEOF'
import sys
import zipfile
try:
    with zipfile.ZipFile(sys.argv[1]) as archive:
        if archive.testzip() is not None:
            sys.exit(1)
except (OSError, zipfile.BadZipFile):
    sys.exit(1)
PYEOF
	;;
*) exit 2 ;;
esac
EOF
	chmod +x "$T/bin/"*
}

teardown() {
	rm -rf "$T"
}

# Real ZIP payload: bun's release archive contains only <asset>/bun.
make_artifact() {
	local asset=$1
	local entry=${asset%.zip}
	rm -rf "$T/payload/$entry"
	mkdir -p "$T/payload/$entry"
	cat > "$T/payload/$entry/bun" <<'STUB'
#!/usr/bin/env bash
if [[ $1 == --version ]]; then printf 'bun fixture 9.9.9\n'; exit 0; fi
if [[ $1 == completions ]]; then printf '#compdef bun\n' > "$BUN_INSTALL/_bun"; exit 0; fi
exit 1
STUB
	python3 - "$STUB_RELEASE/$asset" "$T/payload/$entry/bun" "$entry/bun" <<'PY'
import sys
import zipfile
out, source, member = sys.argv[1:]
with zipfile.ZipFile(out, "w", zipfile.ZIP_STORED) as archive:
    archive.write(source, member)
PY
	# Publisher SHASUMS256.txt lists every asset; append so both archs stay.
	(cd "$STUB_RELEASE" && sha256sum "$asset" >> SHASUMS256.txt)
}

make_metadata() {
	local mode=${1:-good}
	python3 - "$STUB_RELEASE/release.json" "$STUB_RELEASE/SHASUMS256.txt" "$mode" <<'PY'
import json
import sys

out, sums_path, mode = sys.argv[1:]
with open(sums_path, encoding="utf-8") as handle:
    sums = handle.read().strip()
if mode == "bad-sums":
    sums = sums.replace(sums.split()[0], "f" * 64)
    with open(sums_path, "w", encoding="utf-8") as handle:
        handle.write(sums + "\n")
assets = [
    {"name": "decoy.zip", "browser_download_url": "https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/decoy.zip"},
]
for name in ("bun-linux-x64.zip", "bun-linux-aarch64.zip"):
    assets.append({
        "name": name,
        "browser_download_url": f"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/{name}",
    })
if mode != "no-assets":
    assets.append({"name": "SHASUMS256.txt", "browser_download_url": "https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/SHASUMS256.txt"})
with open(out, "w", encoding="utf-8") as handle:
    document = {"tag_name": "bun-v9.9.9", "assets": assets}
    if mode != "no-tag":
        document["tag_name"] = "bun-v9.9.9"
    else:
        document.pop("tag_name")
    json.dump(document, handle)
PY
}

fresh_release() {
	rm -rf "$T/release" "$T/payload" "$T/home/.bun" "$T/tmp"
	mkdir -p "$T/release" "$T/payload" "$T/home" "$T/tmp"
	rm -f "$STUB_DIR/curl-calls" "$STUB_DIR/sudo-calls" "$STUB_DIR/fail-latest" \
		"$STUB_DIR/fail-sums" "$STUB_DIR/fail-asset" "$STUB_DIR/fail-sudo"
	rm -f "$STUB_RELEASE/SHASUMS256.txt"
	make_artifact bun-linux-x64.zip
	make_artifact bun-linux-aarch64.zip
	make_metadata good
}

call() {
	if OUT="$(env PATH="$T/bin:/usr/bin:/bin" HOME="$T/home" TMPDIR="$T/tmp" \
		STUB_DIR="$STUB_DIR" STUB_RELEASE="$STUB_RELEASE" \
		BUN_TEST_ARCH="${BUN_TEST_ARCH:-x86_64}" \
		bash "$SRC" install 2>"$T/stderr")"; then
		RC=0
	else
		RC=$?
	fi
	ERR="$(cat "$T/stderr")"
}

binary() { printf '%s/.bun/bin/bun\n' "$T/home"; }
no_install() { [[ ! -e $(binary) ]]; }

@test 'an installed bun skips without network or sudo' {
	fresh_release
	mkdir -p "$(dirname "$(binary)")"
	printf '#!/usr/bin/env bash\nprintf "bun fixture 9.9.9\\n"\n' > "$(binary)"
	chmod +x "$(binary)"
	call
	[[ $RC -eq 0 && $OUT == *"skip: bun already installed"* &&
		! -s "$STUB_DIR/curl-calls" && ! -s "$STUB_DIR/sudo-calls" ]] ||
		diagnose "skip guard (rc=$RC out=[$OUT])"
}

@test 'a verified x86_64 artifact installs with three downloads' {
	fresh_release
	BUN_TEST_ARCH=x86_64
	call
	[[ $RC -eq 0 && -x $(binary) && -s "$T/home/.bun/_bun" &&
		$OUT == *"installed: bun bun fixture 9.9.9"* &&
		"$($(binary) --version)" == "bun fixture 9.9.9" ]] &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 3 ]] &&
		grep -Fxq "https://api.github.com/repos/oven-sh/bun/releases/latest" "$STUB_DIR/curl-calls" &&
		grep -Fxq "https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/SHASUMS256.txt" "$STUB_DIR/curl-calls" &&
		grep -Fxq "https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip" "$STUB_DIR/curl-calls" &&
		[[ $(grep -cF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-args") -eq 3 ]] ||
		diagnose "verified x86_64 install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a verified aarch64 artifact installs with three downloads' {
	fresh_release
	BUN_TEST_ARCH=aarch64
	call
	[[ $RC -eq 0 && -x $(binary) && -s "$T/home/.bun/_bun" &&
		$OUT == *"installed: bun bun fixture 9.9.9"* &&
		"$($(binary) --version)" == "bun fixture 9.9.9" ]] &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 3 ]] &&
		grep -Fxq "https://api.github.com/repos/oven-sh/bun/releases/latest" "$STUB_DIR/curl-calls" &&
		grep -Fxq "https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/SHASUMS256.txt" "$STUB_DIR/curl-calls" &&
		grep -Fxq "https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-aarch64.zip" "$STUB_DIR/curl-calls" &&
		[[ $(grep -cF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-args") -eq 3 ]] ||
		diagnose "verified aarch64 install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'bun_version resolves ~/.bun/bin without rc files' {
	fresh_release
	call
	VERSION="$(env PATH="$T/bin:/usr/bin:/bin" HOME="$T/home" bash -c \
		'source "$1"; bun_version' _ "$SRC" 2>/dev/null)"
	[[ $VERSION == "bun fixture 9.9.9" ]] || diagnose "version guard (got [$VERSION])"
}

@test 'a tampered checksum rejects the artifact' {
	fresh_release
	make_metadata bad-sums
	call
	[[ $RC -ne 0 && $ERR == *"checksum mismatch"* ]] && no_install ||
		diagnose "tampered checksum (rc=$RC err=[$ERR])"
}

@test 'an absent publisher checksum fails closed' {
	fresh_release
	rm -f "$STUB_RELEASE/SHASUMS256.txt"
	call
	[[ $RC -ne 0 && $ERR == *"cannot download checksum"* ]] && no_install ||
		diagnose "absent checksum (rc=$RC err=[$ERR])"
}

@test 'a release without the SHASUMS256.txt asset is rejected' {
	fresh_release
	make_metadata no-assets
	call
	[[ $RC -ne 0 && $ERR == *"error: bun:"* ]] && no_install ||
		diagnose "missing checksum asset (rc=$RC err=[$ERR])"
}

@test 'a release without a tag is rejected' {
	fresh_release
	make_metadata no-tag
	call
	[[ $RC -ne 0 && $ERR == *"error: bun:"* ]] && no_install ||
		diagnose "missing tag (rc=$RC err=[$ERR])"
}

@test 'a failed latest-release request aborts' {
	fresh_release
	touch "$STUB_DIR/fail-latest"
	call
	[[ $RC -ne 0 && $ERR == *"error: bun:"* ]] && no_install ||
		diagnose "fail-latest (rc=$RC err=[$ERR])"
}

@test 'a failed checksum download aborts' {
	fresh_release
	touch "$STUB_DIR/fail-sums"
	call
	[[ $RC -ne 0 && $ERR == *"error: bun:"* ]] && no_install ||
		diagnose "fail-sums (rc=$RC err=[$ERR])"
}

@test 'a failed artifact download aborts' {
	fresh_release
	touch "$STUB_DIR/fail-asset"
	call
	[[ $RC -ne 0 && $ERR == *"error: bun:"* ]] && no_install ||
		diagnose "fail-asset (rc=$RC err=[$ERR])"
}

@test 'a valid archive without the bun binary is rejected' {
	fresh_release
	python3 - "$STUB_RELEASE/bun-linux-x64.zip" <<'PY'
import sys
import zipfile
with zipfile.ZipFile(sys.argv[1], "w", zipfile.ZIP_STORED) as archive:
    archive.writestr("bun-linux-x64/README", "nope\n")
PY
	(cd "$STUB_RELEASE" && sha256sum bun-linux-x64.zip > SHASUMS256.txt)
	make_metadata good
	call
	[[ $RC -ne 0 && $ERR == *"has no bun binary"* ]] && no_install ||
		diagnose "archive missing binary (rc=$RC err=[$ERR])"
}

@test 'an unsupported architecture is named in the error' {
	fresh_release
	BUN_TEST_ARCH=riscv64
	call
	[[ $RC -ne 0 && $ERR == *"unsupported architecture: riscv64"* ]] && no_install ||
		diagnose "unsupported architecture (rc=$RC err=[$ERR])"
}
