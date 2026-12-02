#!/usr/bin/env bats
# uw.bats — hermetic bootstrap contract. curl is stubbed; no network or release.
ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
BOOTSTRAP="$ROOT/uw.sh"

setup() {
	TMP_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/uw-test.XXXXXX")"
	BIN="$TMP_ROOT/bin"
	CHECKOUT="$TMP_ROOT/checkout"
	STUB_LOG="$TMP_ROOT/curl.log"
	mkdir -p "$BIN" "$CHECKOUT" "$TMP_ROOT/tmp"
	: >"$STUB_LOG"

	DIGEST="$(printf 'fake binary\n' | sha256sum | cut -d' ' -f1)"
	WRONG_DIGEST="0000000000000000000000000000000000000000000000000000000000000000"
	export TMP_ROOT BIN CHECKOUT STUB_LOG DIGEST WRONG_DIGEST
	export STUB_MODE=happy
	write_stub
	prepare_checkout
}

teardown() {
	rm -rf "$TMP_ROOT"
}

write_stub() {
	cat >"$BIN/curl" <<'STUB'
#!/bin/sh
out=''
url=''
while [ $# -gt 0 ]; do
	case "$1" in
	-o) out=$2; shift 2 ;;
	-*) shift ;;
	*) url=$1; shift ;;
	esac
done
printf '%s %s\n' "$url" "$out" >>"$STUB_LOG"
[ "$STUB_MODE" != forbid_download ] || { printf 'download forbidden\n' >&2; exit 1; }
case "$url" in
*/uw-linux-amd64.sha256)
	[ "$STUB_MODE" != missing_checksum ] || { printf 'not found\n' >&2; exit 22; }
	if [ "$STUB_MODE" = tampered ]; then d=$WRONG_DIGEST; else d=$DIGEST; fi
	printf '%s  uw-linux-amd64\n' "$d" >"$out"
	;;
*/uw-linux-amd64)
	printf 'fake binary\n' >"$out"
	;;
*)
	printf 'unexpected URL %s\n' "$url" >&2
	exit 1
	;;
esac
STUB
	chmod +x "$BIN/curl"
}

prepare_checkout() {
	if [ -f "$BOOTSTRAP" ]; then
		cp "$BOOTSTRAP" "$CHECKOUT/uw.sh"
	fi
}

bootstrap() {
	PATH="$BIN:$PATH" TMPDIR="$TMP_ROOT/tmp" bash "$CHECKOUT/uw.sh" "$@"
}

@test 'bootstrap installs the verified binary' {
	run bootstrap
	[ "$status" -eq 0 ]
	[ -x "$CHECKOUT/uw" ]
	[ "$(cat "$CHECKOUT/uw")" = 'fake binary' ]
	grep -q '/releases/latest/download/uw-linux-amd64 ' "$STUB_LOG"
	grep -q '/releases/latest/download/uw-linux-amd64.sha256 ' "$STUB_LOG"
}

@test 'bootstrap refuses bytes that do not match the recorded digest' {
	STUB_MODE=tampered
	run bootstrap
	[ "$status" -ne 0 ]
	[ ! -e "$CHECKOUT/uw" ]
	case "$output" in
	*FAILED* | *checksum*) ;;
	*) printf 'expected a checksum failure, got: %s\n' "$output" >&2; return 1 ;;
	esac
}

@test 'bootstrap fails when the recorded digest is missing' {
	STUB_MODE=missing_checksum
	run bootstrap
	[ "$status" -ne 0 ]
	[ ! -e "$CHECKOUT/uw" ]
}

@test 'bootstrap leaves an installed binary untouched' {
	printf 'sentinel\n' >"$CHECKOUT/uw"
	chmod 755 "$CHECKOUT/uw"
	STUB_MODE=forbid_download
	run bootstrap
	[ "$status" -eq 0 ]
	[ "$(cat "$CHECKOUT/uw")" = sentinel ]
	[ ! -s "$STUB_LOG" ]
}
