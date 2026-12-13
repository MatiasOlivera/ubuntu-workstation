#!/usr/bin/env bats
#
# dotfiles-convergence.bats — hermetic checks for issue #82.
# Stubs curl with a fake oh-my-zsh installer that records its arguments; no
# network, sudo, real installer, or host dotfile is touched. Fail-closed.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

check_line() {
	local file=$1 line=$2
	[[ -f $file ]] && grep -Fxq -- "$line" "$file"
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/stubs" "$T/home"

	# The fake curl writes a fake installer to the requested output file; the fake
	# installer records the arguments it received, one per line.
	cat > "$T/stubs/curl" <<'STUB'
#!/usr/bin/env bash
out= prev=
for arg in "$@"; do
	[[ $prev == -o || $prev == --output ]] && out=$arg
	prev=$arg
done
[[ -n $out ]] || exit 2
printf '%s\n' 'printf "%s\n" "$@" > "$OMZ_ARGS_FILE"' > "$out"
STUB
	chmod +x "$T/stubs/curl"

	export HOME="$T/home"
	export PATH="$T/stubs:$PATH"
	export OMZ_ARGS_FILE="$T/omz-args"

	source "$ROOT/provision/application/oh-my-zsh/oh-my-zsh.sh"

	run install_oh_my_zsh 2>&1
	rc=$status
	out=$output

	cp "$OMZ_ARGS_FILE" "$T/omz-args-first"

	# A second run must skip the installer and leave no new arguments behind.
	: > "$OMZ_ARGS_FILE"
	mkdir -p "$HOME/.oh-my-zsh"
	run install_oh_my_zsh 2>&1
	rc2=$status
	out2=$output
}

teardown() {
	rm -rf "$T"
}

@test 'the oh-my-zsh installer runs successfully' {
	[[ $rc -eq 0 ]] || diagnose "installer runs: expected status 0, got $rc ($out)"
}

@test 'the oh-my-zsh installer preserves the zshrc' {
	check_line "$T/omz-args-first" --keep-zshrc || diagnose 'installer flags: missing --keep-zshrc'
}

@test 'the oh-my-zsh installer runs unattended' {
	check_line "$T/omz-args-first" --unattended || diagnose 'installer flags: missing --unattended'
}

@test 'an installed oh-my-zsh skips the installer' {
	[[ $rc2 -eq 0 && $out2 == skip:* ]] || diagnose "installed guard: expected skip with status 0, got $rc2 ($out2)"
}

@test 'an installed oh-my-zsh leaves no new installer arguments' {
	[[ ! -s $OMZ_ARGS_FILE ]] || diagnose 'installed guard: installer ran again'
}

@test 'the chezmoi step applies dotfiles with --force' {
	grep -qF '"chezmoi", "apply", "--force", "--source"' \
		"$ROOT/workstation/internal/capability/task.go" ||
		diagnose 'chezmoi step: missing --force on the Go apply command'
}
