#!/usr/bin/env bats
#
# anythingllm.bats — use-case tests for the AnythingLLM Desktop installer.
# Black-box: only exit codes, stdout markers and filesystem state are asserted,
# never helper names or code layout. Hermetic: stubbed curl/sudo/apparmor_parser/
# uname, sandboxed HOME with the installer's own env knobs pinned inside it,
# release JSON fixture generated with the real sha256 of a
# fake AppImage. No network, no 905 MB download, no /etc write is ever touched.
# Fail-closed: any failure exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${ANYTHINGLLM_SRC:-$ROOT/provision/application/anythingllm/anythingllm.sh}"
TAG="v1.19.0"
ASSET="AnythingLLMDesktop.AppImage"
ARM_ASSET="AnythingLLMDesktop-Arm64.AppImage"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/arm" "$T/sysbin" "$T/home" "$T/tmp"
	export HOME="$T/home"
	export TMPDIR="$T/tmp"
	# Pin the script's env knobs to the sandbox. Sandboxing HOME alone is not
	# enough: a developer who exports ANYTHING_LLM_INSTALL_DIR or XDG_STATE_HOME
	# would have the suite write the fake payload over their real install.
	export ANYTHING_LLM_INSTALL_DIR="$HOME/Applications"
	export XDG_STATE_HOME="$HOME/.local/state"
	STUB_DIR="$T/stubs"
	mkdir -p "$STUB_DIR"
	export STUB_DIR
	APP="$HOME/Applications/$ASSET"
	MARKER="$HOME/.local/state/anythingllm-desktop/version"
	DESKTOP="$HOME/.local/share/applications/anythingllmdesktop.desktop"
	PROFILE="/etc/apparmor.d/anythingllmdesktop"
	export APP MARKER DESKTOP PROFILE TAG ASSET ARM_ASSET

	# Coreutils the script needs, so PATH stays closed to real app binaries.
	for b in awk bash basename cat chmod cp dirname grep head mkdir mktemp mv rm sed sha256sum stat touch tr uname; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done
	ln -s "$(command -v python3)" "$T/sysbin/python3"

	# Fixture AppImage: tiny file, real digest computed over it.
	printf 'fake AppImage payload\n' >"$STUB_DIR/fake.AppImage"
	GOOD_SHA="$(sha256sum "$STUB_DIR/fake.AppImage" | cut -d' ' -f1)"
	export GOOD_SHA

	# Stub curl: serves the API JSON or fixture artifact, whichever URL is asked
	# for, and logs arguments and URLs. Fails when fail-curl exists.
	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
url=""
dest=""
prev=""
for a in "$@"; do
	case $a in
	http*) url=$a ;;
	esac
		[[ $prev == "-o" || $prev == "--output" ]] && dest=$a
	prev=$a
done
	printf '%s\n' "$*" >>"$STUB_DIR/curl-calls"
