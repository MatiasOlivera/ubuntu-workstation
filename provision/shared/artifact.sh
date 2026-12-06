#!/usr/bin/env bash

# Shared verified-artifact lifecycle: digest lookup, integrity check and
# atomic publication. Capabilities declare the artifact they need; no caller
# reimplements these steps.

checksums_file_digest() {
	local file=$1 asset=$2 line digest found=
	while IFS= read -r line || [[ -n $line ]]; do
		line=${line%$'\r'}
		[[ $line =~ ^([[:xdigit:]]+)[[:space:]]+\*?([^[:space:]]+)$ ]] || continue
		[[ ${BASH_REMATCH[2]} == "$asset" ]] || continue
		[[ -z $found ]] || {
			printf 'error: checksums: multiple digests for %s\n' "$asset" >&2
			return 1
		}
		found=${BASH_REMATCH[1]}
	done <"$file"
	[[ -n $found ]] || {
		printf 'error: checksums: no digest for %s\n' "$asset" >&2
		return 1
	}
	[[ ${#found} -eq 64 || ${#found} -eq 128 ]] || {
		printf 'error: checksums: invalid digest for %s\n' "$asset" >&2
		return 1
	}
	digest=${found,,}
	printf '%s\n' "$digest"
}

verify_artifact_digest() {
	local algorithm=$1 expected=$2 file=$3 tool actual
	case $algorithm in
	sha256) tool=sha256sum ;;
	sha512) tool=sha512sum ;;
	*)
		printf 'error: integrity: unsupported algorithm: %s\n' "$algorithm" >&2
		return 1
		;;
	esac
	command -v "$tool" >/dev/null 2>&1 || {
		printf 'error: integrity: %s is required\n' "$tool" >&2
		return 1
	}
	[[ -f $file && -s $file ]] || {
		printf 'error: integrity: no artifact to verify: %s\n' "$file" >&2
		return 1
	}
	actual="$($tool "$file")" || return 1
	actual=${actual%% *}
	if [[ ${actual,,} != "${expected,,}" ]]; then
		printf 'error: integrity: checksum mismatch for %s\n' "$file" >&2
		return 1
	fi
}

publish_verified_binary() {
	local src=$1 destination=$2 staged parent
	shift 2
	parent=${destination%/*}
	[[ -n $parent && $parent != "$destination" ]] || parent=.
	mkdir -p -- "$parent" || return 1
	staged="$(mktemp "$parent/.verified.XXXXXXXX")" || {
		printf 'error: publish: cannot stage %s\n' "$destination" >&2
		return 1
	}
	if ! cp -- "$src" "$staged" || ! chmod 0755 "$staged"; then
		rm -f -- "$staged"
		printf 'error: publish: cannot stage %s\n' "$destination" >&2
		return 1
	fi
	if ! "$staged" "$@" >/dev/null 2>&1; then
		rm -f -- "$staged"
		printf 'error: publish: staged binary failed to run: %s\n' "$destination" >&2
		return 1
	fi
	if ! mv -f -- "$staged" "$destination"; then
		rm -f -- "$staged"
		printf 'error: publish: cannot install %s\n' "$destination" >&2
		return 1
	fi
}
