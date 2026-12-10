#!/usr/bin/env bats
# golangci-lint.bats — hermetic fixtures for the configured doc-comment rules.
# Fixtures are parsed, never executed; no network or host mutation is used.

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"

setup() {
	T="$(mktemp -d)"
	printf 'module example.com/fixture\n\ngo 1.27.0\n' >"$T/go.mod"
}

teardown() {
	rm -rf "$T"
}

check_tree() {
	cd "$T"
	run env GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off \
		golangci-lint run --config "$ROOT/.golangci.yml" ./...
}

@test 'name-first package and declarations pass' {
	cat >"$T/fixture.go" <<'EOF'
// Package fixture provides a fixture.
package fixture

// Kind names a fixture kind.
type Kind uint8

const (
	// First is the first kind.
	First Kind = iota
	// Second is the second kind.
	Second
)

// Value reports a value.
func (k Kind) Value() int { return int(k) }

// New returns a kind.
func New() Kind { return First }
EOF
	check_tree
	[[ $status -eq 0 ]] || {
		printf 'FAIL: compliant fixtures rejected: %s\n' "$output" >&2
		return 1
	}
}

@test 'a missing package comment fails' {
	cat >"$T/fixture.go" <<'EOF'
package fixture

// New returns a value.
func New() int { return 1 }
EOF
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: missing package comment accepted: %s\n' "$output" >&2
		return 1
	}
	[[ $output == *'package-comments'* ]] || {
		printf 'FAIL: package-comments finding missing: %s\n' "$output" >&2
		return 1
	}
}

@test 'a missing exported declaration comment fails' {
	cat >"$T/fixture.go" <<'EOF'
// Package fixture provides a fixture.
package fixture

func New() int { return 1 }
EOF
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: undocumented exported function accepted: %s\n' "$output" >&2
		return 1
	}
	[[ $output == *'exported: exported function New'* ]] || {
		printf 'FAIL: exported finding missing: %s\n' "$output" >&2
		return 1
	}
}

@test 'a non-name-first exported comment fails' {
	cat >"$T/fixture.go" <<'EOF'
// Package fixture provides a fixture.
package fixture

// Returns a value.
func New() int { return 1 }
EOF
	check_tree
	[[ $status -eq 1 ]] || {
		printf 'FAIL: non-name-first comment accepted: %s\n' "$output" >&2
		return 1
	}
	[[ $output == *'should be of the form "New ..."'* ]] || {
		printf 'FAIL: name-first finding missing: %s\n' "$output" >&2
		return 1
	}
}
