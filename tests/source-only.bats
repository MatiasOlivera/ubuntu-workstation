#!/usr/bin/env bats
#
# source-only.bats — black-box tests for tests/source-only-check.sh.
# Hermetic: only temp fixtures; no repo script is sourced or executed.
# shellcheck disable=SC2016 # fixture shell text is literal, never expanded here

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
CHECK="$ROOT/tests/source-only-check.sh"

# A library script with the standard shape: dispatcher source, one function,
# standalone guard. `$2` injects an extra top-level line when needed.
fixture() {
	local dest=$1 inject=$2 name=$3
	{
		printf '#!/usr/bin/env bash\n'
		printf 'source "$(dirname "${BASH_SOURCE[0]}")/../helpers/dispatcher.sh"\n'
		[[ -n $inject ]] && printf '%s\n' "$inject"
		printf '%s() {\n\t:\n}\n' "$name"
		printf 'if [[ ${BASH_SOURCE[0]} == "$0" ]]; then\n\tdispatch_command "$@"\nfi\n'
	} >"$dest"
}

# check <name> <expected-status> <file> [output-substring]
check() {
	local name=$1 want=$2 file=$3 pattern=${4:-}
	run bash "$CHECK" "$file"
	if [[ $status -ne $want ]] || [[ -n $pattern && $output != *"$pattern"* ]]; then
		printf 'FAIL: %s (status=%s want=%s out=%s)\n' "$name" "$status" "$want" "$output" >&2
		return 1
	fi
}

setup() {
	T="$(mktemp -d)"

	fixture "$T/valid.sh" '' install_fixture
	fixture "$T/command.sh" 'echo "SIDE EFFECT"' install_fixture
	fixture "$T/nofunc.sh" '' fixture_version
	fixture "$T/cmdsub.sh" 'X="$(echo hi)"' install_fixture

	# Safe top-level declarations: literals, a multiline array, and a heredoc
	# whose data contains a column-0 '}' must not be mistaken for commands.
	cat >"$T/declarations.sh" <<'EOF'
#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/../helpers/dispatcher.sh"
CONST='literal'
MAP=(
	"a b"
)

verify() {
	cat <<'DATA'
profile x {
}
DATA
}

install_fixture() {
	:
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
EOF

	# Subshell-style function: the column-0 ')' closer must end the body.
	cat >"$T/subshell.sh" <<'EOF'
#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/../helpers/dispatcher.sh"

fixture_verify() (
	:
)

install_fixture() {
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

@test 'a valid library script passes' {
	check "valid script passes" 0 "$T/valid.sh"
}

@test 'a top-level command fails' {
	check "top-level command fails" 1 "$T/command.sh" "top-level command"
}

@test 'a script without an install or config function fails' {
	check "no install/config function fails" 1 "$T/nofunc.sh" "no install_*/config_* function"
}

@test 'top-level command substitution fails' {
	check "command substitution at top level fails" 1 "$T/cmdsub.sh" "top-level command"
}

@test 'inert top-level declarations pass' {
	check "inert declarations pass" 0 "$T/declarations.sh"
}

@test 'a subshell-style function passes' {
	check "subshell-style function passes" 0 "$T/subshell.sh"
}
