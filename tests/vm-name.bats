#!/usr/bin/env bats
#
# vm-name.bats — black-box checks for tests/vm-name.sh. Hermetic.

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
SRC="$ROOT/tests/vm-name.sh"

setup() {
	a="$(bash "$SRC" /tmp/agent-a/ubuntu-workstation)"
	b="$(bash "$SRC" /tmp/agent-b/ubuntu-workstation)"
	a_again="$(bash "$SRC" /tmp/agent-a/ubuntu-workstation)"
	name_re='^ubuntu-workstation-test-[a-z0-9]([a-z0-9-]*[a-z0-9])?-[0-9A-Za-z]+$'

	original="$(bash "$SRC" /home/user/ubuntu-workstation)"
	weird="$(bash "$SRC" '/tmp/Agent A/work tree_v1')"
	long="$(bash "$SRC" '/tmp/this-is-a-very-long-worktree-directory-name')"

	# base62() unit checks (source-only: no CLI side effects).
	# shellcheck source=tests/vm-name.sh
	source "$SRC"
}

@test 'different worktrees get different VMs' {
	if [[ $a == "$b" ]]; then
		printf 'FAIL: different worktrees get different VMs (both %s)\n' "$a" >&2
		return 1
	fi
}

@test 'the same worktree gets the same VM' {
	if [[ $a != "$a_again" ]]; then
		printf 'FAIL: same worktree gets the same VM (%s vs %s)\n' "$a" "$a_again" >&2
		return 1
	fi
}

@test 'a VM name is recognizable and Multipass-safe' {
	if [[ ! $a =~ $name_re ]]; then
		printf 'FAIL: name is recognizable and Multipass-safe (%s)\n' "$a" >&2
		return 1
	fi
}

@test 'the checkout directory appears as a readable slug' {
	if [[ $a != ubuntu-workstation-test-ubuntu-workstation-* ]]; then
		printf 'FAIL: checkout directory appears as a readable slug (%s)\n' "$a" >&2
		return 1
	fi
}

@test 'the digest suffix is base62 and compact' {
	suffix="${a##*-}"
	if [[ ! $suffix =~ ^[0-9A-Za-z]{1,9}$ ]]; then
		printf 'FAIL: digest suffix is base62 and compact (%s)\n' "$suffix" >&2
		return 1
	fi
}

@test 'the original repository gets its own VM' {
	if [[ $original != ubuntu-workstation-test-ubuntu-workstation-* || $original == "$a" ]]; then
		printf 'FAIL: original repository gets its own VM (%s)\n' "$original" >&2
		return 1
	fi
}

@test 'odd path characters yield a safe readable name' {
	if [[ ! $weird =~ $name_re || $weird != ubuntu-workstation-test-work-tree-v1-* ]]; then
		printf 'FAIL: odd path characters yield a safe, readable name (%s)\n' "$weird" >&2
		return 1
	fi
}

@test 'the slug length is bounded' {
	if (( ${#long} > 59 )); then
		printf 'FAIL: slug length is bounded (%s chars: %s)\n' "${#long}" "$long" >&2
		return 1
	fi
}

@test 'the default path is the current directory' {
	if [[ $(bash "$SRC") != "$(bash "$SRC" "$PWD")" ]]; then
		printf 'FAIL: default path is the current directory\n' >&2
		return 1
	fi
}

@test 'base62 handles single-digit boundaries' {
	if [[ $(base62 0) != 0 || $(base62 9) != 9 || $(base62 10) != a ||
		$(base62 35) != z || $(base62 36) != A || $(base62 61) != Z ]]; then
		printf 'FAIL: base62 single-digit boundaries\n' >&2
		return 1
	fi
}

@test 'base62 handles multi-digit rollover' {
	if [[ $(base62 62) != 10 || $(base62 63) != 11 || $(base62 3844) != 100 ]]; then
		printf 'FAIL: base62 multi-digit rollover\n' >&2
		return 1
	fi
}

@test 'base62 matches a known large conversion' {
	if [[ $(base62 44928170029951) != cKZ6KOET ]]; then
		printf 'FAIL: base62 large value (%s)\n' "$(base62 44928170029951)" >&2
		return 1
	fi
}
