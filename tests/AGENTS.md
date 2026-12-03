# Test suite

Tests cover this repository's Bash setup and release scripts. `tests/test.sh` automatically runs every `*.bats` file under `tests/` with bats.

## Architecture

> [Architecture] Uses Facade

## Conventions

- Keep `*.bats` checks self-contained and deterministic. Stub external commands and network clients; do not depend on live package, release, or download servers. Unexpected external requests should fail.
- Put writable state such as `HOME`, `TMPDIR`, and install prefixes in per-test temporary directories. Tests must not run system-mutating setup scripts on the host.
- Name each case as a short behavior description in its `@test` title; do not add a comment above the case. Put fixture setup in `setup()` and cleanup in `teardown()` — never an `EXIT` trap, which would override bats' own.
- Assert observable behavior, including status, output, files, and external-command calls. Avoid coupling assertions to private helper names.
- `tests/docker/chezmoi-ignore-check.sh` is container-only: it is not auto-discovered by `test.sh`, needs the pinned `chezmoi` from the root `Dockerfile`, and fails loud with a Docker hint when invoked without it.

## Commands

The declared environment is the root `Dockerfile`; run checks through the dev
container or Compose. Run checks only on trusted checkouts: `tests/test.sh`,
`reports/report.sh`, `reports/versions.sh` and `reports/config.sh` source
library scripts. `tests/test.sh` runs its full static and functional gate in
Compose; `--vm` runs that gate before entering the Multipass VM. The e2e path
needs host tooling declared in `tests/README.md`; tests themselves run in
Docker or the VM, not on the host. `bash -n`, shellcheck, the grep-based
contract checks and `reports/gaps.sh` do not execute repo code and are
host-safe on any checkout.
