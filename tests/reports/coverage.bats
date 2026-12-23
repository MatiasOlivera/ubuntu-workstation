#!/usr/bin/env bats
# coverage.bats — keep the report aligned with the defined state in setup.
# Text-only checks: no setup script is sourced or executed.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

steps() {
	grep -hoE '(appInstall|appApply|repoRegister|taskApply)\(c, "[a-z0-9-]+"\)' \
		"$ROOT/workstation/internal/phase/phase.go" |
		sed -E \
			-e 's/appInstall\(c, "([^"]+)"\)/install_\1/' \
			-e 's/appApply\(c, "([^"]+)"\)/apply_\1/' \
			-e 's/repoRegister\(c, "([^"]+)"\)/register_\1/' \
			-e 's/taskApply\(c, "([^"]+)"\)/apply_\1/' |
		tr '-' '_' | sort -u
}

go_task() {
	grep -Fq "\"$1\"" "$ROOT/workstation/internal/capability/task.go"
}

go_app() {
	grep -Fq "\"$1\"" "$ROOT"/workstation/internal/capability/application*.go
}

@test 'every installed application has a version check in the report' {
	local step name
	while IFS= read -r step; do
		[[ $step == install_* ]] || continue
		[[ $step == *_repository ]] && continue
		name=${step#install_}
		if ! go_app "${name//_/-}" &&
			! grep -RqE "^${name}_version\(\)" "$ROOT/provision" --include='*.sh'; then
			printf 'no version function for %s\n' "$step" >&2
			exit 1
		fi
		if ! grep -RqE "^version[[:space:]]+[^[:space:]]+[[:space:]]+${name}_version$" \
			"$ROOT/provision/application" "$ROOT/provision/task" --include='report.tsv'; then
			printf 'no report row for %s\n' "$step" >&2
			exit 1
		fi
	done < <(steps)
}

@test 'every version function declared in setup is reported' {
	local fn name
	while IFS= read -r fn; do
		name=${fn%()}
		if ! grep -RqE "^version[[:space:]]+[^[:space:]]+[[:space:]]+${name}$" \
			"$ROOT/provision/application" "$ROOT/provision/task" --include='report.tsv'; then
			printf 'unreported version function: %s\n' "$name" >&2
			exit 1
		fi
	done < <(grep -rhoE '^[a-z0-9_]+_version\(\)' "$ROOT/provision/application" "$ROOT/provision/task" --include='*.sh' | sort -u)
}

@test 'every automated task step has a status check in the report' {
	local step name
	while IFS= read -r step; do
		[[ $step == apply_* ]] || continue
		name=${step#apply_}
		if ! go_task "${name//_/-}" && ! go_app "${name//_/-}" &&
			! grep -RqE "^${name}_guard\(\)" "$ROOT/provision" --include='*.sh'; then
			printf 'no status function for %s\n' "$step" >&2
			exit 1
		fi
		if ! grep -RqE "^config[[:space:]]+[^[:space:]]+[[:space:]]+${name}_guard$" \
			"$ROOT/provision/application" "$ROOT/provision/task" --include='report.tsv'; then
			printf 'no report row for %s\n' "$step" >&2
			exit 1
		fi
	done < <(steps)
}

@test 'config scripts are colocated with application capabilities' {
	local script
	while IFS= read -r script; do
		[[ $script == application/*/*config*.sh ]] || {
			printf 'config script outside application capability: %s\n' "$script" >&2
			exit 1
		}
	done < <(find "$ROOT/provision" -type f -name '*config*.sh' \
		-not -path "$ROOT/provision/package/*" -printf '%P\n' | sort)
}

@test 'product bats tests are colocated with capabilities' {
	local test
	while IFS= read -r test; do
		[[ $test == development/version-paths.bats ]] && continue
		printf 'old capability test location: %s\n' "$test" >&2
		exit 1
	done < <(find "$ROOT/tests/setup" -type f -name '*.bats' \
		\( -path '*/desktop-apps/*' -o -path '*/development/*' -o -path '*/essentials/*' -o -path '*/security/*' \) \
		-printf '%P\n' | sort)
}

@test 'metadata parser tests are colocated with capabilities' {
	local test
	while IFS= read -r test; do
		case $test in
			*metadata.py|*release.py) ;;
			*) continue ;;
		esac
		printf 'parser test outside capability: %s\n' "$test" >&2
		exit 1
	done < <(find "$ROOT/tests/python" -type f -name 'test_*.py' -printf '%P\n' 2>/dev/null | sort)
}

@test 'version report rows are owned by capability manifests' {
	local manifest_count
	manifest_count=$(find "$ROOT/provision/application" "$ROOT/provision/task" -name report.tsv -type f 2>/dev/null | grep -c . || true)
	[[ $manifest_count -gt 0 ]] || {
		printf 'no capability report manifests found\n' >&2
		exit 1
	}
}
