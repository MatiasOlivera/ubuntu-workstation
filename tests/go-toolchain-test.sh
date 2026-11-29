#!/usr/bin/env bash
# go-toolchain-test.sh — assert the local Go toolchain matches the module pin.
set -u

script_dir="${BASH_SOURCE[0]%/*}"
root="$(cd -- "$script_dir/.." && pwd -P)"

pin=""
while IFS= read -r line || [[ -n "$line" ]]; do
	if [[ "$line" == toolchain\ go* ]]; then
		pin="${line#toolchain go}"
		break
	fi
done < "$root/go.mod"

if [[ -z "$pin" ]]; then
	printf 'FAIL: no toolchain pin in go.mod\n' >&2
	exit 1
fi

if ! command -v go >/dev/null 2>&1; then
	printf 'FAIL: Go go%s required; install it from https://go.dev/dl/\n' "$pin" >&2
	exit 1
fi

# GOTOOLCHAIN=local keeps this hermetic: never download a toolchain in a test.
version_output="$(GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go version 2>/dev/null)" || version_output=""
read -r _ _ actual _ <<< "$version_output"

if [[ "$actual" != "go$pin" ]]; then
	printf 'FAIL: Go go%s required, found %s; install it from https://go.dev/dl/\n' "$pin" "${actual:-none}" >&2
	exit 1
fi

printf 'ok: go %s\n' "$actual"
