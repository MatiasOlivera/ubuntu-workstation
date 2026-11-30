#!/usr/bin/env bash
# summary.sh — read-only aggregate of the conformance reports.
# Reads the result lines only; never re-runs a check or invokes a tool.
# shellcheck disable=SC2317 # the result file path may be absent

result_file=${1:-${UW_REPORT_RESULTS:-}}

printf '| Area | Defined | Present | Missing | Not verifiable |\n'
printf '|---|---|---|---|---|\n'

if [[ -z $result_file || ! -r $result_file ]]; then
	printf 'Defined state: NOT REPORTED\n'
	exit 0
fi

areas=()
defined_sum=0
present_sum=0
not_verifiable_sum=0
informational_sum=0
missing=()
count=0

while IFS=$'\t' read -r area present total not_verifiable informational labels; do
	[[ $area == apps || $area == config ]] || continue
	[[ $present =~ ^[0-9]+$ && $total =~ ^[0-9]+$ ]] || continue
	[[ $not_verifiable =~ ^[0-9]+$ && $informational =~ ^[0-9]+$ ]] || continue
	count=$((count + 1))
	defined_sum=$((defined_sum + total))
	present_sum=$((present_sum + present))
	not_verifiable_sum=$((not_verifiable_sum + not_verifiable))
	informational_sum=$((informational_sum + informational))
	missing_count=$((total - present))
	((missing_count < 0)) && missing_count=0
	case $area in
	apps) label='Apps and tools' ;;
	config) label='Configuration' ;;
	esac
	printf '| %s | %d | %d | %d | %d |\n' \
		"$label" "$total" "$present" "$missing_count" "$not_verifiable"
	if [[ -n ${labels:-} ]]; then
		IFS=, read -ra parts <<< "$labels"
		missing+=("${parts[@]}")
	fi
done < "$result_file"

if ((count == 0)); then
	printf 'Defined state: NOT REPORTED\n'
	exit 0
fi

if ((${#missing[@]} == 0)); then
	printf 'Defined state: PRESENT (%d/%d automated checks; %d not verifiable; %d informational)\n' \
		"$present_sum" "$defined_sum" "$not_verifiable_sum" "$informational_sum"
else
	joined=''
	for item in "${missing[@]}"; do
		joined+="${joined:+, }$item"
	done
	printf 'Defined state: INCOMPLETE: %s\n' "$joined"
fi

exit 0
