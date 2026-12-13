#!/usr/bin/env bats
# config.bats — hermetic tests for the read-only configuration report via `uw report`.
# External commands are stubbed; never applies configuration.

bats_require_minimum_version 1.5.0

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

setup_file() {
	(cd "$ROOT/workstation" && GOPROXY=off GOSUMDB=off go build -buildvcs=false -o "$BATS_FILE_TMPDIR/uw" ./cmd/uw)
	ln -s "$ROOT/provision" "$BATS_FILE_TMPDIR/provision"
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/sysbin"
	for b in bash cat dirname grep head tail wc; do
		ln -s "$(command -v "$b")" "$T/sysbin/$b"
	done

	stub() {
		local name=$1 body=$2
		printf '#!/usr/bin/env bash\n%s\n' "$body" > "$T/bin/$name"
		chmod +x "$T/bin/$name"
	}

	stub git 'echo Matias'
	stub chezmoi 'echo "$*" >> "$CHEZMOI_CALLS"; exit "${CHEZMOI_RC:-0}"'
	stub getent 'echo "ubuntu:x:1000:1000::/home/ubuntu:/usr/bin/zsh"'
	stub fnm '[ "${1:-}" = default ] && echo v24.1.0'
	stub gnome-extensions 'echo deja-window@mcast.gnomext.com'
	stub id 'echo "ubuntu input sudo"'
	stub systemctl 'echo "${SYSTEMCTL_VALUE:-enabled}"'

	mkdir -p "$T/home"
	CHEZMOI_CALLS="$T/chezmoi-calls"
	: > "$CHEZMOI_CALLS"
}

teardown() {
	rm -rf "$T"
}

run_config() {
	CHEZMOI_CALLS="$CHEZMOI_CALLS" CHEZMOI_RC="${CHEZMOI_RC:-0}" \
		GSETTINGS_VALUE="${GSETTINGS_VALUE:-}" \
		SYSTEMCTL_VALUE="${SYSTEMCTL_VALUE:-}" \
		run --separate-stderr env PATH="$T/bin:$T/sysbin" HOME="$T/home" \
		XDG_RUNTIME_DIR="$T/runtime" "$BATS_FILE_TMPDIR/uw" report
	printf '%s\n' "$output" > "$T/full"
	awk '/^\| Config \|/{p=1} /^\| Area \|/{p=0} p' "$T/full" > "$T/out"
}

row() {
	grep -Fxq "| $1 | $2 |" "$T/out"
}

@test 'a matching configuration value is reported PRESENT' {
	stub gsettings 'echo "$GSETTINGS_VALUE"'
	GSETTINGS_VALUE="'ghostty'"
	run_config
	[[ $status -eq 0 ]] || exit 1
	row ghostty-default PRESENT
}

@test 'a changed configuration value is reported MISSING' {
	stub gsettings 'echo "$GSETTINGS_VALUE"'
	GSETTINGS_VALUE="'gnome-terminal'"
	run_config
	[[ $status -eq 0 ]] || exit 1
	row ghostty-default MISSING
}

@test 'a configuration with no prerequisite command is NOT VERIFIABLE' {
	run_config
	[[ $status -eq 0 ]] || exit 1
	row ghostty-default 'NOT VERIFIABLE'
}

@test 'the enabled GNOME extension is read from settings' {
	stub gsettings 'echo "$GSETTINGS_VALUE"'
	GSETTINGS_VALUE="['deja-window@mcast.gnomext.com']"
	run_config
	[[ $status -eq 0 ]] || exit 1
	row deja-vu-enabled PRESENT
}

@test 'the enabled ydotool unit is reported PRESENT' {
	run_config
	[[ $status -eq 0 ]] || exit 1
	row ydotool PRESENT
}

@test 'a disabled ydotool unit is reported MISSING' {
	SYSTEMCTL_VALUE=disabled
	run_config
	[[ $status -eq 0 ]] || exit 1
	row ydotool MISSING
}

@test 'dotfile verification never applies changes' {
	CHEZMOI_RC=1
	run_config
	[[ $status -eq 0 ]] || exit 1
	row dotfiles MISSING
	! grep -q 'apply' "$CHEZMOI_CALLS"
}

@test 'manual and advisory items are listed but not scored' {
	run_config
	[[ $status -eq 0 ]] || exit 1
	grep -q 'credential-sync' "$T/out"
	grep -q 'manual-steps' "$T/out"
	grep -Eq '^\| Configuration \| [0-9]+ \| [0-9]+ \| [0-9]+ \| [0-9]+ \|$' "$T/full"
}

@test 'the report works with no results file and still exits zero' {
	run --separate-stderr env PATH="$T/bin:$T/sysbin" "$BATS_FILE_TMPDIR/uw" report
	[[ $status -eq 0 ]]
	grep -q '^| dotfiles |' <<< "$output"
}
