#!/usr/bin/env bats
#
# pnpm.bats — hermetic use-case tests for issue #8.
# Black-box: asserts status, output, downloads and files, never helper names.
# curl and uname are local stubs; fixtures are built with real tar/sha256sum;
# HOME and TMPDIR are sandboxed. No network or system directories are touched.
# PNPM_SRC can override the script under test. Fail-closed: any failure exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${PNPM_SRC:-$ROOT/provision/application/pnpm/pnpm.sh}"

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
	*/repos/pnpm/pnpm/releases/latest)
		[[ ! -f $STUB_DIR/fail-latest ]] || exit 22
		cp "$STUB_RELEASE/release.json" "$dest" ;;
	*/releases/download/*)
		[[ ! -f $STUB_DIR/fail-asset ]] || exit 22
		asset=${url##*/}
		[[ -f $STUB_RELEASE/$asset ]] || exit 22
		cp "$STUB_RELEASE/$asset" "$dest" ;;
	*) exit 22 ;;
esac
EOF

	cat > "$T/bin/uname" <<'EOF'
#!/usr/bin/env bash
[[ $1 == -m ]] || exit 2
printf '%s\n' "${PNPM_TEST_ARCH:-x86_64}"
EOF
	chmod +x "$T/bin/"*
}

teardown() {
	rm -rf "$T"
}

make_metadata() {
	local mode=${1:-good} include=${2:-yes}
	python3 - "$STUB_RELEASE/release.json" "$STUB_RELEASE" "$mode" "$include" <<'PY'
import hashlib
import json
import os
import sys

out, release_dir, mode, include = sys.argv[1:]
assets = [{
    "name": "decoy.tar.gz",
    "digest": "sha256:" + "a" * 64,
    "browser_download_url": "https://github.com/pnpm/pnpm/releases/download/v12.21.0/decoy.tar.gz",
}]
if include == "yes":
    for name in ("pnpm-linux-x64.tar.gz", "pnpm-linux-arm64.tar.gz"):
        with open(os.path.join(release_dir, name), "rb") as f:
            digest = hashlib.sha256(f.read()).hexdigest()
        item = {"name": name}
        if mode == "good":
            item["digest"] = "sha256:" + digest
        elif mode == "malformed":
            item["digest"] = "sha256:not-a-digest"
        elif mode == "badurl":
            item["digest"] = "sha256:" + digest
            item["browser_download_url"] = "https://evil.example/" + name
        # mode == "missing" omits the digest entirely
        if mode != "badurl":
            item["browser_download_url"] = (
                "https://github.com/pnpm/pnpm/releases/download/v12.21.0/" + name
            )
        assets.append(item)
with open(out, "w", encoding="utf-8") as f:
    json.dump({"tag_name": "v12.21.0", "assets": assets}, f)
PY
}

fresh_release() {
	rm -rf "$T/release" "$T/payload" "$T/home/.local" "$T/tmp"
	mkdir -p "$T/release" "$T/payload" "$T/home" "$T/tmp"
	rm -f "$STUB_DIR/curl-calls" "$STUB_DIR/fail-latest" "$STUB_DIR/fail-asset"
	local asset
	for asset in pnpm-linux-x64.tar.gz pnpm-linux-arm64.tar.gz; do
		printf '#!/usr/bin/env bash\nprintf "fake-pnpm 12.21.0\\n"\n' > "$T/payload/pnpm"
		chmod +x "$T/payload/pnpm"
		tar -czf "$T/release/$asset" -C "$T/payload" pnpm
	done
	make_metadata good yes
}

call() {
	if OUT="$(env PATH="$T/bin:/usr/bin:/bin" HOME="$T/home" TMPDIR="$T/tmp" \
		STUB_DIR="$STUB_DIR" STUB_RELEASE="$STUB_RELEASE" \
		PNPM_TEST_ARCH="${PNPM_TEST_ARCH:-x86_64}" \
		bash "$SRC" install 2>"$T/stderr")"; then
		RC=0
	else
		RC=$?
	fi
	ERR="$(cat "$T/stderr")"
}

binary() { printf '%s/.local/bin/pnpm\n' "$T/home"; }

no_install() { [[ ! -e $(binary) ]]; }

@test 'an installed pnpm skips without any network call' {
	fresh_release
	mkdir -p "$(dirname "$(binary)")"
	printf '#!/usr/bin/env bash\nprintf "fake-pnpm 12.21.0\\n"\n' > "$(binary)"
	chmod +x "$(binary)"
	call
	[[ $RC -eq 0 && $OUT == *"skip: pnpm already installed"* &&
		! -s "$STUB_DIR/curl-calls" ]] ||
		diagnose "skip guard (rc=$RC out=[$OUT] calls=[$(cat "$STUB_DIR/curl-calls" 2>/dev/null)])"
}

