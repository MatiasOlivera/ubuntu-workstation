#!/usr/bin/env bats
#
# docker-compose.bats — hermetic checks for install_docker_compose.
# Stubs sudo and docker; no apt or system changes on the host.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="$ROOT/provision/application/docker-compose/docker-compose.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin"
	export STUB_DIR="$T"

	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
EOF
	cat > "$T/bin/docker" <<'EOF'
#!/usr/bin/env bash
case "$*" in
	'compose version') printf 'Docker Compose version v2.35.0\n' ;;
esac
EOF
	chmod +x "$T/bin"/*
	PATH="$T/bin:$PATH"
	export PATH

	run bash -c '
		source "$1"
		install_docker_compose
		printf "compose-caller-continued\n"
	' _ "$SRC" 2>&1
	compose_rc=$status
	compose_output=$output
}

teardown() {
	rm -rf "$T"
}

@test 'install_docker_compose returns status zero' {
	[[ $compose_rc -eq 0 ]] || diagnose "install_docker_compose: status $compose_rc"
}

@test 'install_docker_compose lets the caller continue' {
	grep -q 'compose-caller-continued' <<<"$compose_output" || diagnose 'install_docker_compose: caller stopped early'
}
