#!/usr/bin/env bash
# dependency-declaration-check.sh — text-only check that support packages are
# installed only by their package leaf, never inline in a capability.
# Files are read, never sourced or executed. Fail-closed.

set -u

root=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
provision_root="$root/provision"
status=0

declare -a apt_names=()
while IFS= read -r leaf; do
	name=$(grep -Eo 'apt install -y [^[:space:]]+' "$leaf" | head -n 1 | awk '{ print $NF }')
	[[ -n $name ]] && apt_names+=("$name")
done < <(find "$provision_root/package" -mindepth 2 -maxdepth 2 -name '*.sh' 2>/dev/null | sort)

for tree in application repository task; do
	tree_root="$provision_root/$tree"
	[[ -d $tree_root ]] || continue
	while IFS= read -r file; do
		stem=${file##*/}
		stem=${stem%.sh}
		for name in "${apt_names[@]}"; do
			[[ $stem == "$name" ]] && continue
			pattern=${name//./\\.}
			if grep -Eq "(apt|flatpak|snap)[^#]*[[:space:]]${pattern}([[:space:]]|$)" "$file"; then
				printf '%s: support package installed outside the package tree: %s\n' "$file" "$name" >&2
				status=1
			fi
		done
	done < <(find "$tree_root" -type f -name '*.sh' | sort)
done

exit "$status"
