#!/usr/bin/env bats

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${NODE_SRC:-$ROOT/provision/application/node/node.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/sysbin" "$T/home" "$T/stubs"
	export STUB_DIR="$T/stubs"
	export HOME="$T/home"

	for b in awk basename bash cat dirname grep head mkdir printf rm tr; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done

	cat > "$T/bin/fnm" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/fnm-calls"
exit 0
EOF
	chmod +x "$T/bin/fnm"
}

teardown() {
	rm -rf "$T"
}

@test 'install invokes fnm install 24 when node is absent' {
	run env PATH="$T/bin:$T/sysbin" HOME="$HOME" STUB_DIR="$STUB_DIR" bash "$SRC" install
	[[ $status -eq 0 ]] && grep -Fxq 'install 24' "$STUB_DIR/fnm-calls" ||
		diagnose "expected fnm install 24 (rc=$status out=$output)"
}

@test 'install uses fnm from ~/.local/share/fnm when not on PATH' {
	mkdir -p "$HOME/.local/share/fnm"
	mv "$T/bin/fnm" "$HOME/.local/share/fnm/fnm"
	run env PATH="$T/sysbin" HOME="$HOME" STUB_DIR="$STUB_DIR" bash "$SRC" install
	[[ $status -eq 0 ]] && grep -Fxq 'install 24' "$STUB_DIR/fnm-calls" ||
		diagnose "expected ~/.local/share/fnm/fnm install 24 (rc=$status out=$output)"
}

@test 'install skips when node is already present under fnm' {
	mkdir -p "$HOME/.local/share/fnm/node-versions/v24.1.0/installation/bin"
	cat > "$HOME/.local/share/fnm/node-versions/v24.1.0/installation/bin/node" <<'EOF'
#!/usr/bin/env bash
printf 'v24.1.0\n'
EOF
	chmod +x "$HOME/.local/share/fnm/node-versions/v24.1.0/installation/bin/node"

	run env PATH="$T/bin:$T/sysbin" HOME="$HOME" STUB_DIR="$STUB_DIR" bash "$SRC" install
	[[ $status -eq 0 && $output == *'skip: node already installed (v24.1.0)'* ]] &&
		[[ ! -e $STUB_DIR/fnm-calls ]] ||
		diagnose "expected skip without calling fnm (rc=$status out=$output)"
}

@test 'install fails when fnm is missing' {
	rm -f "$T/bin/fnm"
	run env PATH="$T/sysbin" HOME="$HOME" STUB_DIR="$STUB_DIR" bash "$SRC" install
	[[ $status -ne 0 ]] || diagnose "expected failure when fnm is missing"
}

@test 'version reports node version from fnm directory without PATH' {
	run env PATH="$T/sysbin" HOME="$HOME" bash "$SRC" version
	[[ $status -ne 0 ]] || diagnose "expected non-zero before node install"

	mkdir -p "$HOME/.local/share/fnm/node-versions/v24.1.0/installation/bin"
	cat > "$HOME/.local/share/fnm/node-versions/v24.1.0/installation/bin/node" <<'EOF'
#!/usr/bin/env bash
printf 'v24.1.0\n'
EOF
	chmod +x "$HOME/.local/share/fnm/node-versions/v24.1.0/installation/bin/node"

	run env PATH="$T/sysbin" HOME="$HOME" bash "$SRC" version
	[[ $status -eq 0 && $output == v24.1.0 ]] ||
		diagnose "expected v24.1.0, got rc=$status out=$output"
}
