#!/usr/bin/env bash
# Hermetic Go checks: pinned toolchain, no network, no host mutation.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

bash "$ROOT/tests/go-toolchain-test.sh"
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test ./...
