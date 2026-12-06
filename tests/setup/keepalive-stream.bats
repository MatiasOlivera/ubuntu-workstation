#!/usr/bin/env bats
#
# keepalive-stream.bats — the sudo keepalive must not hold the caller's
# output stream open after a setup script exits. Reproduces the Multipass exec
# EOF wait with a stubbed, short-lived copy of the real loop.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
}

teardown() {
	rm -rf "$T"
}

# A caller waits for EOF on its output streams, just as a remote exec does.
# The stub's loop prints a sentinel after its sleep: a loop that inherits the
# caller's stream leaks that sentinel into the captured output.
capture_output() {
	local out
	out=$(bash "$1" 2>&1 | cat) || return 1
	[[ $out == *done* ]] || return 2
	printf '%s' "$out"
}

stub_stream() {
	local script=$1 name line stub out
	name=$(basename "$script")
	line=$(grep -m1 'while true; do sudo -n true' "$script" 2>/dev/null)
	if [[ -z $line ]]; then
		STREAM_FOUND=0
		return 0
	fi
	STREAM_FOUND=1

	# Keep the loop's real redirection; stub the commands and shorten the sleep.
	stub=$(printf '%s\n' "$line" |
		sed -e 's/sudo -n true/:/' \
			-e 's/sleep 50/sleep 0.4; printf "LEAK\\n"; printf "LEAK\\n" >\&2/')
	printf '#!/usr/bin/env bash\n%s\nprintf "done\\n"\n' "$stub" > "$T/$name"
	chmod +x "$T/$name"

	out=$(capture_output "$T/$name")
	if [[ $? -ne 0 ]]; then
		STREAM_OK=0
		return 0
	fi
	STREAM_OK=1
	if [[ $out == *LEAK* ]]; then
		LEAKED=1
	else
		LEAKED=0
	fi
}

@test 'the install keepalive releases the caller output stream' {
	stub_stream "$ROOT/provision/install.sh"
	[[ $STREAM_FOUND -eq 1 ]] || diagnose 'install.sh: keepalive loop not found'
	[[ $STREAM_OK -eq 1 ]] || diagnose 'install.sh: stub produced no output'
	[[ $LEAKED -eq 0 ]] || diagnose "install.sh: keepalive loop leaked to the caller's output stream"
}

@test 'the post-install keepalive releases the caller output stream' {
	stub_stream "$ROOT/provision/post-install.sh"
	[[ $STREAM_FOUND -eq 1 ]] || diagnose 'post-install.sh: keepalive loop not found'
	[[ $STREAM_OK -eq 1 ]] || diagnose 'post-install.sh: stub produced no output'
	[[ $LEAKED -eq 0 ]] || diagnose "post-install.sh: keepalive loop leaked to the caller's output stream"
}
