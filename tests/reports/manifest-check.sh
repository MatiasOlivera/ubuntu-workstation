#!/usr/bin/env bash
# manifest-check.sh — text-only validation of capability report manifests.
# Files are read, never sourced or executed. Fail-closed.
# shellcheck disable=SC2016 # single-quoted patterns are literal shell text

set -u

root=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}
provision_root="$root/provision"

status=0
declare -A seen=()

fail() {
	printf '%s\n' "$1" >&2
	status=1
}

for tree in application task; do
	tree_root="$provision_root/$tree"
	[[ -d $tree_root ]] || continue
	while IFS= read -r manifest; do
		cap_dir=${manifest%/*}
		lineno=0
		while IFS=$'\t' read -r kind label checker; do
			lineno=$((lineno + 1))
			if [[ -z $kind || -z $label || -z $checker ]]; then
				fail "$manifest:$lineno: expected kind, label and checker"
				continue
			fi
			if [[ $kind != version && $kind != config ]]; then
				fail "$manifest:$lineno: unknown row kind: $kind"
				continue
			fi
			if [[ ! $checker =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]]; then
				fail "$manifest:$lineno: invalid checker name: $checker"
				continue
			fi

			key="$kind"$'\t'"$label"
			if [[ -n ${seen[$key]:-} ]]; then
				fail "$manifest:$lineno: duplicate label: $kind $label"
			else
				seen[$key]=$manifest
			fi

			declared=0
			for script in "$cap_dir"/*.sh; do
				[[ -f $script ]] || continue
				if grep -Eq "^[[:space:]]*(function[[:space:]]+)?${checker}[[:space:]]*\\(\\)" "$script"; then
					declared=1
					break
				fi
			done
			# Tasks and applications migrated to Go keep their manifest rows without shell checkers.
			cap=$(basename "$cap_dir")
			if ((declared == 0)) && [[ $tree == task ]] &&
				[[ $checker == "${cap//-/_}_guard" ]] &&
				grep -Fq "\"$cap\"" \
					"$root/workstation/internal/capability/task.go"; then
				declared=1
			fi
			if ((declared == 0)) && [[ $tree == application ]] &&
				{ [[ $checker == "${cap//-/_}_version" ]] || [[ $checker == "${cap//-/_}_guard" ]]; } &&
				grep -Fq "\"$cap\"" \
					"$root"/workstation/internal/capability/application*.go; then
				declared=1
			fi
			if ((declared == 0)); then
				fail "$manifest:$lineno: checker not declared in its capability: $checker"
			fi
		done <"$manifest"
	done < <(find "$tree_root" -mindepth 2 -maxdepth 2 -name report.tsv | sort)
done

exit "$status"
