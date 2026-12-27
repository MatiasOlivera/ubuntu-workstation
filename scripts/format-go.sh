#!/usr/bin/env bash
# Format Go sources with the module's local toolchain.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
exec gofmt -w "$ROOT/workstation"
