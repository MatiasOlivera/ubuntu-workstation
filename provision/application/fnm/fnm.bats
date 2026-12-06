#!/usr/bin/env bats
#
# fnm.bats — hermetic use-case tests for issue #47.
# Black-box assertions cover status, output, network calls, and files. curl,
# sudo, uname, and unzip are local stubs; HOME and TMPDIR are sandboxed.
# Fixtures contain a tiny ZIP with a real sha256sum digest. No network or
# system directories are touched. FNM_SRC can override the script under test.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${FNM_SRC:-$ROOT/provision/application/fnm/fnm.sh}"
CONFIG_SRC="${FNM_CONFIG_SRC:-$ROOT/provision/application/fnm/fnm-config.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/sysbin" "$T/home" "$T/tmp" "$T/stubs"
	export STUB_DIR="$T/stubs"

	# Closed set of real tools used by the installer. Network, sudo, uname, and
	# unzip are provided by local stubs in $T/bin.
	for b in awk basename bash cat chmod cmp cp dirname env find grep head ln mkdir mktemp mv python3 rm sha256sum tr uname; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done

	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
dest="" prev="" url=""
printf '%s\n' "$*" >> "$STUB_DIR/curl-args"
for arg in "$@"; do
	[[ $prev == "-o" || $prev == "--output" ]] && dest=$arg
	case $arg in http://* | https://*) url=$arg ;; esac
	prev=$arg
