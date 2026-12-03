#!/usr/bin/env bats
# manifests.bats — hermetic fixtures for report manifest validation.
# Fixtures live in a temporary tree; no repo script is sourced or executed.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
CHECK="$ROOT/tests/reports/manifest-check.sh"

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/setup/application/alpha" "$T/setup/application/beta" \
		"$T/setup/setup-step/sync"
	cat >"$T/setup/application/alpha/alpha.sh" <<'EOF'
install_alpha() { :; }
alpha_version() { :; }
alpha_config_guard() { :; }
EOF
	cat >"$T/setup/application/beta/beta.sh" <<'EOF'
install_beta() { :; }
beta_version() { :; }
EOF
}

teardown() {
	rm -rf "$T"
}

check_tree() {
	run bash "$CHECK" "$T"
}

@test 'a well-formed manifest passes' {
	printf 'version\talpha\talpha_version\nconfig\talpha-default\talpha_config_guard\n' \
		>"$T/setup/application/alpha/report.tsv"
	check_tree
	[[ $status -eq 0 ]] || {
		printf 'FAIL: valid manifest rejected: %s\n' "$output" >&2
		return 1
	}
}

@test 'a row with too few columns fails' {
	printf 'version\talpha\n' >"$T/setup/application/alpha/report.tsv"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: malformed row accepted: %s\n' "$output" >&2
		return 1
	}
}

@test 'an unknown row kind fails' {
	printf 'other\talpha\talpha_version\n' >"$T/setup/application/alpha/report.tsv"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: unknown kind accepted: %s\n' "$output" >&2
		return 1
	}
}

@test 'a duplicate label within a kind fails' {
	printf 'version\talpha\talpha_version\nversion\talpha\tbeta_version\n' \
		>"$T/setup/application/alpha/report.tsv"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: duplicate label accepted: %s\n' "$output" >&2
		return 1
	}
}

@test 'a checker declared in another capability fails' {
	printf 'version\talpha\tbeta_version\n' >"$T/setup/application/alpha/report.tsv"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: foreign checker accepted: %s\n' "$output" >&2
		return 1
	}
	[[ $output == *'beta_version'* ]] || {
		printf 'FAIL: foreign checker not named: %s\n' "$output" >&2
		return 1
	}
}

@test 'a checker with no declaration fails' {
	printf 'version\talpha\tmissing_version\n' >"$T/setup/application/alpha/report.tsv"
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: undeclared checker accepted: %s\n' "$output" >&2
		return 1
	}
}

@test 'a setup-step manifest uses its own declaration' {
	cat >"$T/setup/setup-step/sync/sync.sh" <<'EOF'
config_sync_credentials() { :; }
EOF
	printf 'config\tsync-info\tconfig_sync_credentials\n' \
		>"$T/setup/setup-step/sync/report.tsv"
	check_tree
	[[ $status -eq 0 ]] || {
		printf 'FAIL: setup-step manifest rejected: %s\n' "$output" >&2
		return 1
	}
}

@test 'the validator never executes fixture code' {
	cat >"$T/setup/application/alpha/alpha.sh" <<'EOF'
touch "$MARKER"
alpha_version() { :; }
EOF
	printf 'version\talpha\talpha_version\n' >"$T/setup/application/alpha/report.tsv"
	MARKER="$T/EXECUTED" check_tree
	[[ ! -e $T/EXECUTED ]] || {
		printf 'FAIL: validator executed fixture code\n' >&2
		return 1
	}
}
