#!/usr/bin/env bats
#
# bitwarden-cli.bats — hermetic use-case tests for issue #90.
# The CLI moves from snap to a checksum-verified release artifact. curl, sudo,
# apt, uname and ln are local stubs; the release zip is built from a local fake
# binary; HOME, TMPDIR and the /usr/local/bin symlink target are sandboxed.
# No network, host install prefix or system-mutating command is touched.
# BW_SRC overrides the script under test.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${BW_SRC:-$ROOT/provision/application/bitwarden-cli/bitwarden-cli.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	REAL_RM="$(command -v rm)"
	mkdir -p "$T/bin" "$T/sysbin" "$T/stubs" "$T/release" "$T/payload" \
		"$T/home" "$T/tmp" "$T/root/usr/local/bin"
	STUB_DIR="$T/stubs"
	STUB_RELEASE="$T/release"
	SANDBOX_ROOT="$T/root"
	export STUB_DIR STUB_RELEASE SANDBOX_ROOT

	# Closed set of real tools; anything touching network/system is stubbed in $T/bin.
	for b in awk bash basename cat chmod cp cut diff dirname env find grep head \
		mkdir mktemp mv python3 rm sha256sum sort tail tr; do
		src_bin="$(command -v "$b")" || { printf 'error: missing tool %s\n' "$b" >&2; return 1; }
		ln -s "$src_bin" "$T/sysbin/$b"
	done

	cat >"$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
url= dest=
printf '%s\n' "$*" >>"$STUB_DIR/curl-args"
while [[ $# -gt 0 ]]; do
	case $1 in
	-o|--output) dest=$2; shift 2 ;;
	-*) shift ;;
	*) url=$1; shift ;;
	esac
done
printf '%s\n' "$url" >>"$STUB_DIR/curl-calls"
case $url in
	*api.github.com*/releases*)
		[[ -f $STUB_DIR/fail-metadata ]] && exit 22
		cp "$STUB_RELEASE/releases.json" "$dest" ;;
	*/releases/download/*)
		[[ -f $STUB_DIR/fail-asset ]] && exit 22
		asset=${url##*/}
		[[ -f $STUB_RELEASE/$asset ]] || exit 22
		cp "$STUB_RELEASE/$asset" "$dest" ;;
	*) exit 22 ;;
esac
EOF

	cat >"$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_DIR/sudo-calls"
exec "$@"
EOF

	cat >"$T/bin/apt" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_DIR/apt-calls"
exit 0
EOF

	cat >"$T/bin/uname" <<'EOF'
#!/usr/bin/env bash
arch=x86_64
[[ -f $STUB_DIR/arch ]] && arch="$(cat "$STUB_DIR/arch")"
case $1 in
	-m) printf '%s\n' "$arch" ;;
	-s) printf 'Linux\n' ;;
	*) printf '%s\n' "$arch" ;;
esac
EOF

	# Redirect only the absolute /usr/local/bin target into the sandbox.
	cat >"$T/bin/ln" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_DIR/ln-calls"
