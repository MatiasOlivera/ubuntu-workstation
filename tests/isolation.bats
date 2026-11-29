#!/usr/bin/env bats
# isolation.bats — assert the code-executing tier stays hardened (ADR 0006).
# Contract-only: reads config files, runs no container and makes no requests.

ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"

@test 'compose drops capabilities' {
	grep -qE -- '^[[:space:]]*cap_drop:' "$ROOT/tests/compose.yml"
}

@test 'compose drops ALL capabilities' {
	grep -qE -- '^[[:space:]]*-[[:space:]]+ALL[[:space:]]*$' "$ROOT/tests/compose.yml"
}

@test 'compose forbids new privileges' {
	grep -qE -- 'no-new-privileges' "$ROOT/tests/compose.yml"
}

@test 'compose has no network' {
	grep -qE -- '^[[:space:]]*network_mode:[[:space:]]*none[[:space:]]*$' "$ROOT/tests/compose.yml"
}

@test 'compose mounts the checkout read-only' {
	grep -qE -- '/work:ro' "$ROOT/tests/compose.yml"
}

@test 'compose declares a build cache source' {
	grep -qE -- '^[[:space:]]*cache_from:' "$ROOT/tests/compose.yml"
}

@test 'compose cache source is the published image' {
	grep -qE -- 'ghcr.io/matiasolivera/ubuntu-workstation-test:latest' "$ROOT/tests/compose.yml"
}

@test 'the test-image workflow drops capabilities' {
	grep -qE -- '--cap-drop=ALL' "$ROOT/.github/workflows/test-image.yml"
}

@test 'the test-image workflow forbids new privileges' {
	grep -qE -- '--security-opt=no-new-privileges' "$ROOT/.github/workflows/test-image.yml"
}

@test 'the test-image workflow has no network' {
	grep -qE -- '--network=none' "$ROOT/.github/workflows/test-image.yml"
}

@test 'the test-image workflow mounts the checkout read-only' {
	grep -qE -- '/work:ro' "$ROOT/.github/workflows/test-image.yml"
}

@test 'publishing exports an importable cache' {
	grep -qE -- 'type=inline' "$ROOT/.github/workflows/test-image.yml"
}

@test 'the gate selects no image mode' {
	! grep -qE -- 'ci-image-mode' "$ROOT/.github/workflows/test.yml"
}

@test 'the gate references no published image' {
	! grep -qE -- 'TEST_IMAGE' "$ROOT/.github/workflows/test.yml"
}

@test 'the gate pulls no image' {
	! grep -qE -- 'docker pull' "$ROOT/.github/workflows/test.yml"
}

@test 'the gate builds from the checkout' {
	grep -qE -- 'docker compose -f tests/compose.yml run --rm test' "$ROOT/.github/workflows/test.yml"
}
