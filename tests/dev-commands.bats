#!/usr/bin/env bats
# dev-commands.bats — named developer commands dispatch to the declared environment.
# Hermetic: the container clients are stubbed; no container or network is used.

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin"
	cat >"$T/bin/devcontainer" <<'EOF'
printf '%s\n' "$@" >>"$DEV_LOG"
EOF
	cat >"$T/bin/docker" <<'EOF'
printf '%s\n' "$@" >>"$DEV_LOG"
EOF
	chmod +x "$T/bin/devcontainer" "$T/bin/docker"
}

teardown() {
	rm -rf "$T"
}

@test 'config validates the declared environment' {
	DEV_LOG="$T/log" PATH="$T/bin:$PATH" bash "$ROOT/scripts/dev.sh" config &&
		grep -qx 'read-configuration' "$T/log"
}

@test 'check starts the container and runs the full gate' {
	DEV_LOG="$T/log" PATH="$T/bin:$PATH" bash "$ROOT/scripts/dev.sh" check &&
		grep -qx 'up' "$T/log" &&
		grep -qx 'exec' "$T/log" &&
		grep -qF 'TESTS_IN_CONTAINER=1 ./tests/test.sh && bash tests/docker/chezmoi-ignore-check.sh' "$T/log"
}

@test 'compose calls the isolated fallback' {
	DEV_LOG="$T/log" PATH="$T/bin:$PATH" bash "$ROOT/scripts/dev.sh" compose &&
		grep -qx 'compose' "$T/log" &&
		grep -qx 'run' "$T/log"
}

@test 'an unknown command fails with usage' {
	run bash "$ROOT/scripts/dev.sh" unknown
	[[ $status -ne 0 ]]
}
