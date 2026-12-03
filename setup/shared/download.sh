#!/usr/bin/env bash

download_with_retry() {
	local output=$1 tmp rc
	shift

	tmp="$(mktemp "${output}.part.XXXXXX")" || {
		printf 'error: download: cannot stage output for %s\n' "$output" >&2
		return 1
	}
	if curl --fail --silent --show-error --location \
		--retry 3 --retry-all-errors "$@" --output "$tmp"; then
		:
	else
		rc=$?
		rm -f -- "$tmp" || {
			printf 'error: download: cannot remove partial output for %s\n' "$output" >&2
			return 1
		}
		return "$rc"
	fi
	if [[ ! -s $tmp ]]; then
		printf 'error: download: empty output for %s\n' "$output" >&2
		rm -f -- "$tmp" || return 1
		return 1
	fi
	if ! mv -f -- "$tmp" "$output"; then
		printf 'error: download: cannot publish output to %s\n' "$output" >&2
		rm -f -- "$tmp" || return 1
		return 1
	fi
}

git_clone_with_retry() {
	local repository=$1 destination=$2 parent tmp checkout attempt=0 max_attempts=4
	shift 2

	if [[ -e $destination || -L $destination ]]; then
		printf 'error: git clone: destination already exists: %s\n' "$destination" >&2
		return 1
	fi
	if [[ $destination == */* ]]; then
		parent=${destination%/*}
		[[ -n $parent ]] || parent=/
	else
		parent=.
	fi
	mkdir -p -- "$parent" || return 1
	tmp="$(mktemp -d "$parent/.clone.XXXXXX")" || {
		printf 'error: git clone: cannot stage checkout for %s\n' "$destination" >&2
		return 1
	}
	checkout="$tmp/checkout"

	while ((attempt < max_attempts)); do
		((attempt += 1))
		if git clone "$@" -- "$repository" "$checkout"; then
			if [[ -e $destination || -L $destination ]]; then
				printf 'error: git clone: destination appeared during clone: %s\n' "$destination" >&2
				rm -rf -- "$tmp" || return 1
				return 1
			fi
			if ! mv -T -- "$checkout" "$destination"; then
				printf 'error: git clone: cannot publish checkout to %s\n' "$destination" >&2
				rm -rf -- "$tmp" || return 1
				return 1
			fi
			rm -rf -- "$tmp" || {
				printf 'error: git clone: cannot remove staging directory %s\n' "$tmp" >&2
				return 1
			}
			return 0
		fi
		rm -rf -- "$checkout" || {
			printf 'error: git clone: cannot clean partial checkout for %s\n' "$destination" >&2
			rm -rf -- "$tmp"
			return 1
		}
		if ((attempt < max_attempts)); then
			sleep 1 || {
				rm -rf -- "$tmp"
				return 1
			}
		fi
	done

	rm -rf -- "$tmp" || {
		printf 'error: git clone: cannot remove staging directory %s\n' "$tmp" >&2
		return 1
	}
	printf 'error: git clone: exhausted retries for %s\n' "$repository" >&2
	return 1
}