printf '%s\n' "$url" >>"$STUB_DIR/curl-urls"
[[ -f $STUB_DIR/fail-curl ]] && exit 6
case $url in
	*api.github.com*)
		[[ -n $dest ]] && cp "$STUB_DIR/release.json" "$dest" || cat "$STUB_DIR/release.json" ;;
	*releases/download/*) [[ -n $dest ]] && cp "$STUB_DIR/fake.AppImage" "$dest" ;;
*) exit 22 ;;
esac
EOF
	# Stub sudo: always succeeds, logs invocations (proves what needs root).
	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_DIR/sudo-calls"
exit 0
EOF
	# Stub apparmor_parser: reports a 4.x version and logs the reload.
	cat > "$T/bin/apparmor_parser" <<'EOF'
#!/usr/bin/env bash
if [[ $1 == --version ]]; then
	printf 'AppArmor version 4.0.1\n'
	exit 0
fi
printf '%s\n' "$*" >>"$STUB_DIR/parser-calls"
exit 0
EOF
	# Stub uname for the arm64 case (shadowed only via $T/arm).
	cat > "$T/arm/uname" <<'EOF'
#!/usr/bin/env bash
printf 'aarch64\n'
EOF
	chmod +x "$T/bin/"* "$T/arm/uname"
	set_release
}

teardown() {
	rm -rf "$T"
}

# release_json <out> <asset-name> <digest-or-none> <decoy-name> <tag> — mirrors
# the shape of GitHub's REST response (indent=2, one field per line). The decoy
# asset always carries a wrong digest, so a parser that matched the wrong entry
# fails verification instead of passing by accident.
release_json() {
	python3 - "$1" "$2" "$3" "$4" "$5" <<'PYEOF'
import json, sys
out, name, digest, decoy, tag = sys.argv[1:6]
asset = {"name": name, "size": 20, "state": "uploaded"}
if digest != "none":
    asset["digest"] = "sha256:" + digest
payload = {
    "tag_name": tag,
    "assets": [
        {"name": decoy, "size": 1, "state": "uploaded", "digest": "sha256:" + "a" * 64},
        asset,
    ],
}
with open(out, "w") as f:
    json.dump(payload, f, indent=2)
PYEOF
}

set_release() {
	local want=${1:-$ASSET} decoy=$ARM_ASSET
	[[ $want == "$ARM_ASSET" ]] && decoy=$ASSET
	release_json "$STUB_DIR/release.json" "$want" "${2:-$GOOD_SHA}" "$decoy" "${3:-$TAG}"
}

call() {
	PATH="$T/bin:$T/sysbin" bash "$SRC" "$@" </dev/null
}

call_arm() {
	PATH="$T/arm:$T/bin:$T/sysbin" bash "$SRC" "$@" </dev/null
}

version_of() {
	bash "$SRC" version 2>/dev/null
}

apparmor_enabled() { [[ -f /sys/kernel/security/apparmor/profiles ]]; }

# Each phase reproduces one original scenario step; cases run the phases up to
# their own step so every assertion sees the same state as the original script.
p1() {
	rm -f "$STUB_DIR/sudo-calls"
	if out=$(call install 2>&1); then rc=0; else rc=$?; fi
}

p3() {
	: >"$STUB_DIR/curl-urls"
	if out=$(call install 2>&1); then rc=0; else rc=$?; fi
}

p4() {
	printf '# edited-by-user\n' >>"$DESKTOP"
	call install >/dev/null 2>&1
}

p5() {
	rm -f "$APP" "$MARKER"
	set_release "$ASSET" "$(printf 'b%.0s' {1..64})"
	if out=$(call install 2>&1); then rc=0; else rc=$?; fi
}

p6() {
	set_release "$ASSET" none
	if out=$(call install 2>&1); then rc=0; else rc=$?; fi
}

p7() {
	set_release "Other.Asset" "$GOOD_SHA"
	if out=$(call install 2>&1); then rc=0; else rc=$?; fi
}

p8() {
	set_release "$ARM_ASSET" "$GOOD_SHA"
	: >"$STUB_DIR/curl-urls"
	if out=$(call_arm install 2>&1); then rc=0; else rc=$?; fi
}

p9() {
	set_release "$ASSET" "$GOOD_SHA"
	call install >/dev/null 2>&1
	touch "$STUB_DIR/fail-curl"
	if out=$(call install 2>&1); then rc=0; else rc=$?; fi
	rm -f "$STUB_DIR/fail-curl"
}

p10() {
	rm -f "$APP"
	if out=$(call install 2>&1); then rc=0; else rc=$?; fi
}

p11() {
	: >"$MARKER"
}

p12() {
	SPACED="$HOME/My Apps"
	mkdir -p "$SPACED"
	rm -f "$DESKTOP"
	if out=$(ANYTHING_LLM_INSTALL_DIR="$SPACED" PATH="$T/bin:$T/sysbin" bash "$SRC" install 2>&1); then rc=0; else rc=$?; fi
}

p13() {
	set_release "$ASSET" "$GOOD_SHA"
	rm -f "$MARKER"
	call install >/dev/null 2>&1
	out=$(PATH="$T/bin:$T/sysbin" bash "$ROOT/reports/versions.sh" 2>/dev/null)
}

phases_through() {
	local n=$1 i
	for ((i = 1; i <= n; i++)); do
		[[ $i -eq 2 ]] || "p$i"
	done
}

@test 'a fresh install verifies, installs and reports 1.19.0' {
	phases_through 1
	[[ $rc -eq 0 && -x $APP && $(version_of) == "1.19.0" &&
		$(grep -cE "^Exec=\"[^\"]*$ASSET\"$" "$DESKTOP") -eq 1 &&
		$(grep -cF -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-calls") -eq 2 &&
		! -e "$HOME/Applications/$ASSET.part" ]] ||
		diagnose "fresh install verifies, installs and reports 1.19.0 (rc=$rc out=$out)"
}

@test 'an apparmor-less host skips the profile step' {
	phases_through 2
	apparmor_enabled && return 0
	[[ $rc -eq 0 && $out == *"skip: apparmor not detected"* ]] ||
		diagnose "apparmor-less host: silent skip, step still succeeded (rc=$rc out=$out)"
}

@test 'an existing apparmor profile is never rewritten' {
	phases_through 2
	apparmor_enabled || return 0
	[[ -f $PROFILE ]] || return 0
	[[ $rc -eq 0 ]] && ! grep -qF "$PROFILE" "$STUB_DIR/sudo-calls" 2>/dev/null ||
		diagnose "existing profile is never rewritten (sudo-calls: $(cat "$STUB_DIR/sudo-calls" 2>/dev/null))"
}

@test 'an apparmor host writes and reloads the profile' {
	phases_through 2
	apparmor_enabled || return 0
	[[ -f $PROFILE ]] && return 0
	grep -qF "install -m 0644" "$STUB_DIR/sudo-calls" 2>/dev/null &&
		grep -qF "apparmor_parser -r $PROFILE" "$STUB_DIR/sudo-calls" 2>/dev/null ||
		diagnose "apparmor host: profile written and reloaded (sudo-calls: $(cat "$STUB_DIR/sudo-calls" 2>/dev/null))"
}

@test 'a rerun skips without touching the network' {
	phases_through 3
	# Asserted on the guard's wording, not a bare "skip:" prefix, which the cheap
	# state helpers also print (e.g. apparmor-less hosts).
	[[ $rc -eq 0 && $out == *"anythingllm already installed"* && ! -s $STUB_DIR/curl-urls ]] ||
		diagnose "re-run skips without touching the network (rc=$rc out=$out)"
}

@test 'a rerun preserves a hand-edited desktop entry' {
	phases_through 4
	tail -n 1 "$DESKTOP" | grep -q 'edited-by-user' ||
		diagnose 'rerun preserves a hand-edited desktop entry'
}

@test 'a digest mismatch aborts and installs nothing' {
	phases_through 5
	[[ $rc -ne 0 && $out == *mismatch* && ! -e $APP && ! -e "$HOME/Applications/$ASSET.part" &&
		! -e $MARKER && $(version_of 2>/dev/null; echo "rc=$?") == *"rc=1"* ]] ||
		diagnose "digest mismatch aborts and installs nothing (rc=$rc out=$out)"
}

@test 'a missing digest fails closed' {
	phases_through 6
	[[ $rc -ne 0 && ! -e $APP && ! -e $MARKER && ! -e "$HOME/Applications/$ASSET.part" ]] ||
		diagnose "missing digest fails closed (rc=$rc out=$out)"
}

@test 'an unknown asset in the release fails closed' {
	phases_through 7
	[[ $rc -ne 0 && ! -e $APP ]] ||
		diagnose "unknown asset in release fails closed (rc=$rc out=$out)"
}

@test 'aarch64 installs the arm64 artifact' {
	phases_through 8
	[[ $rc -eq 0 && -x $APP && $(grep -c "releases/download/$TAG/$ARM_ASSET" "$STUB_DIR/curl-urls") -eq 1 ]] ||
		diagnose "aarch64 installs the arm64 artifact (rc=$rc out=$out urls=$(cat "$STUB_DIR/curl-urls"))"
}

@test 'an installed app is never re-downloaded, so a dead network is a no-op' {
	phases_through 9
	[[ $rc -eq 0 && $out == *"anythingllm already installed"* && -x $APP && $(version_of) == "1.19.0" ]] ||
		diagnose "installed app is never re-downloaded, so dead network is a no-op (rc=$rc out=$out)"
}

@test 'a missing artifact reinstalls instead of trusting the marker' {
	phases_through 10
	[[ $rc -eq 0 && $out != *"anythingllm already installed"* && -x $APP ]] ||
		diagnose "missing artifact reinstalls instead of trusting the marker (rc=$rc out=$out)"
}

@test 'an empty marker does not report installed' {
	phases_through 11
	! version_of >/dev/null 2>&1 || diagnose 'empty marker must not report installed'
}

@test 'a spaced install dir yields a quoted launcher entry' {
	phases_through 12
	[[ $rc -eq 0 && -x "$SPACED/$ASSET" &&
		$(grep -c "^Exec=\"$SPACED/$ASSET\"$" "$DESKTOP") -eq 1 ]] ||
		diagnose "spaced install dir yields a quoted launcher entry (rc=$rc out=$out entry=$(cat "$DESKTOP" 2>/dev/null | grep '^Exec'))"
}

@test 'the versions report covers anythingllm' {
	phases_through 13
	[[ $out == *"| anythingllm | 1.19.0 |"* ]] ||
		diagnose "versions report covers anythingllm (out=$(printf '%s' "$out" | grep anythingllm))"
}