@test 'a verified x86_64 artifact installs with two downloads' {
	fresh_release
	PNPM_TEST_ARCH=x86_64
	call
	[[ $RC -eq 0 && -x $(binary) && $OUT == *"installed: pnpm fake-pnpm 12.21.0"* &&
		"$($(binary) --version)" == "fake-pnpm 12.21.0" ]] &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 2 ]] &&
		grep -Fxq "https://api.github.com/repos/pnpm/pnpm/releases/latest" "$STUB_DIR/curl-calls" &&
		grep -Fxq "https://github.com/pnpm/pnpm/releases/download/v12.21.0/pnpm-linux-x64.tar.gz" "$STUB_DIR/curl-calls" &&
		[[ $(grep -cF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-args") -eq 2 ]] ||
		diagnose "verified x86_64 install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a verified arm64 artifact installs with two downloads' {
	fresh_release
	PNPM_TEST_ARCH=aarch64
	call
	[[ $RC -eq 0 && -x $(binary) && $OUT == *"installed: pnpm fake-pnpm 12.21.0"* &&
		"$($(binary) --version)" == "fake-pnpm 12.21.0" ]] &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 2 ]] &&
		grep -Fxq "https://api.github.com/repos/pnpm/pnpm/releases/latest" "$STUB_DIR/curl-calls" &&
		grep -Fxq "https://github.com/pnpm/pnpm/releases/download/v12.21.0/pnpm-linux-arm64.tar.gz" "$STUB_DIR/curl-calls" &&
		[[ $(grep -cF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-args") -eq 2 ]] ||
		diagnose "verified aarch64 install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'pnpm_version resolves ~/.local/bin without rc files' {
	fresh_release
	call
	VERSION="$(env PATH="$T/bin:/usr/bin:/bin" HOME="$T/home" bash -c \
		'source "$1"; pnpm_version' _ "$SRC" 2>/dev/null)"
	[[ $VERSION == "fake-pnpm 12.21.0" ]] || diagnose "version guard (got [$VERSION])"
}

@test 'tampered bytes are rejected with nothing installed' {
	fresh_release
	printf 'evil-bytes\n' > "$T/release/pnpm-linux-x64.tar.gz"
	call
	[[ $RC -ne 0 && $ERR == *"checksum mismatch"* ]] && no_install ||
		diagnose "tampered tarball (rc=$RC err=[$ERR])"
}

@test 'missing digest metadata is rejected' {
	fresh_release
	make_metadata missing yes
	call
	[[ $RC -ne 0 && $ERR == *"error: pnpm:"* ]] && no_install ||
		diagnose "missing metadata (rc=$RC err=[$ERR])"
}

@test 'malformed digest metadata is rejected' {
	fresh_release
	make_metadata malformed yes
	call
	[[ $RC -ne 0 && $ERR == *"error: pnpm:"* ]] && no_install ||
		diagnose "malformed metadata (rc=$RC err=[$ERR])"
}

@test 'untrusted download URL metadata is rejected' {
	fresh_release
	make_metadata badurl yes
	call
	[[ $RC -ne 0 && $ERR == *"error: pnpm:"* ]] && no_install ||
		diagnose "badurl metadata (rc=$RC err=[$ERR])"
}

@test 'a release without the pnpm asset is rejected' {
	fresh_release
	make_metadata good no
	call
	[[ $RC -ne 0 && $ERR == *"pnpm-linux-x64.tar.gz"* ]] && no_install ||
		diagnose "absent asset (rc=$RC err=[$ERR])"
}

@test 'a failed metadata download aborts' {
	fresh_release
	touch "$STUB_DIR/fail-latest"
	call
	[[ $RC -ne 0 && $ERR == *"cannot download release metadata"* ]] && no_install ||
		diagnose "failed metadata download (rc=$RC err=[$ERR])"
}

@test 'a failed asset download aborts' {
	fresh_release
	touch "$STUB_DIR/fail-asset"
	call
	[[ $RC -ne 0 && $ERR == *"cannot download pnpm-linux-x64.tar.gz"* ]] && no_install ||
		diagnose "failed asset download (rc=$RC err=[$ERR])"
}

@test 'a valid archive without the pnpm binary is rejected' {
	fresh_release
	rm -rf "$T/payload" && mkdir -p "$T/payload"
	printf 'nope\n' > "$T/payload/README"
	tar -czf "$T/release/pnpm-linux-x64.tar.gz" -C "$T/payload" README
	make_metadata good yes
	call
	[[ $RC -ne 0 && $ERR == *"has no pnpm binary"* ]] && no_install ||
		diagnose "archive missing binary (rc=$RC err=[$ERR])"
}

@test 'an unsupported architecture gets a named error' {
	fresh_release
	PNPM_TEST_ARCH=riscv64
	call
	[[ $RC -ne 0 && $ERR == *"unsupported architecture: riscv64"* ]] && no_install ||
		diagnose "unsupported architecture (rc=$RC err=[$ERR])"
}
