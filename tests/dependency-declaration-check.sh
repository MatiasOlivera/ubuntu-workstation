#!/usr/bin/env bash
# dependency-declaration-check.sh — text-only check that catalogued support
# packages are never installed inline in a capability.
# Files are read, never sourced or executed. Fail-closed.

set -u

root=${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}
provision_root="$root/provision"
status=0

catalog="$root/workstation/internal/capability/package.go"
[[ -f $catalog ]] || { printf 'missing package catalog: %s\n' "$catalog" >&2; exit 1; }

declare -a apt_names=()
while IFS= read -r name; do
	[[ -n $name ]] && apt_names+=("$name")
done < <(grep -Eo 'apt: *"[^"]+"' "$catalog" | sed -E 's/apt: *"([^"]+)"/\1/' | sort -u)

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
