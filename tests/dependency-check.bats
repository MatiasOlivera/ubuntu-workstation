#!/usr/bin/env bats
# dependency-check.bats — hermetic fixtures for the one-way source rule.
# Fixtures live in a temporary tree; no repo script is sourced or executed.

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
CHECK="$ROOT/tests/dependency-check.sh"

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/provision/application/alpha" "$T/provision/application/beta" \
		"$T/provision/repository/db" "$T/provision/repository/net" \
		"$T/provision/task/sync" "$T/provision/shared"
	: >"$T/provision/shared/common.sh"
	: >"$T/provision/shared/dispatcher.sh"
}

teardown() {
	rm -rf "$T"
}

check_tree() {
	run bash "$CHECK" "$T"
}

@test 'an application may source a shared helper' {
	cat >"$T/provision/application/alpha/alpha.sh" <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"
install_alpha() { :; }
EOF
	check_tree
	[[ $status -eq 0 ]] || {
		printf 'FAIL: allowed helper source rejected: %s\n' "$output" >&2
		return 1
	}
}

@test 'an application may source a repository definition' {
	cat >"$T/provision/application/alpha/alpha.sh" <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/../../repository/db/db.sh"
install_alpha() { :; }
EOF
	cat >"$T/provision/repository/db/db.sh" <<'EOF'
install_db_repository() { :; }
EOF
	check_tree
	[[ $status -eq 0 ]] || {
		printf 'FAIL: allowed repository source rejected: %s\n' "$output" >&2
		return 1
	}
}

@test 'a repository may source a shared helper' {
	cat >"$T/provision/repository/db/db.sh" <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/../../shared/common.sh"
install_db_repository() { :; }
EOF
	check_tree
	[[ $status -eq 0 ]] || {
		printf 'FAIL: allowed helper source rejected: %s\n' "$output" >&2
		return 1
	}
}

@test 'a capability may source its own sibling' {
	cat >"$T/provision/application/alpha/alpha.sh" <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/alpha-config.sh"
install_alpha() { :; }
EOF
	: >"$T/provision/application/alpha/alpha-config.sh"
	check_tree
	[[ $status -eq 0 ]] || {
		printf 'FAIL: sibling source rejected: %s\n' "$output" >&2
		return 1
	}
}

@test 'an application sourcing another application fails' {
	cat >"$T/provision/application/alpha/alpha.sh" <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/../beta/beta.sh"
install_alpha() { :; }
EOF
	: >"$T/provision/application/beta/beta.sh"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: cross-application source accepted: %s\n' "$output" >&2
		return 1
	}
	[[ $output == *'application/beta/beta.sh'* ]] || {
		printf 'FAIL: offending target missing from output: %s\n' "$output" >&2
		return 1
	}
}

@test 'an application sourcing a task capability fails' {
	cat >"$T/provision/application/alpha/alpha.sh" <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/../../task/sync/sync.sh"
install_alpha() { :; }
EOF
	: >"$T/provision/task/sync/sync.sh"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: application to task source accepted: %s\n' "$output" >&2
		return 1
	}
}

@test 'a repository sourcing another repository fails' {
	cat >"$T/provision/repository/db/db.sh" <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/../net/net.sh"
install_db_repository() { :; }
EOF
	: >"$T/provision/repository/net/net.sh"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: cross-repository source accepted: %s\n' "$output" >&2
		return 1
	}
}

@test 'a repository sourcing an application fails' {
	cat >"$T/provision/repository/db/db.sh" <<'EOF'
source "$(dirname "${BASH_SOURCE[0]}")/../../application/alpha/alpha.sh"
install_db_repository() { :; }
EOF
	: >"$T/provision/application/alpha/alpha.sh"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: repository to application source accepted: %s\n' "$output" >&2
		return 1
	}
}

@test 'a commented source line is ignored' {
	cat >"$T/provision/application/alpha/alpha.sh" <<'EOF'
# source "$(dirname "${BASH_SOURCE[0]}")/../beta/beta.sh"
install_alpha() { :; }
EOF
	check_tree
	[[ $status -eq 0 ]] || {
		printf 'FAIL: comment treated as a source: %s\n' "$output" >&2
		return 1
	}
}

@test 'the checker never executes fixture code' {
	cat >"$T/provision/application/alpha/alpha.sh" <<'EOF'
touch "$MARKER"
install_alpha() { :; }
EOF
	MARKER="$T/EXECUTED" check_tree
	[[ ! -e $T/EXECUTED ]] || {
		printf 'FAIL: checker executed fixture code\n' >&2
		return 1
	}
}
