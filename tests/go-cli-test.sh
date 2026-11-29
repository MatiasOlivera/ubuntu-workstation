#!/usr/bin/env bash
# go-cli-test.sh — run the Go CLI tests with the pinned, offline toolchain.
set -u

script_dir="${BASH_SOURCE[0]%/*}"
root="$(cd -- "$script_dir/.." && pwd -P)"
cd "$root" || exit 1

if GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test ./...; then
	printf 'ok: go tests\n'
else
	printf 'FAIL: go tests\n' >&2
	exit 1
fi
