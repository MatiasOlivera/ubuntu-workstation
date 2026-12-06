#!/usr/bin/env bats

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

setup() {
	T="$(mktemp -d)"
	source "$ROOT/provision/shared/dispatcher.sh"
	DISPATCH_PACKAGE=widget
	install_widget() { printf 'install\n'; }
	widget_version() { printf 'version\n'; }
	apply_widget() { printf 'apply\n'; }
	widget_guard() { printf 'guard\n'; }
	register_widget() { printf 'register\n'; }
	apply_widget_theme() { printf 'apply-theme\n'; }
	widget_theme_guard() { printf 'guard-theme\n'; }
	register_widget_source() { printf 'register-source\n'; }
	config_widget() { printf 'config\n'; }
	install_widget_repository() { printf 'repository\n'; }
}

teardown() {
	rm -rf "$T"
}

@test 'install and version dispatch to the application contract' {
	run dispatch_command install
	[[ $status -eq 0 && $output == install ]] || {
		printf 'FAIL: install dispatch (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
	run dispatch_command version
	[[ $status -eq 0 && $output == version ]] || {
		printf 'FAIL: version dispatch (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}

@test 'apply and guard dispatch to the task contract' {
	run dispatch_command apply
	[[ $status -eq 0 && $output == apply ]] || {
		printf 'FAIL: apply dispatch (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
	run dispatch_command guard
	[[ $status -eq 0 && $output == guard ]] || {
		printf 'FAIL: guard dispatch (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}

@test 'register dispatches to the repository contract' {
	run dispatch_command register
	[[ $status -eq 0 && $output == register ]] || {
		printf 'FAIL: register dispatch (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}

@test 'component form dispatches to the named component' {
	run dispatch_command theme apply
	[[ $status -eq 0 && $output == apply-theme ]] || {
		printf 'FAIL: component apply (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
	run dispatch_command theme guard
	[[ $status -eq 0 && $output == guard-theme ]] || {
		printf 'FAIL: component guard (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
	run dispatch_command source register
	[[ $status -eq 0 && $output == register-source ]] || {
		printf 'FAIL: component register (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}

@test 'an unknown command fails with a usage error' {
	run dispatch_command bogus
	[[ $status -eq 2 && $output == *'unknown command'* ]] || {
		printf 'FAIL: unknown command (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}

@test 'retired config and repository verbs are rejected' {
	run dispatch_command config
	[[ $status -eq 2 ]] || {
		printf 'FAIL: config verb accepted (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
	run dispatch_command repository
	[[ $status -eq 2 ]] || {
		printf 'FAIL: repository verb accepted (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}
