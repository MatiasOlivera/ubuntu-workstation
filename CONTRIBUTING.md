# Contributing

Development checks run in one declared container environment, so a fresh checkout
does not depend on tools installed on the workstation host. The root `Dockerfile`
and `.devcontainer/devcontainer.json` define that environment; ADR 0024 records why.
Installing the workstation itself is unrelated — see [README.md](README.md).

## Prerequisites

- Docker Engine.
- Dev Containers CLI: `npm install -g @devcontainers/cli`.
- For `e2e` only: Docker Compose, Multipass, `git`, `curl`, `tar`, and the Go
  toolchain declared in `go.mod`. The static and functional gate runs in Docker;
  the fresh-install checks run in Multipass.

## Commands

| Command | Purpose |
| --- | --- |
| `bash scripts/dev.sh config` | Validate the dev container configuration. |
| `bash scripts/dev.sh check` | Run the full gate in the declared container; this is what CI runs. |
| `bash scripts/dev.sh compose` | Run the isolated Compose fallback, e.g. for an untrusted checkout. |
| `bash scripts/dev.sh e2e [--reuse \| --keep]` | Run the Docker gate followed by Multipass e2e; flags require e2e. |
| `bash scripts/format-go.sh` | Format Go sources under `workstation/`. |

The gate includes syntax, contract and source-only checks, mandatory shellcheck,
the pinned Go check, golangci-lint, unit tests, Python unit tests, and every
functional test.

## Where declarations live

- Check tiers and scoped commands: [tests/README.md](tests/README.md).
- Go toolchain pin: `go.mod`; environment choice: ADR 0020 and ADR 0024.
- Install-time behavior: `provision/`, `dotfiles/` and their own policies; it is not
  changed by development tooling work.
