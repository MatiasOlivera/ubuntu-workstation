#!/usr/bin/env bash
# config.sh — read-only conformance report for applied configuration.
# Sources setup libraries for their guard functions only; never applies anything.
# shellcheck disable=SC1090,SC1091,SC2329
# (dynamic sources are repo-local; guard functions are called by name)

CONFIG_DIR="$(cd "$(dirname "$0")" && pwd)"
PROVISION_DIR="$CONFIG_DIR/../provision"
for script in "$PROVISION_DIR"/application/*/*.sh "$PROVISION_DIR"/task/*/*.sh; do
	[[ -f $script ]] || continue
	source "$script" || true
done

config_total=0
config_present=0
config_not_verifiable=0
config_missing=()

chk_config() {
	local label=$1 fn=$2 out state
	config_total=$((config_total + 1))
	out=''
	if declare -F "$fn" >/dev/null 2>&1; then
		out="$("$fn" 2>&1)"
	fi
	out="$(printf '%s\n' "$out" | head -n 1)"
	case $out in
	PRESENT)
		state=PRESENT
		config_present=$((config_present + 1))
		;;
	'NOT VERIFIABLE')
		state='NOT VERIFIABLE'
		config_not_verifiable=$((config_not_verifiable + 1))
		;;
	*)
		state=MISSING
		config_missing+=("$label")
		;;
	esac
	printf '| %s | %s |\n' "$label" "$state"
}

dotfiles_config_guard() {
	command -v chezmoi >/dev/null 2>&1 || {
		printf 'NOT VERIFIABLE\n'
		return 0
	}
	if chezmoi verify --source "$CONFIG_DIR/../dotfiles" >/dev/null 2>&1; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

git_identity_config_guard() {
	command -v git >/dev/null 2>&1 || {
		printf 'NOT VERIFIABLE\n'
		return 0
	}
	if git config --global --get user.name >/dev/null 2>&1 &&
		git config --global --get user.email >/dev/null 2>&1; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

printf '| Config | Status |\n'
printf '|---|---|\n'
chk_config "dotfiles" dotfiles_config_guard
chk_config "git-identity" git_identity_config_guard
for manifest in "$PROVISION_DIR"/application/*/report.tsv "$PROVISION_DIR"/task/*/report.tsv; do
	[[ -f $manifest ]] || continue
	while IFS=$'\t' read -r kind label checker; do
		[[ $kind == config ]] && chk_config "$label" "$checker"
	done <"$manifest"
done

printf '\n| Informational | Status |\n'
printf '|---|---|\n'
printf '| credential-sync | advisory: interactive vault sign-in |\n'
printf '| manual-steps | see provision/manual-steps.md |\n'

if [[ -n ${UW_REPORT_RESULTS:-} ]]; then
	missing="$(IFS=,; printf '%s' "${config_missing[*]}")"
	printf 'config\t%d\t%d\t%d\t2\t%s\n' \
		"$config_present" "$config_total" "$config_not_verifiable" "$missing" \
		>> "$UW_REPORT_RESULTS" 2>/dev/null || true
fi

exit 0
