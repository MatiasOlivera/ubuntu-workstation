#!/usr/bin/env bash
# Hermetic Go checks: pinned toolchain, no network, no host mutation.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test ./...
