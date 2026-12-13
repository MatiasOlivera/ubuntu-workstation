#!/usr/bin/env bats
#
# dotfiles-convergence.bats — hermetic checks for issue #82.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

@test 'the oh-my-zsh installer preserves the zshrc and runs unattended' {
	grep -qF '"--keep-zshrc", "--unattended"' \
		"$ROOT/workstation/internal/capability/application_installer.go" ||
		diagnose 'oh-my-zsh installer flags: missing --keep-zshrc --unattended in Go'
}

@test 'the chezmoi step applies dotfiles with --force' {
	grep -qF '"chezmoi", "apply", "--force", "--source"' \
		"$ROOT/workstation/internal/capability/task.go" ||
		diagnose 'chezmoi step: missing --force on the Go apply command'
}
