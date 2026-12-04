#!/usr/bin/env bats
#
# docker.bats — hermetic checks for install_docker (issue #163).
# Stubs sudo/docker/newgrp; no apt, group changes or shell hijacking on the host.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="$ROOT/provision/application/docker/docker.sh"
COMPOSE_SRC="$ROOT/provision/application/docker-compose/docker-compose.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/home"
	export STUB_DIR="$T" HOME="$T/home" USER=test-user

	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
EOF
	cat > "$T/bin/docker" <<'EOF'
#!/usr/bin/env bash
case "$*" in
	--version) printf 'Docker version 28.0.0, build stub\n' ;;
	'compose version') printf 'Docker Compose version v2.35.0\n' ;;
esac
EOF
	cat > "$T/bin/newgrp" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/newgrp-calls"
EOF
	chmod +x "$T/bin"/*
	PATH="$T/bin:$PATH"
	export PATH

	run bash -c '
		source "$1"
		install_docker
		printf "caller-continued\n"
	' _ "$SRC" 2>&1
	rc=$status
	combined=$output

	run bash -c '
		source "$1"
		install_docker_compose
		printf "compose-caller-continued\n"
	' _ "$COMPOSE_SRC" 2>&1
	compose_rc=$status
	compose_output=$output
}

teardown() {
	rm -rf "$T"
}

@test 'install_docker returns status zero' {
	[[ $rc -eq 0 ]] || diagnose "install_docker: status $rc"
}

@test 'install_docker lets the caller continue' {
	grep -q 'caller-continued' <<<"$combined" || diagnose 'install_docker: caller stopped early'
}

@test 'install_docker does not start a new shell mid-run' {
	[[ ! -e $T/newgrp-calls ]] || diagnose 'install_docker: invoked newgrp mid-run'
}

@test 'install_docker ensures the docker group' {
	grep -qx 'groupadd -f docker' "$T/sudo-calls" 2>/dev/null || diagnose 'install_docker: docker group not ensured'
}

@test 'install_docker adds the user to the docker group' {
	grep -qx "usermod -aG docker $USER" "$T/sudo-calls" 2>/dev/null || diagnose 'install_docker: user not added to docker group'
}

@test 'install_docker_compose returns status zero' {
	[[ $compose_rc -eq 0 ]] || diagnose "install_docker_compose: status $compose_rc"
}

@test 'install_docker_compose lets the caller continue' {
	grep -q 'compose-caller-continued' <<<"$compose_output" || diagnose 'install_docker_compose: caller stopped early'
}
