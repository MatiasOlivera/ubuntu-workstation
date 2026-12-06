#!/usr/bin/env bash
# [Architecture] Uses Template Method
#
# versions.sh — report-only version table for everything install.sh /
# post-install.sh set up.
# Never installs anything, never exits non-zero.
# shellcheck disable=SC2016,SC2088,SC1090,SC1091
# (single-quoted bash -c strings and "~" label are intentional;
#  SC1090/SC1091: dynamic sources below are all repo-local setup scripts)

apps_total=0
apps_present=0
apps_missing=()

chk() {
	local label=$1
	shift
	local out status
	out="$("$@" 2>&1)"
	status=$?
	out="$(printf '%s\n' "$out" | head -n 1)"
	apps_total=$((apps_total + 1))
	if [ "$status" -eq 0 ] && [ -n "$out" ]; then
		apps_present=$((apps_present + 1))
		printf '| %s | %s |\n' "$label" "$out"
	else
		apps_missing+=("$label")
		printf '| %s | MISSING |\n' "$label"
	fi
}

printf '| Package | Version |\n'
printf '|---|---|\n'

# Version checks live in capability scripts and report rows live in
# capability manifests. The source-only gate rejects top-level commands,
# so sourcing a library script has no side effects.
VERIFY_DIR="$(cd "$(dirname "$0")" && pwd)"
PROVISION_DIR="$VERIFY_DIR/../provision"
for script in "$PROVISION_DIR"/application/*/*.sh "$PROVISION_DIR"/task/*/*.sh; do
	[[ -f $script ]] || continue
	source "$script" || true
done

for manifest in "$PROVISION_DIR"/application/*/report.tsv "$PROVISION_DIR"/task/*/report.tsv; do
	[[ -f $manifest ]] || continue
	while IFS=$'\t' read -r kind label checker; do
		[[ $kind == version ]] && chk "$label" "$checker"
	done <"$manifest"
done

if [[ -n ${UW_REPORT_RESULTS:-} ]]; then
	local_missing="$(IFS=,; printf '%s' "${apps_missing[*]}")"
	printf 'apps\t%d\t%d\t0\t0\t%s\n' "$apps_present" "$apps_total" "$local_missing" \
		>> "$UW_REPORT_RESULTS" 2>/dev/null || true
fi

exit 0
