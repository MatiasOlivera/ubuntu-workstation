#!/usr/bin/env bats

@test "direct install phase without the dependency marker fails with the CLI instruction" {
	run env -u UW_DEPENDENCIES_SATISFIED bash "$BATS_TEST_DIRNAME/../provision/install.sh"
	[ "$status" -ne 0 ]
	[[ "$output" == *'uw install'* ]]
}
