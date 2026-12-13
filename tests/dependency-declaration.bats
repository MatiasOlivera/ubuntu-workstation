#!/usr/bin/env bats

setup() {
	REPO_ROOT="$(mktemp -d)"
	mkdir -p "$REPO_ROOT/provision/application/bun" "$REPO_ROOT/workstation/internal/capability"
	printf 'var packageCatalog = []packageSpec{{name: "unzip", apt: "unzip"}}\n' >"$REPO_ROOT/workstation/internal/capability/package.go"
	counter=0
}

teardown() {
	rm -rf "$REPO_ROOT"
}

@test "a support package installed outside the package tree fails the check" {
	printf '#!/usr/bin/env bash\nsudo apt install -y unzip\n' >"$REPO_ROOT/provision/application/bun/bun.sh"

	run bash "$BATS_TEST_DIRNAME/dependency-declaration-check.sh" "$REPO_ROOT"
	[ "$status" -ne 0 ]
	[[ "$output" == *'unzip'* ]]
}

@test "a capability that only declares dependencies passes the check" {
	printf '#!/usr/bin/env bash\nprintf ok\n' >"$REPO_ROOT/provision/application/bun/bun.sh"
	printf '{"dependsOn":{"package":["unzip"]}}\n' >"$REPO_ROOT/provision/application/bun/dependencies.json"

	run bash "$BATS_TEST_DIRNAME/dependency-declaration-check.sh" "$REPO_ROOT"
	[ "$status" -eq 0 ]
}
