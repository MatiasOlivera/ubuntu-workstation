#!/usr/bin/env bats
#
# orca.bats — hermetic use-case tests for issue #89.
# Orca moves from a raw vendor .deb to a checksum-verified release artifact.
# curl, sudo, apt and dpkg are stubs; the real sha256sum checks a tiny fixture.
# No network, no host changes. ORCA_SRC overrides the script under test.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
ORIG_SRC="${ORCA_SRC:-$ROOT/provision/application/orca/orca.sh}"
VERSION="1.4.206"
ASSET="orca-ide_${VERSION}_amd64.deb"
# Provenance: gh api repos/stablyai/orca/releases/tags/v1.4.206 — the digest
# GitHub publishes for this exact asset (the maintainer ships none for .deb).
UPSTREAM_SHA256="66e6ea0ca2aaeb706297d27bf7d6ecb8c352737954e4d527c6a66e0b1518b956"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	REAL_RM="$(command -v rm)"
	mkdir -p "$T/bin" "$T/sysbin" "$T/stubs" "$T/release" "$T/tmp"
	STUB_DIR="$T/stubs"
	STUB_RELEASE="$T/release"
	export STUB_DIR STUB_RELEASE REAL_RM

	# Closed set of real tools the script and stubs use.
	for b in awk bash basename cat cmp cp diff dirname env find grep head mkdir mktemp mv rm sha256sum sort tr; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done

	printf 'fixture orca deb bytes\n' >"$STUB_RELEASE/$ASSET"
	GOOD_SHA="$(sha256sum "$STUB_RELEASE/$ASSET" | cut -d' ' -f1)"

	# The script pins the real upstream digest; point a test copy at the fixture's
	# digest so the real sha256sum can decide which bytes are installable. Keep the
	# copy beside its shared helpers so its relative source lines still resolve.
	mkdir -p "$T/provision/application/orca" "$T/provision/shared"
	cp "$ROOT/provision/shared/dispatcher.sh" "$T/provision/shared/dispatcher.sh"
	cp "$ROOT/provision/shared/download.sh" "$T/provision/shared/download.sh"
	cp "$ROOT/provision/shared/artifact.sh" "$T/provision/shared/artifact.sh"
	SRC="$T/provision/application/orca/orca.sh"
	sed "s|^ORCA_SHA256=.*|ORCA_SHA256=\"$GOOD_SHA\"|" "$ORIG_SRC" >"$SRC"

	cat >"$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
args=$*
url= dest=
while [[ $# -gt 0 ]]; do
	case $1 in
	-o|--output) dest=$2; shift 2 ;;
	--retry) shift 2 ;;
	-*) shift ;;
	https://*) url=$1; shift ;;
	*) shift ;;
	esac
done
printf '%s\n' "$args" >>"$STUB_DIR/curl-args"
printf '%s %s\n' "$url" "$dest" >>"$STUB_DIR/curl-calls"
[[ -f $STUB_DIR/curl_fail ]] && exit 22
if [[ -f $STUB_DIR/tamper ]]; then
	printf 'tampered bytes\n' >"$dest"
else
	cp "$STUB_RELEASE/${url##*/}" "$dest"
fi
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

	cat >"$T/bin/dpkg" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >>"$STUB_DIR/dpkg-calls"
[[ -f $STUB_DIR/dpkg_installed ]] && printf 'Version: 1.4.206\n'
exit 0
EOF

	chmod +x "$T/bin/"*

	cat >"$T/source-only.sh" <<'EOF'
#!/usr/bin/env bash
source "$1"
EOF

	# Compare the URL only; the destination is a per-case mktemp path.
	URL="https://github.com/stablyai/orca/releases/download/v${VERSION}/${ASSET}"
}

teardown() {
	"$REAL_RM" -rf "$T"
}

reset_case() {
	"$REAL_RM" -rf "$T/tmp"
	mkdir -p "$T/tmp"
	"$REAL_RM" -f "$STUB_DIR/curl-calls" "$STUB_DIR/sudo-calls" \
		"$STUB_DIR/apt-calls" "$STUB_DIR/dpkg-calls" \
		"$STUB_DIR/curl_fail" "$STUB_DIR/tamper" "$STUB_DIR/dpkg_installed"
}

invoke() {
	local command=$1
	if OUT="$(env PATH="$T/bin:$T/sysbin" TMPDIR="$T/tmp" HOME="$T" \
		STUB_DIR="$STUB_DIR" STUB_RELEASE="$STUB_RELEASE" \
		bash "$SRC" "$command" 2>"$T/stderr")"; then
		RC=0
	else
		RC=$?
	fi
	ERR="$(cat "$T/stderr")"
}

apt_installs_deb() {
	grep -qE "^install -y /.*${ASSET//./\\.}$" "$STUB_DIR/apt-calls" 2>/dev/null
}

tmp_empty() {
	[[ -z $(find "$T/tmp" -mindepth 1 -print -quit 2>/dev/null) ]]
}

@test 'a fresh install downloads the pinned asset, verifies it, then installs it' {
	reset_case
	invoke install
	[[ $RC -eq 0 ]] && grep -Fq "$URL " "$STUB_DIR/curl-calls" &&
		apt_installs_deb && grep -Fq "install -y $T/tmp" "$STUB_DIR/apt-calls" &&
		tmp_empty || diagnose "fresh install (rc=$RC out=[$OUT] err=[$ERR])"
	grep -Fq -- '--retry 3 --retry-all-errors' "$STUB_DIR/curl-args" ||
		diagnose "shared retry policy (calls=$(cat "$STUB_DIR/curl-args"))"
}

@test 'tampered bytes fail the checksum without installing the deb' {
	reset_case
	: >"$STUB_DIR/tamper"
	invoke install
	[[ $RC -ne 0 ]] && ! apt_installs_deb && tmp_empty &&
		grep -q 'checksum mismatch' "$T/stderr" ||
		diagnose "tampered artifact (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a download failure fails closed' {
	reset_case
	: >"$STUB_DIR/curl_fail"
	invoke install
	[[ $RC -ne 0 ]] && ! apt_installs_deb && tmp_empty &&
		grep -q 'cannot download' "$T/stderr" ||
		diagnose "download failure (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a rerun skips an installed Orca without network or apt calls' {
	reset_case
	: >"$STUB_DIR/dpkg_installed"
	invoke install
	[[ $RC -eq 0 ]] && [[ $OUT == *"skip: orca already installed"* ]] &&
		[[ ! -f $STUB_DIR/curl-calls ]] && [[ ! -f $STUB_DIR/apt-calls ]] ||
		diagnose "version guard (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'sourcing the script writes nothing' {
	reset_case
	env PATH="$T/bin:$T/sysbin" TMPDIR="$T/tmp" HOME="$T" STUB_DIR="$STUB_DIR" \
		STUB_RELEASE="$STUB_RELEASE" bash "$T/source-only.sh" "$ORIG_SRC" \
		>/dev/null 2>&1
	source_rc=$?
	[[ $source_rc -eq 0 && ! -f $STUB_DIR/curl-calls && ! -f $STUB_DIR/apt-calls ]] ||
		diagnose "source-only (rc=$source_rc)"
}

@test 'the real script pins the GitHub release-asset digest' {
	grep -Fq "ORCA_SHA256=\"$UPSTREAM_SHA256\"" "$ORIG_SRC" ||
		diagnose 'pinned digest does not match the GitHub release-asset digest'
}
