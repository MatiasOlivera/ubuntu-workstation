#!/usr/bin/env bats

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="$ROOT/provision/application/oh-my-zsh-plugins/oh-my-zsh-plugins.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/home"
	export HOME="$T/home" ZSH_CUSTOM="$T/home/.oh-my-zsh/custom"
	export STUB_DIR="$T/stubs" GIT_FAILS_PER_CLONE=1
	mkdir -p "$STUB_DIR"

	cat > "$T/bin/git" <<'EOF'
#!/usr/bin/env bash
url="" dest=""
for arg in "$@"; do
	case $arg in https://*) url=$arg ;; esac
	dest=$arg
done
name=${url##*/}
name=${name%.git}
attempt_file="$STUB_DIR/$name-attempts"
attempt=0
[[ ! -f $attempt_file ]] || read -r attempt < "$attempt_file"
attempt=$((attempt + 1))
printf '%s\n' "$attempt" > "$attempt_file"
printf '%s\n' "$*" >> "$STUB_DIR/git-calls"
mkdir -p "$dest/.git"
printf 'partial\n' > "$dest/partial"
if ((attempt <= GIT_FAILS_PER_CLONE)); then
	exit 128
fi
rm -f "$dest/partial"
printf 'complete\n' > "$dest/complete"
EOF

	cat > "$T/bin/sleep" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF

	chmod +x "$T/bin/"*
	export PATH="$T/bin:$PATH"
}

teardown() {
	rm -rf "$T"
}

@test 'plugin clones retry without publishing partial checkouts' {
	run bash "$SRC" install
	[[ $status -eq 0 ]] &&
		[[ $(wc -l < "$STUB_DIR/git-calls") -eq 4 ]] &&
		[[ $(grep -cF 'https://github.com/zsh-users/zsh-autosuggestions' "$STUB_DIR/git-calls") -eq 2 ]] &&
		[[ $(grep -cF 'https://github.com/zsh-users/zsh-syntax-highlighting' "$STUB_DIR/git-calls") -eq 2 ]] &&
		[[ -f "$ZSH_CUSTOM/plugins/zsh-autosuggestions/complete" &&
			! -e "$ZSH_CUSTOM/plugins/zsh-autosuggestions/partial" &&
			-f "$ZSH_CUSTOM/plugins/zsh-syntax-highlighting/complete" &&
			! -e "$ZSH_CUSTOM/plugins/zsh-syntax-highlighting/partial" ]] &&
		[[ -z $(find "$ZSH_CUSTOM" -type d -name '.clone.*' -print -quit) ]] ||
		diagnose "interrupted clone was not retried safely (status=$status calls=[$(cat "$STUB_DIR/git-calls" 2>/dev/null)])"
}

@test 'an exhausted plugin clone stops before the next plugin' {
	export GIT_FAILS_PER_CLONE=4
	run bash "$SRC" install
	[[ $status -ne 0 && $(wc -l < "$STUB_DIR/git-calls") -eq 4 &&
		! -e "$ZSH_CUSTOM/plugins/zsh-autosuggestions" &&
		! -e "$ZSH_CUSTOM/plugins/zsh-syntax-highlighting" &&
		-z $(find "$ZSH_CUSTOM" -type d -name '.clone.*' -print -quit) ]] ||
		diagnose "exhausted plugin clone was masked (status=$status calls=$(wc -l < "$STUB_DIR/git-calls"))"
}

@test 'version reports present once both plugins exist' {
	run bash "$SRC" version
	[[ $status -ne 0 ]] || diagnose "expected non-zero before install"
	mkdir -p "$HOME/.oh-my-zsh/custom/plugins/zsh-autosuggestions" \
		"$HOME/.oh-my-zsh/custom/plugins/zsh-syntax-highlighting"
	run bash "$SRC" version
	[[ $status -eq 0 && $output == present ]] || diagnose "expected present, got rc=$status out=$output"
}
