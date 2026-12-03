#!/usr/bin/env bats
#
# credential-sync.bats — functional test for setup/setup-step/credential-sync/credential-sync.sh.
# Stubs secret-tool/bw on PATH with file-backed fakes, so no real keyring,
# vault, or network is ever touched. Stored values are obvious dummies.
# Fail-closed: any failure exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="$ROOT/setup/setup-step/credential-sync/credential-sync.sh"
export SRC

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/data"
	export STUB_DIR="$T/data"

	# Stub secret-tool: lookup prints the entry or exits 1; store writes stdin.
	cat > "$T/bin/secret-tool" <<'EOF'
#!/usr/bin/env bash
svc=""; acc=""; op=$1; shift
while [[ $# -gt 0 ]]; do
	case $1 in
	--label) shift 2 ;;
	service) svc=$2; shift 2 ;;
	account) acc=$2; shift 2 ;;
	*) shift ;;
	esac
done
f="$STUB_DIR/keyring-$svc-$acc"
if [[ $op == lookup ]]; then
	[[ -f $f ]] && cat "$f" && exit 0 || exit 1
elif [[ $op == store ]]; then
	cat > "$f"
	exit 0
fi
exit 2
EOF
	# Stub bw: logs every call; unlock succeeds only with a tty (like the real
	# CLI); status reports unauthenticated when $STUB_DIR/bw-logged-out exists;
	# sync fails when $STUB_DIR/fail-sync exists; get serves vault files.
	cat > "$T/bin/bw" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$1" >> "$STUB_DIR/bw-calls"
if [[ $1 == status ]]; then
	if [[ -f $STUB_DIR/bw-logged-out ]]; then
		printf '%s\n' '{"status":"unauthenticated"}'
	else
		printf '%s\n' '{"status":"unlocked"}'
	fi
	exit 0
elif [[ $1 == login ]]; then
	rm -f "$STUB_DIR/bw-logged-out"
	exit 0
elif [[ $1 == unlock ]]; then
	if [[ -t 0 ]]; then
		echo stub-session
		exit 0
	else
		echo "vault locked" >&2
		exit 1
	fi
elif [[ $1 == sync ]]; then
	[[ -f $STUB_DIR/fail-sync ]] && exit 1 || exit 0
elif [[ $1 == get ]]; then
	f="$STUB_DIR/vault-$3"
	[[ -f $f ]] && cat "$f" && exit 0 || exit 1
elif [[ $1 == lock ]]; then
	exit 0
fi
exit 2
EOF
	chmod +x "$T/bin/secret-tool" "$T/bin/bw"

	# Runner sources the real script, then calls the function. PRELUDE optionally
	# points at a file sourced first (used to override SECRETS_MAP).
	cat > "$T/run.sh" <<'EOF'
#!/usr/bin/env bash
# shellcheck disable=SC1090,SC1091 # SRC/PRELUDE are set by the test harness
source "$SRC"
[[ -n ${PRELUDE:-} ]] && source "$PRELUDE"
config_sync_credentials "$@"
EOF
	chmod +x "$T/run.sh"

	if command -v script >/dev/null 2>&1; then
		HAS_TTY=1
	else
		HAS_TTY=0
	fi
}

teardown() {
	rm -rf "$T"
}

seed() { # $1=item $2=keyring-value $3=vault-value $4=service $5=account
	printf '%s' "$2" > "$STUB_DIR/keyring-$4-$5"
	printf '%s' "$3" > "$STUB_DIR/vault-$1"
}

keyring() { # $1=service $2=account
	cat "$STUB_DIR/keyring-$1-$2"
}

call() { # no tty: stdin from /dev/null
	PATH="$T/bin:$PATH" bash "$T/run.sh" "$@" </dev/null
}

call_tty() { # with a pty so the stub unlock succeeds; strips CRs from output
	PATH="$T/bin:$PATH" script -qec "$T/run.sh $*" /dev/null </dev/null > "$T/tty.out" 2>&1
	local rc=$?
	tr -d '\r' < "$T/tty.out"
	return $rc
}

seed_defaults() {
	seed github-mcp-pat OLD NEW github-mcp personal-access-token
	seed KILO_API_KEY OLD-K NEW-K kilo api-key
	seed OPENCODE_API_KEY OLD-O NEW-O opencode api-key
	seed SOFA_API_KEY OLD-S NEW-S sofa api-key
}

capture_call() {
	if out=$(call "$@" 2>&1); then rc=0; else rc=$?; fi
}

capture_tty() {
	if out=$(call_tty "$@" 2>&1); then rc=0; else rc=$?; fi
}

@test 'a default re-run skips entries already present in the keyring' {
	seed_defaults
	capture_call
	[[ $rc -eq 0 && $out == *present:* && $(keyring github-mcp personal-access-token) == OLD && $(keyring kilo api-key) == OLD-K && $(keyring opencode api-key) == OLD-O && $(keyring sofa api-key) == OLD-S ]] ||
		diagnose "default skips present entry (rc=$rc out=$out)"
}

@test '--force <item> re-syncs a stale-but-present entry' {
	[[ $HAS_TTY -eq 1 ]] || return 0
	seed_defaults
	capture_tty --force github-mcp-pat
	[[ $rc -eq 0 && $out == *synced:* && $(keyring github-mcp personal-access-token) == NEW ]] ||
		diagnose "--force <item> re-syncs stale entry (rc=$rc out=$out)"
}

@test '-f aliases --force' {
	[[ $HAS_TTY -eq 1 ]] || return 0
	seed_defaults
	printf '%s' OLD > "$STUB_DIR/keyring-github-mcp-personal-access-token"
	capture_tty -f github-mcp-pat
	[[ $rc -eq 0 && $out == *synced:* && $(keyring github-mcp personal-access-token) == NEW ]] ||
		diagnose "-f aliases --force (rc=$rc out=$out)"
}

