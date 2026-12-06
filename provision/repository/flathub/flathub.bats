#!/usr/bin/env bats

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="$ROOT/provision/repository/flathub/flathub.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin"
	cat >"$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$CALLS"
EOF
	cat >"$T/bin/flatpak" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$CALLS"
EOF
	chmod +x "$T/bin/sudo" "$T/bin/flatpak"
	CALLS="$T/calls"
	export CALLS
	: >"$CALLS"
}

teardown() {
	rm -rf "$T"
}

@test 'register adds the flathub remote through sudo' {
	PATH="$T/bin:$PATH" bash "$SRC" register >/dev/null 2>&1 || {
		diagnose 'register command failed'
		return 1
	}
	grep -Fxq 'flatpak remote-add --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo' "$CALLS" ||
		diagnose 'flathub remote was not registered'
}

@test 'sourcing the capability writes nothing' {
	out="$(PATH="$T/bin:$PATH" bash -c 'source "$1"' _ "$SRC" 2>&1)"
	[[ -z $out && ! -s $CALLS ]] || diagnose 'sourcing had side effects'
}

@test 'the dispatcher register verb resolves the repository action' {
	out="$(PATH="$T/bin:$PATH" bash "$SRC" register 2>&1)" || {
		diagnose "dispatcher rejected register: $out"
		return 1
	}
	grep -q flathub "$CALLS" || diagnose 'register action did not run'
}
