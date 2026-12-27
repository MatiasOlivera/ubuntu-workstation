#!/usr/bin/env bats
# coverage.bats — keep the report aligned with the defined state in setup.
# Text-only checks: no setup script is sourced or executed.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
MANIFEST_ROOT="$ROOT/workstation/internal/manifest/data"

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
		go_app "${name//_/-}" || {
			printf 'no Go application for %s\n' "$step" >&2
			exit 1
		}
		if ! grep -RqE "^version[[:space:]]+[^[:space:]]+[[:space:]]+${name}_version$" \
			"$MANIFEST_ROOT/application" "$MANIFEST_ROOT/task" --include='report.tsv'; then
			printf 'no report row for %s\n' "$step" >&2
			exit 1
		fi
	done < <(steps)
}

@test 'every automated task step has a status check in the report' {
	local step name
	while IFS= read -r step; do
		[[ $step == apply_* ]] || continue
		name=${step#apply_}
		if ! go_task "${name//_/-}" && ! go_app "${name//_/-}"; then
			printf 'no status function for %s\n' "$step" >&2
			exit 1
		fi
		if ! grep -RqE "^config[[:space:]]+[^[:space:]]+[[:space:]]+${name}_guard$" \
			"$MANIFEST_ROOT/application" "$MANIFEST_ROOT/task" --include='report.tsv'; then
			printf 'no report row for %s\n' "$step" >&2
			exit 1
		fi
	done < <(steps)
}

@test 'version report rows are owned by capability manifests' {
	local manifest_count
	manifest_count=$(find "$MANIFEST_ROOT/application" "$MANIFEST_ROOT/task" -name report.tsv -type f 2>/dev/null | grep -c . || true)
	[[ $manifest_count -gt 0 ]] || {
		printf 'no capability report manifests found\n' >&2
		exit 1
	}
}