@test 'bare --force re-syncs every mapped entry' {
	[[ $HAS_TTY -eq 1 ]] || return 0
	seed_defaults
	printf '%s' OLD > "$STUB_DIR/keyring-github-mcp-personal-access-token"
	printf '%s' OLD-K > "$STUB_DIR/keyring-kilo-api-key"
	printf '%s' OLD-O > "$STUB_DIR/keyring-opencode-api-key"
	printf '%s' OLD-S > "$STUB_DIR/keyring-sofa-api-key"
	capture_tty --force
	[[ $rc -eq 0 && $out == *synced:* && $(keyring github-mcp personal-access-token) == NEW && $(keyring kilo api-key) == NEW-K && $(keyring opencode api-key) == NEW-O && $(keyring sofa api-key) == NEW-S ]] ||
		diagnose "bare --force re-syncs all (rc=$rc out=$out)"
}

@test '--force <item> leaves other mapped entries alone' {
	[[ $HAS_TTY -eq 1 ]] || return 0
	cat > "$T/two-entries.sh" <<'EOF'
SECRETS_MAP=("item-a svc-a acc-a" "item-b svc-b acc-b")
EOF
	seed item-a OLD-A NEW-A svc-a acc-a
	seed item-b OLD-B NEW-B svc-b acc-b
	export PRELUDE="$T/two-entries.sh"
	capture_tty --force item-b
	unset PRELUDE
	[[ $rc -eq 0 && $(keyring svc-a acc-a) == OLD-A && $(keyring svc-b acc-b) == NEW-B ]] ||
		diagnose "--force <item> leaves other entries alone (rc=$rc)"
}

@test 'an unknown item exits 1' {
	capture_call --force bogus
	[[ $rc -eq 1 && $out == *unknown* ]] ||
		diagnose "unknown item exits 1 (rc=$rc out=$out)"
}

@test 'an item without --force is a usage error' {
	capture_call github-mcp-pat
	[[ $rc -eq 2 && $out == *usage:* ]] ||
		diagnose "item without --force exits 2 (rc=$rc out=$out)"
}

@test '--force without a tty stays pending' {
	printf '%s' OLD > "$STUB_DIR/keyring-github-mcp-personal-access-token"
	capture_call --force
	[[ $rc -eq 0 && $out == *pending:* && $(keyring github-mcp personal-access-token) == OLD ]] ||
		diagnose "--force without tty stays pending (rc=$rc out=$out)"
}

@test 'the vault syncs after unlock and before the first get' {
	[[ $HAS_TTY -eq 1 ]] || return 0
	: > "$STUB_DIR/bw-calls"
	seed github-mcp-pat OLD NEW github-mcp personal-access-token
	capture_tty --force github-mcp-pat
	mapfile -t calls < "$STUB_DIR/bw-calls"
	[[ $rc -eq 0 && ${calls[0]} == status && ${calls[1]} == unlock && ${calls[2]} == sync && ${calls[3]} == get ]] ||
		diagnose "vault syncs after unlock, before get (rc=$rc calls=${calls[*]})"
}

@test 'a failed sync aborts, leaves the keyring untouched and locks the vault' {
	[[ $HAS_TTY -eq 1 ]] || return 0
	: > "$STUB_DIR/bw-calls"
	touch "$STUB_DIR/fail-sync"
	printf '%s' OLD > "$STUB_DIR/keyring-github-mcp-personal-access-token"
	capture_tty --force github-mcp-pat
	rm -f "$STUB_DIR/fail-sync"
	mapfile -t calls < "$STUB_DIR/bw-calls"
	[[ $rc -eq 1 && $out == *could\ not\ sync* && $(keyring github-mcp personal-access-token) == OLD ]] &&
		printf '%s\n' "${calls[@]}" | grep -qx lock ||
		diagnose "failed sync aborts, keyring untouched, vault locked (rc=$rc out=$out calls=${calls[*]})"
}

@test 'a logged-out CLI logs in, then syncs' {
	[[ $HAS_TTY -eq 1 ]] || return 0
	: > "$STUB_DIR/bw-calls"
	touch "$STUB_DIR/bw-logged-out"
	printf '%s' OLD > "$STUB_DIR/keyring-github-mcp-personal-access-token"
	printf '%s' NEWVAL > "$STUB_DIR/vault-github-mcp-pat"
	capture_tty --force github-mcp-pat
	rm -f "$STUB_DIR/bw-logged-out"
	mapfile -t calls < "$STUB_DIR/bw-calls"
	[[ $rc -eq 0 && $out == *synced:* && $(keyring github-mcp personal-access-token) == NEWVAL ]] &&
		[[ ${calls[0]} == status && ${calls[1]} == login && ${calls[2]} == unlock ]] ||
		diagnose "logged-out CLI logs in, then syncs (rc=$rc out=$out calls=${calls[*]})"
}

@test 'a missing vault item errors and leaves the keyring untouched' {
	[[ $HAS_TTY -eq 1 ]] || return 0
	printf '%s' OLD > "$STUB_DIR/keyring-github-mcp-personal-access-token"
	rm -f "$STUB_DIR/vault-github-mcp-pat"
	capture_tty --force github-mcp-pat
	[[ $rc -eq 1 && $out == *could\ not\ sync* && $out != *synced:* && $(keyring github-mcp personal-access-token) == OLD ]] ||
		diagnose "missing item errors, keyring untouched (rc=$rc out=$out)"
}