done
printf '%s\n' "$url" >> "$STUB_DIR/curl-calls"
case $url in
	*/repos/Schniz/fnm/releases/latest)
		if [[ -f $STUB_DIR/fail-api ]]; then
			[[ -z $dest ]] || printf '{partial' > "$dest"
			exit 22
		fi
		if [[ -n $dest ]]; then
			cp "$STUB_DIR/release.json" "$dest"
		else
			cat "$STUB_DIR/release.json"
		fi
		;;
	*/releases/download/*)
		[[ -n $dest ]] || exit 22
		if [[ -f $STUB_DIR/fail-asset ]]; then
			printf 'partial artifact bytes\n' > "$dest"
			exit 22
		fi
		if [[ -f $STUB_DIR/tamper-asset ]]; then
			printf 'tampered artifact bytes\n' > "$dest"
		else
			cp "$STUB_DIR/artifact.zip" "$dest"
		fi
		;;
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
case $1 in
	-m) printf '%s\n' "${FNM_TEST_ARCH:-x86_64}" ;;
	*) exit 2 ;;
esac
EOF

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
except KeyError:
    print(f"caution: filename not matched: {sys.argv[2]}", file=sys.stderr)
    sys.exit(1)
except (OSError, zipfile.BadZipFile):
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

make_artifact() {
	local asset=$1 layout=${2:-nested} member
	member="${asset%.zip}/fnm"
	[[ $layout == root ]] && member=fnm
	python3 - "$STUB_DIR/artifact.zip" "$STUB_DIR/fnm-fixture" "$member" <<'PYEOF'
import sys
import zipfile
out, expected, member = sys.argv[1:]
payload = b"#!/usr/bin/env bash\nprintf 'fnm fixture 9.9.9\\n'\n"
with open(expected, "wb") as f:
    f.write(payload)
with zipfile.ZipFile(out, "w", zipfile.ZIP_STORED) as archive:
    archive.writestr(member, payload)
PYEOF
}

make_metadata() {
	local asset=$1 digest_mode=${2:-good} include_asset=${3:-yes}
	local digest
	digest="$(sha256sum "$STUB_DIR/artifact.zip")"
	digest=${digest%% *}
	case $digest_mode in
		good) digest="sha256:$digest" ;;
		missing) digest="" ;;
		malformed) digest="sha256:not-a-digest" ;;
		*) return 2 ;;
	esac
	python3 - "$STUB_DIR/release.json" "$asset" "$digest" "$include_asset" <<'PYEOF'
import json
import sys
out, name, digest, include_asset = sys.argv[1:]
assets = [{
    "name": "decoy.zip",
    "digest": "sha256:" + "a" * 64,
    "browser_download_url": "https://github.com/Schniz/fnm/releases/download/v9.9.9/decoy.zip",
}]
if include_asset == "yes":
    item = {
        "name": name,
        "browser_download_url": "https://github.com/Schniz/fnm/releases/download/v9.9.9/" + name,
    }
    if digest:
        item["digest"] = digest
    assets.append(item)
with open(out, "w", encoding="utf-8") as f:
    json.dump({"tag_name": "v9.9.9", "assets": assets}, f)
PYEOF
}

fresh_case() {
	rm -rf "$T/home" "$T/tmp"
	mkdir -p "$T/home" "$T/tmp"
	rm -f "$STUB_DIR/curl-calls" "$STUB_DIR/sudo-calls" \
		"$STUB_DIR/fail-api" "$STUB_DIR/fail-asset" "$STUB_DIR/fail-sudo" \
		"$STUB_DIR/tamper-asset"
}

prepare_case() {
	local arch=${1:-x86_64} layout=${2:-nested} asset
	fresh_case
	case $arch in
		x86_64 | amd64) asset=fnm-linux.zip ;;
		aarch* | arm64 | armv8*) asset=fnm-arm64.zip ;;
		arm | armv7*) asset=fnm-arm32.zip ;;
		*) asset=fnm-linux.zip ;;
	esac
	make_artifact "$asset" "$layout"
	make_metadata "$asset"
	export FNM_TEST_ARCH="$arch"
}

call_installer() {
	if OUT="$(env PATH="$T/bin:$T/sysbin" HOME="$T/home" TMPDIR="$T/tmp" \
		STUB_DIR="$STUB_DIR" FNM_TEST_ARCH="$FNM_TEST_ARCH" \
		bash "$SRC" install 2>"$T/stderr")"; then
		RC=0
	else
		RC=$?
	fi
	ERR="$(cat "$T/stderr")"
}

binary_path() {
	printf '%s/.local/share/fnm/fnm\n' "$T/home"
}

tmp_is_empty() {
	[[ -z $(find "$T/tmp" -mindepth 1 -print -quit) ]]
}

install_case() {
	prepare_case "$1" nested
	call_installer
}

@test 'an existing installation skips before dependencies or network' {
	fresh_case
	mkdir -p "$T/home/.local/share/fnm"
	cat > "$(binary_path)" <<'EOF'
#!/usr/bin/env bash
printf 'fnm fixture 9.9.9\n'
EOF
	chmod +x "$(binary_path)"
	call_installer
	[[ $RC -eq 0 && $OUT == *"skip: fnm already installed"* &&
		! -s "$STUB_DIR/curl-calls" && ! -s "$STUB_DIR/sudo-calls" ]] ||
		diagnose "skip guard (rc=$RC out=[$OUT])"
}

@test 'a verified x86_64 artifact installs and runs' {
	install_case x86_64
	[[ $RC -eq 0 && -x $(binary_path) &&
		$OUT == *"installed: fnm"* && $("$(binary_path)" --version) == "fnm fixture 9.9.9" ]] &&
		cmp -s "$(binary_path)" "$STUB_DIR/fnm-fixture" && [[ ! -s $T/stderr ]] &&
		grep -Fxq "https://api.github.com/repos/Schniz/fnm/releases/latest" "$STUB_DIR/curl-calls" &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 2 ]] &&
		grep -Fxq "https://github.com/Schniz/fnm/releases/download/v9.9.9/fnm-linux.zip" "$STUB_DIR/curl-calls" &&
		[[ $(grep -cF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-args") -eq 2 ]] ||
		diagnose "verified x86_64 install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a verified aarch64 artifact installs and runs' {
	install_case aarch64
	[[ $RC -eq 0 && -x $(binary_path) &&
		$OUT == *"installed: fnm"* && $("$(binary_path)" --version) == "fnm fixture 9.9.9" ]] &&
		cmp -s "$(binary_path)" "$STUB_DIR/fnm-fixture" && [[ ! -s $T/stderr ]] &&
		grep -Fxq "https://api.github.com/repos/Schniz/fnm/releases/latest" "$STUB_DIR/curl-calls" &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 2 ]] &&
		grep -Fxq "https://github.com/Schniz/fnm/releases/download/v9.9.9/fnm-arm64.zip" "$STUB_DIR/curl-calls" ||
		diagnose "verified aarch64 install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a verified armv8l artifact installs and runs' {
	install_case armv8l
	[[ $RC -eq 0 && -x $(binary_path) &&
		$OUT == *"installed: fnm"* && $("$(binary_path)" --version) == "fnm fixture 9.9.9" ]] &&
		cmp -s "$(binary_path)" "$STUB_DIR/fnm-fixture" && [[ ! -s $T/stderr ]] &&
		grep -Fxq "https://api.github.com/repos/Schniz/fnm/releases/latest" "$STUB_DIR/curl-calls" &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 2 ]] &&
		grep -Fxq "https://github.com/Schniz/fnm/releases/download/v9.9.9/fnm-arm64.zip" "$STUB_DIR/curl-calls" ||
		diagnose "verified armv8l install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a verified armv7l artifact installs and runs' {
	install_case armv7l
	[[ $RC -eq 0 && -x $(binary_path) &&
		$OUT == *"installed: fnm"* && $("$(binary_path)" --version) == "fnm fixture 9.9.9" ]] &&
		cmp -s "$(binary_path)" "$STUB_DIR/fnm-fixture" && [[ ! -s $T/stderr ]] &&
		grep -Fxq "https://api.github.com/repos/Schniz/fnm/releases/latest" "$STUB_DIR/curl-calls" &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 2 ]] &&
		grep -Fxq "https://github.com/Schniz/fnm/releases/download/v9.9.9/fnm-arm32.zip" "$STUB_DIR/curl-calls" ||
		diagnose "verified armv7l install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'the root-entry ZIP layout installs' {
	prepare_case x86_64 root
	call_installer
	[[ $RC -eq 0 && -x $(binary_path) && ! -s $T/stderr ]] ||
		diagnose "root-entry ZIP layout (rc=$RC err=[$ERR])"
}

@test 'a release without a matching asset is rejected' {
	prepare_case x86_64 nested
	make_metadata fnm-linux.zip good no
	call_installer
	[[ $RC -ne 0 && $ERR == *asset* && ! -e $(binary_path) ]] && tmp_is_empty ||
		diagnose "missing asset (rc=$RC err=[$ERR])"
}

@test 'a missing digest is rejected' {
	prepare_case x86_64 nested
	make_metadata fnm-linux.zip missing
	call_installer
	[[ $RC -ne 0 && $ERR == *digest* && ! -e $(binary_path) ]] && tmp_is_empty ||
		diagnose "missing digest (rc=$RC err=[$ERR])"
}

@test 'a malformed digest is rejected' {
	prepare_case x86_64 nested
	make_metadata fnm-linux.zip malformed
	call_installer
	[[ $RC -ne 0 && $ERR == *digest* && ! -e $(binary_path) ]] && tmp_is_empty ||
		diagnose "malformed digest (rc=$RC err=[$ERR])"
}

@test 'a release without a tag is rejected' {
	prepare_case x86_64 nested
	python3 - "$STUB_DIR/release.json" <<'PYEOF'
import json
import sys
with open(sys.argv[1], encoding="utf-8") as f:
    release = json.load(f)
del release["tag_name"]
with open(sys.argv[1], "w", encoding="utf-8") as f:
    json.dump(release, f)
PYEOF
	call_installer
	[[ $RC -ne 0 && $ERR == *"tag"* && ! -e $(binary_path) ]] && tmp_is_empty ||
		diagnose "missing tag (rc=$RC err=[$ERR])"
}

@test 'duplicate matching assets are rejected' {
	prepare_case x86_64 nested
	python3 - "$STUB_DIR/release.json" <<'PYEOF'
import json
import sys
with open(sys.argv[1], encoding="utf-8") as f:
    release = json.load(f)
release["assets"].append(release["assets"][-1].copy())
with open(sys.argv[1], "w", encoding="utf-8") as f:
    json.dump(release, f)
PYEOF
	call_installer
	[[ $RC -ne 0 && $ERR == *"duplicate assets"* && ! -e $(binary_path) ]] ||
		diagnose "duplicate assets (rc=$RC err=[$ERR])"
}

@test 'a non-GitHub asset URL is rejected before download' {
	prepare_case x86_64 nested
	python3 - "$STUB_DIR/release.json" <<'PYEOF'
import json
import sys
with open(sys.argv[1], encoding="utf-8") as f:
    release = json.load(f)
release["assets"][-1]["browser_download_url"] = "https://example.invalid/fnm-linux.zip"
with open(sys.argv[1], "w", encoding="utf-8") as f:
    json.dump(release, f)
PYEOF
	call_installer
	[[ $RC -ne 0 && $ERR == *"download URL"* && ! -e $(binary_path) ]] &&
		[[ $(wc -l < "$STUB_DIR/curl-calls") -eq 1 ]] && tmp_is_empty ||
		diagnose "invalid asset URL (rc=$RC err=[$ERR])"
}

@test 'malformed release metadata is rejected' {
	prepare_case x86_64 nested
	printf '{malformed json' > "$STUB_DIR/release.json"
	call_installer
	[[ $RC -ne 0 && $ERR == *release* && ! -e $(binary_path) ]] && tmp_is_empty ||
		diagnose "malformed metadata (rc=$RC err=[$ERR])"
}

@test 'an API transport failure leaves fnm uninstalled' {
	prepare_case x86_64 nested
	touch "$STUB_DIR/fail-api"
	call_installer
	[[ $RC -ne 0 && $ERR == *release* && ! -e $(binary_path) ]] && tmp_is_empty ||
		diagnose "api transport failure (rc=$RC err=[$ERR])"
}

@test 'an asset transport failure leaves fnm uninstalled' {
	prepare_case x86_64 nested
	touch "$STUB_DIR/fail-asset"
	call_installer
	[[ $RC -ne 0 && $ERR == *download* && ! -e $(binary_path) ]] && tmp_is_empty ||
		diagnose "asset transport failure (rc=$RC err=[$ERR])"
}

@test 'missing curl is named and fails closed' {
	prepare_case x86_64 nested
	mv "$T/bin/curl" "$T/bin/curl.disabled"
	call_installer
	mv "$T/bin/curl.disabled" "$T/bin/curl"
	[[ $RC -ne 0 && $ERR == *"curl is required"* &&
		! -s "$STUB_DIR/curl-calls" && ! -e $(binary_path) ]] ||
		diagnose "missing curl (rc=$RC err=[$ERR])"
}

@test 'a tampered artifact is rejected without changing an existing binary' {
	prepare_case x86_64 nested
	mkdir -p "$T/home/.local/share/fnm"
	printf 'existing bytes\n' > "$(binary_path)"
	before="$(sha256sum "$(binary_path)")"
	touch "$STUB_DIR/tamper-asset"
	call_installer
	after="$(sha256sum "$(binary_path)")"
	[[ $RC -ne 0 && $before == "$after" && $ERR == *checksum* ]] && tmp_is_empty ||
		diagnose "tamper artifact (rc=$RC err=[$ERR] before=[$before] after=[$after])"
}

@test 'an invalid ZIP is rejected without changing an existing binary' {
	prepare_case x86_64 nested
	mkdir -p "$T/home/.local/share/fnm"
	printf 'existing bytes\n' > "$(binary_path)"
	before="$(sha256sum "$(binary_path)")"
	printf 'not a zip\n' > "$STUB_DIR/artifact.zip"
	make_metadata fnm-linux.zip
	call_installer
	after="$(sha256sum "$(binary_path)")"
	[[ $RC -ne 0 && $before == "$after" && $ERR == *archive* ]] && tmp_is_empty ||
		diagnose "invalid artifact (rc=$RC err=[$ERR] before=[$before] after=[$after])"
}

@test 'a ZIP without fnm is rejected without changing an existing binary' {
	prepare_case x86_64 nested
	mkdir -p "$T/home/.local/share/fnm"
	printf 'existing bytes\n' > "$(binary_path)"
	before="$(sha256sum "$(binary_path)")"
	python3 - "$STUB_DIR/artifact.zip" <<'PYEOF'
import sys
import zipfile
with zipfile.ZipFile(sys.argv[1], "w") as archive:
    archive.writestr("README.txt", "no executable here")
PYEOF
	make_metadata fnm-linux.zip
	call_installer
	after="$(sha256sum "$(binary_path)")"
	[[ $RC -ne 0 && $before == "$after" && $ERR == *fnm* ]] && tmp_is_empty ||
		diagnose "missing-fnm artifact (rc=$RC err=[$ERR] before=[$before] after=[$after])"
}

@test 'an unsupported architecture fails before dependencies or network' {
	prepare_case riscv64 nested
	call_installer
	[[ $RC -ne 0 && $ERR == *"unsupported architecture"* &&
		! -s "$STUB_DIR/curl-calls" && ! -s "$STUB_DIR/sudo-calls" ]] && tmp_is_empty ||
		diagnose "unsupported architecture (rc=$RC err=[$ERR])"
}

@test 'fnm config sets default version without installing node' {
	mkdir -p "$T/home/.local/share/fnm"
	cat > "$T/home/.local/share/fnm/fnm" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/fnm-config-calls"
EOF
	chmod +x "$T/home/.local/share/fnm/fnm"
	run env PATH="$T/sysbin" HOME="$T/home" STUB_DIR="$STUB_DIR" bash "$CONFIG_SRC" apply
	[[ $status -eq 0 ]] && grep -Fxq 'default 24' "$STUB_DIR/fnm-config-calls" &&
		! grep -q '^install ' "$STUB_DIR/fnm-config-calls" ||
		diagnose "expected only default 24 (rc=$status out=$output calls=$(cat "$STUB_DIR/fnm-config-calls" 2>/dev/null))"
}
