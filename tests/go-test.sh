#!/usr/bin/env bash
# Hermetic Go checks: pinned toolchain, no network, no host mutation.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

bash "$ROOT/tests/go-toolchain-test.sh"

export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
unformatted="$(gofmt -l .)"
if [ -n "$unformatted" ]; then
	printf 'FAIL: gofmt -l reported unformatted files:\n%s\n' "$unformatted" >&2
	exit 1
fi
golangci-lint run ./workstation/...
go vet ./...
go test ./...
go test -race ./...