args=()
for a in "$@"; do
	case $a in
	/usr/local/bin/*) a="$SANDBOX_ROOT$a" ;;
	esac
	args+=("$a")
done
exec /bin/ln "${args[@]}"
EOF

	cat >"$T/bin/bw" <<'EOF'
#!/usr/bin/env bash
printf 'snap-bw 1.2.3\n'
EOF

	cat >"$T/bin/snap" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_DIR/snap-calls"
exit 0
EOF

	# Minimal unzip: the fixture zip is opaque here; the payload file models its
	# bw entry. Keeps this test independent of a host unzip binary.
	cat >"$T/bin/unzip" <<'EOF'
#!/usr/bin/env bash
case $1 in
-tqq)
	[[ -f $STUB_DIR/invalid_zip ]] && exit 1
	[[ -s $2 ]] || exit 1
	exit 0
	;;
-p)
	[[ $3 == bw ]] || exit 1
	[[ -f $STUB_DIR/no_bw ]] && exit 1
	cat "$STUB_RELEASE/bw-payload"
	exit $?
	;;
*) exit 1 ;;
esac
EOF

	chmod +x "$T/bin/"*

	cat >"$T/source-only.sh" <<'EOF'
#!/usr/bin/env bash
source "$1"
EOF
}

teardown() {
	"$REAL_RM" -rf "$T"
}

# Build both release zips, a fake bw binary and matching GitHub-style digests.
fresh_release() {
	"$REAL_RM" -rf "$T/release" "$T/payload" "$T/home/.local" "$T/tmp" "$T/root"
	mkdir -p "$T/release" "$T/payload" "$T/home" "$T/tmp" "$T/root/usr/local/bin"
	"$REAL_RM" -f "$STUB_DIR/curl-calls" "$STUB_DIR/sudo-calls" \
		"$STUB_DIR/apt-calls" "$STUB_DIR/ln-calls" "$STUB_DIR/fail-metadata" \
		"$STUB_DIR/fail-asset" "$STUB_DIR/invalid_zip" "$STUB_DIR/no_bw" \
		"$STUB_DIR/snap-calls" "$STUB_DIR/arch"
	printf '#!/usr/bin/env bash\nprintf "verified-bw 2026.11.1\\n"\n' >"$T/payload/bw"
	cp "$T/payload/bw" "$STUB_RELEASE/bw-payload"
	chmod +x "$T/payload/bw"
	python3 - "$T/release" "$T/payload/bw" <<'PY'
import hashlib
import json
import pathlib
import sys
import zipfile

out = pathlib.Path(sys.argv[1])
payload = pathlib.Path(sys.argv[2])
names = {
    "amd64": "bw-bit-linux-2026.11.1.zip",
    "arm64": "bw-bit-linux-arm64-2026.11.1.zip",
}
assets = []
for arch, name in names.items():
    archive = out / name
    with zipfile.ZipFile(archive, "w") as zf:
        zf.write(payload, "bw")
    assets.append({
        "name": name,
        "browser_download_url": (
            "https://github.com/bitwarden/clients/releases/download/"
            f"cli-v2026.11.1/{name}"
        ),
        "digest": "sha256:" + hashlib.sha256(archive.read_bytes()).hexdigest(),
    })
releases = [
    {"tag_name": "web-v2026.11.2", "assets": []},
    {"tag_name": "cli-v2026.11.1", "assets": assets},
]
(out / "releases.json").write_text(json.dumps(releases), encoding="utf-8")
PY
}

run_install() {
	local cmd=${1:-install}
	if OUT="$(env PATH="$T/bin:$T/sysbin" HOME="$T/home" TMPDIR="$T/tmp" \
		STUB_DIR="$STUB_DIR" STUB_RELEASE="$STUB_RELEASE" \
		SANDBOX_ROOT="$SANDBOX_ROOT" bash "$SRC" "$cmd" 2>"$T/stderr")"; then
		RC=0
	else
		RC=$?
	fi
	ERR="$(cat "$T/stderr")"
}

no_install() { [[ ! -e $T/home/.local/bin/bw ]]; }
tmp_empty() { [[ -z $(find "$T/tmp" -mindepth 1 -print -quit 2>/dev/null) ]]; }
curl_urls() { sed 's/?.*//' "$STUB_DIR/curl-calls" 2>/dev/null | sort; }

