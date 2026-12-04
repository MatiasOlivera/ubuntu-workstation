#!/usr/bin/env bash
# dependency-check.sh — text-only check of the one-way source direction.
# Files are read, never sourced or executed. Fail-closed.
# shellcheck disable=SC2016 # the dirname expression is literal shell text

set -u

root=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
provision_root="$root/provision"
shared_root="$provision_root/shared"
repo_root="$provision_root/repository"

command -v realpath >/dev/null 2>&1 || {
	printf 'error: realpath is required for the dependency check\n' >&2
	exit 2
}

under() {
	[[ $1 == "$2"/* ]]
}

status=0

for tree in application task repository; do
	tree_root="$provision_root/$tree"
	[[ -d $tree_root ]] || continue
	while IFS= read -r file; do
		own_dir=${file%/*}
		lineno=0
		while IFS= read -r line || [[ -n $line ]]; do
			lineno=$((lineno + 1))
			[[ $line =~ ^[[:space:]]*(source|\.)[[:space:]]+(.+)$ ]] || continue

			target=${BASH_REMATCH[2]}
			target=${target#\"}
			target=${target%\"}
			target=${target#\'}
			target=${target%\'}

			# Relative sources in library scripts use the script's own dir.
			local_dirname='$(dirname "${BASH_SOURCE[0]}")'
			target=${target//"$local_dirname"/"$own_dir"}
			target=${target//'$(dirname "$0")'/"$own_dir"}
			# A remaining variable is a dynamic source, not a capability path.
			[[ $target == *'$'* ]] && continue

			resolved=$(realpath -m -- "$target") || {
				printf '%s:%d: cannot resolve source: %s\n' "$file" "$lineno" "$target" >&2
				status=1
				continue
			}

			if under "$resolved" "$shared_root" ||
				under "$resolved" "$own_dir" ||
				{ [[ $tree == application || $tree == task ]] && under "$resolved" "$repo_root"; } ||
				! under "$resolved" "$provision_root"; then
				continue
			fi

			printf '%s:%d: forbidden source: %s\n' "$file" "$lineno" "$resolved" >&2
			status=1
		done <"$file"
	done < <(find "$tree_root" -type f -name '*.sh' | sort)
done

exit "$status"
