#!/usr/bin/env bats
# dev-environment.bats — assert the declared development environment wiring.
# Hermetic: reads repository files only; runs no container and no network request.

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"

@test 'the image definition lives at the repository root' {
	[[ -f "$ROOT/Dockerfile" ]]
}

@test 'the dev container builds the root image from the checkout' {
	grep -qE '"dockerfile"[[:space:]]*:[[:space:]]*"\.\./Dockerfile"' "$ROOT/.devcontainer/devcontainer.json" &&
		grep -qE '"context"[[:space:]]*:[[:space:]]*"\.\."' "$ROOT/.devcontainer/devcontainer.json"
}

@test 'compose and image publication use the root image' {
	grep -qE '^[[:space:]]*dockerfile:[[:space:]]*Dockerfile[[:space:]]*$' "$ROOT/tests/compose.yml" &&
		grep -qE '^[[:space:]]*file:[[:space:]]*Dockerfile[[:space:]]*$' "$ROOT/.github/workflows/test-image.yml"
}

@test 'the CI gate is one container job with no host tool installation' {
	! grep -qE 'apt-get install|setup-go|go-version-file|python3 -m unittest' "$ROOT/.github/workflows/test.yml" &&
		grep -qE 'bash scripts/dev.sh check' "$ROOT/.github/workflows/test.yml"
}

@test 'the facade fails closed and covers every check tier' {
	! grep -q 'skip: shellcheck' "$ROOT/tests/test.sh" &&
		! grep -q 'skip: shellcheck' "$ROOT/tests/static-test.sh" &&
		grep -qE 'command -v shellcheck' "$ROOT/tests/static-test.sh" &&
		grep -q 'no legacy Python parsers' "$ROOT/tests/static-test.sh" &&
		grep -qE 'go-toolchain-test\.sh' "$ROOT/tests/go-test.sh" &&
		grep -qE 'golangci-lint run' "$ROOT/tests/go-test.sh"
}

@test 'the Multipass path runs the full test gate in Docker first' {
	grep -qF 'docker compose -f "$ROOT/tests/compose.yml" run --rm test' "$ROOT/tests/test.sh" &&
		grep -qF 'run_static_checks' "$ROOT/tests/static-test.sh" &&
		grep -qF 'fail "bats not installed' "$ROOT/tests/static-test.sh"
}

@test 'no live configuration or document names the old image path' {
	run grep -rl --exclude=dev-environment.bats -- 'tests/Dockerfile' \
		"$ROOT/.github" "$ROOT/tests" "$ROOT/.agents" \
		"$ROOT/docs/development-direction.md" "$ROOT/AGENTS.md"
	[[ $status -ne 0 ]]
}