@test 'a fresh amd64 install links the verified binary into /usr/local/bin' {
	fresh_release
	run_install install
	[[ $RC -eq 0 && $OUT == *"installed: bitwarden-cli"* &&
		-x $T/home/.local/bin/bw && -x $T/root/usr/local/bin/bw ]] &&
		[[ "$("$T/home/.local/bin/bw" --version)" == "verified-bw 2026.11.1" ]] &&
		[[ "$(env PATH="$T/root/usr/local/bin:$T/sysbin" bw --version 2>/dev/null)" == "verified-bw 2026.11.1" ]] &&
		grep -qF -- "-sf $T/home/.local/bin/bw /usr/local/bin/bw" "$STUB_DIR/ln-calls" &&
		grep -qF 'install -y unzip' "$STUB_DIR/apt-calls" && tmp_empty ||
		diagnose "fresh amd64 (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'install downloads only release metadata and the verified artifact' {
	fresh_release
	run_install install
	[[ $(wc -l < "$STUB_DIR/curl-calls" 2>/dev/null || printf '0\n') -eq 2 ]] &&
		! grep -qvE '(api\.github\.com/repos/bitwarden/clients/releases(\?per_page=100)?|releases/download/cli-v2026\.11\.1/bw-bit-linux-2026\.11\.1\.zip)$' "$STUB_DIR/curl-calls" &&
		[[ $(grep -cF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-args") -eq 2 ]] ||
		diagnose "download discipline (calls=[$(cat "$STUB_DIR/curl-calls" 2>/dev/null)])"
}

@test 'a rerun skips an installed CLI without downloading anything' {
	fresh_release
	mkdir -p "$T/home/.local/bin"
	printf '#!/usr/bin/env bash\nprintf "verified-bw 2026.11.1\\n"\n' >"$T/home/.local/bin/bw"
	chmod +x "$T/home/.local/bin/bw"
	run_install install
	[[ $RC -eq 0 && $OUT == *"skip: bitwarden-cli already installed"* &&
		! -s "$STUB_DIR/curl-calls" ]] ||
		diagnose "skip guard (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a tampered artifact fails closed without installing' {
	fresh_release
	printf 'evil bytes\n' >"$T/release/bw-bit-linux-2026.11.1.zip"
	run_install install
	[[ $RC -ne 0 && $ERR == *"checksum mismatch"* ]] && no_install && tmp_empty ||
		diagnose "tampered artifact (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'missing integrity material fails closed' {
	fresh_release
	python3 - "$T/release/releases.json" <<'PY'
import json
import pathlib
import sys

path = pathlib.Path(sys.argv[1])
releases = json.loads(path.read_text(encoding="utf-8"))
releases[1]["assets"][0]["digest"] = ""
path.write_text(json.dumps(releases), encoding="utf-8")
PY
	run_install install
	[[ $RC -ne 0 && $ERR == *"error: bitwarden-cli:"* ]] && no_install && tmp_empty ||
		diagnose "missing digest (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a metadata download failure fails closed' {
	fresh_release
	: >"$STUB_DIR/fail-metadata"
	run_install install
	[[ $RC -ne 0 && $ERR == *"cannot download release metadata"* ]] && no_install && tmp_empty ||
		diagnose "metadata failure (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'an artifact download failure fails closed' {
	fresh_release
	: >"$STUB_DIR/fail-asset"
	run_install install
	[[ $RC -ne 0 && $ERR == *"cannot download bw-bit-linux-2026.11.1.zip"* ]] && no_install && tmp_empty ||
		diagnose "artifact failure (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'an invalid archive fails closed despite a matching digest' {
	fresh_release
	: >"$STUB_DIR/invalid_zip"
	run_install install
	[[ $RC -ne 0 && $ERR == *"invalid ZIP archive"* ]] && no_install && tmp_empty ||
		diagnose "invalid archive (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'an archive without bw fails closed' {
	fresh_release
	: >"$STUB_DIR/no_bw"
	run_install install
	[[ $RC -ne 0 && $ERR == *"archive has no bw binary"* ]] && no_install && tmp_empty ||
		diagnose "archive missing bw (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'an unsupported architecture fails before any download' {
	fresh_release
	printf 'riscv64\n' >"$STUB_DIR/arch"
	run_install install
	[[ $RC -ne 0 && $ERR == *"unsupported architecture: riscv64"* ]] &&
		no_install && tmp_empty && [[ ! -s "$STUB_DIR/curl-calls" ]] ||
		diagnose "unsupported arch (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'arm64 uses the arm64 release artifact' {
	fresh_release
	printf 'aarch64\n' >"$STUB_DIR/arch"
	run_install install
	[[ $RC -eq 0 && -x $T/home/.local/bin/bw ]] &&
		grep -qF 'bw-bit-linux-arm64-2026.11.1.zip' "$STUB_DIR/curl-calls" ||
		diagnose "arm64 (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a snap-installed bw on PATH does not satisfy the verified-install guard' {
	fresh_release
	run_install install
	[[ $RC -eq 0 && $OUT == *"verified-bw 2026.11.1"* &&
		"$("$T/home/.local/bin/bw" --version)" == "verified-bw 2026.11.1" ]] &&
		[[ ! -e "$STUB_DIR/snap-calls" ]] ||
		diagnose "existing snap (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'the version command reports the verified install' {
	fresh_release
	run_install install
	run_install version
	[[ $RC -eq 0 && $OUT == 'verified-bw 2026.11.1' ]] ||
		diagnose "version dispatch (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'sourcing the script writes nothing' {
	fresh_release
	env PATH="$T/bin:$T/sysbin" HOME="$T/home" TMPDIR="$T/tmp" \
		STUB_DIR="$STUB_DIR" STUB_RELEASE="$STUB_RELEASE" SANDBOX_ROOT="$SANDBOX_ROOT" \
		bash "$T/source-only.sh" "$SRC" >/dev/null 2>&1
	source_rc=$?
	[[ $source_rc -eq 0 && ! -e "$STUB_DIR/curl-calls" && ! -e "$STUB_DIR/apt-calls" ]] ||
		diagnose "source-only (rc=$source_rc)"
}
