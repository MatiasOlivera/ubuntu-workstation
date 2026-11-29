#!/usr/bin/env bats
# contract-check.bats — black-box tests for tests/contract-check.sh.
# Hermetic: temp fixtures only; no repo script is sourced or executed.
# shellcheck disable=SC2016 # fixture shell text is literal, never expanded here

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
CHECK="$ROOT/tests/contract-check.sh"

# check <name> <expected-status> <args...>
check() {
	local name=$1 want=$2
	shift 2
	run bash "$CHECK" "$@"
	if [[ $status -ne $want ]]; then
		printf 'FAIL: %s (status=%s want=%s out=%s)\n' "$name" "$status" "$want" "$output" >&2
		return 1
	fi
}

setup() {
	T="$(mktemp -d)"

	# Entrypoints: one real source line, one dot-source, one comment-only mention,
	# one filename in a string. The second entrypoint has its own source line.
	cat >"$T/entries.sh" <<'EOF'
source "$DIR/make.sh"
. "$DIR/other.sh"
# source "$DIR/ghost.sh" was removed
note="curl.sh appears in a string"
EOF
	cat >"$T/second.sh" <<'EOF'
source "$DIR/second-lib.sh"
EOF
	: >"$T/empty.sh"
	for name in make.sh other.sh ghost.sh curl.sh second-lib.sh; do
		: >"$T/$name"
	done

	cat >"$T/good-config.sh" <<'EOF'
#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/dispatcher.sh"

config_good() {
	:
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
EOF

	cat >"$T/indented-config.sh" <<'EOF'
#!/usr/bin/env bash
config_indented() {
	:
}
	if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
		dispatch_command "$@"
	fi
EOF

	# The dispatcher source line contains BASH_SOURCE but there is no guard.
	cat >"$T/no-guard-config.sh" <<'EOF'
#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/dispatcher.sh"

config_no_guard() {
	:
}
EOF

	cat >"$T/commented-guard-config.sh" <<'EOF'
#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/dispatcher.sh"

config_commented() {
	:
}
# if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
# 	dispatch_command "$@"
# fi
EOF

	cat >"$T/side-effect-config.sh" <<'EOF'
#!/usr/bin/env bash
touch "$MARKER"

config_side_effect() {
	:
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
EOF
}

teardown() {
	rm -rf "$T"
}

@test 'a real source statement passes' {
	check "real source statement passes" 0 sourced "$T/entries.sh" "$T/empty.sh" "$T/make.sh"
}

@test 'a dot-source statement passes' {
	check "dot source passes" 0 sourced "$T/entries.sh" "$T/empty.sh" "$T/other.sh"
}

@test 'a source in a second entrypoint passes' {
	check "source in second entrypoint passes" 0 sourced "$T/empty.sh" "$T/second.sh" "$T/second-lib.sh"
}

@test 'a comment-only source mention fails' {
	check "comment-only mention fails" 1 sourced "$T/entries.sh" "$T/empty.sh" "$T/ghost.sh"
}

@test 'a source mention inside a string fails' {
	check "string mention fails" 1 sourced "$T/entries.sh" "$T/empty.sh" "$T/curl.sh"
}

@test 'a canonical standalone guard passes' {
	check "canonical guard passes" 0 guard "$T/good-config.sh"
}

@test 'an indented standalone guard passes' {
	check "indented guard passes" 0 guard "$T/indented-config.sh"
}

@test 'a config without a guard fails' {
	check "no guard fails" 1 guard "$T/no-guard-config.sh"
}

@test 'a commented-out guard fails' {
	check "commented guard fails" 1 guard "$T/commented-guard-config.sh"
}

@test 'a top-level side-effect config passes the guard check' {
	MARKER="$T/EXECUTED" check "guard with top-level command passes" 0 guard "$T/side-effect-config.sh"
}

@test 'the checker never executes fixture code' {
	MARKER="$T/EXECUTED" run bash "$CHECK" guard "$T/side-effect-config.sh" >/dev/null 2>&1
	if [[ -e $T/EXECUTED ]]; then
		printf 'FAIL: checker executed fixture code\n' >&2
		return 1
	fi
}
