#!/usr/bin/env bats
# obs.bats — hermetic checks for the OBS app and plugin capabilities.
# flatpak and sudo are stubs; no package manager runs on the host.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
OBS_SRC="$ROOT/provision/application/obs/obs.sh"
PLUGINS_SRC="$ROOT/provision/application/obs-plugins/obs-plugins.sh"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin"
	STUB_DIR="$T"
	export STUB_DIR

	cat >"$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
exec "$@"
EOF
	cat >"$T/bin/flatpak" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/flatpak-calls"
case "$1" in
info)
	[[ ${OBS_PRESENT:-0} == 1 && $2 == com.obsproject.Studio ]] || exit 1
	printf 'Version: 30.0\n'
	;;
list)
	[[ ${PLUGINS_PRESENT:-0} == 1 ]] || exit 1
	printf 'com.obsproject.Studio.Plugin.SceneSwitcher\n'
	;;
install)
	:
	;;
*)
	exit 2
	;;
esac
EOF
	chmod +x "$T/bin/"*
	PATH="$T/bin:$PATH"
	export PATH
}

teardown() {
	rm -rf "$T"
}

install_args() {
	grep '^install ' "$STUB_DIR/flatpak-calls" 2>/dev/null || true
}

@test 'installing OBS does not install plugins' {
	run bash -c 'source "$1"; install_obs' _ "$OBS_SRC"
	[[ $status -eq 0 ]] || diagnose "install obs (rc=$status out=$output)"
	[[ $(install_args) == 'install flathub -y com.obsproject.Studio' ]] ||
		diagnose "app-only install arguments: $(install_args)"
}

@test 'an installed OBS skips without installing anything' {
	OBS_PRESENT=1 run bash -c 'source "$1"; install_obs' _ "$OBS_SRC"
	[[ $status -eq 0 ]] || diagnose "installed obs (rc=$status out=$output)"
	[[ -z $(install_args) ]] || diagnose "installed obs still installed: $(install_args)"
}

@test 'installing plugins leaves the app alone' {
	run bash -c 'source "$1"; install_obs_plugins' _ "$PLUGINS_SRC"
	[[ $status -eq 0 ]] || diagnose "install plugins (rc=$status out=$output)"
	local args
	args="$(install_args)"
	[[ $args == *'.Plugin.'* ]] || diagnose "plugins not installed: $args"
	[[ $args != *'install flathub -y com.obsproject.Studio ' ]] ||
		diagnose "app included in plugin install: $args"
}

@test 'installed plugins skip without installing anything' {
	PLUGINS_PRESENT=1 run bash -c 'source "$1"; install_obs_plugins' _ "$PLUGINS_SRC"
	[[ $status -eq 0 ]] || diagnose "installed plugins (rc=$status out=$output)"
	[[ -z $(install_args) ]] || diagnose "installed plugins still installed: $(install_args)"
}
