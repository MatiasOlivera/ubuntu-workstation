# Test suite

The tiers are cumulative: each adds isolation and runs only after the one below
it is green. `tests/test.sh` (Facade) runs the full static and functional gate
in Docker; `--vm` runs that gate first, then the Multipass e2e checks. Every
`*.bats` file under `tests/` or `observability/` runs in the container, not on the host.

Development tools are supplied by the root `Dockerfile`, not by the host. Install
the Dev Containers CLI with `npm install -g @devcontainers/cli`, then use the named
commands: `bash scripts/dev.sh config` validates the config, `bash scripts/dev.sh
check` runs the full gate (the same command CI runs), and `bash scripts/dev.sh
compose` runs the isolated fallback. See [CONTRIBUTING.md](../CONTRIBUTING.md).

Host prerequisites for `--vm` e2e: Docker Engine with Compose, Multipass,
`git`, `curl`, `tar` and the Go toolchain pinned in `go.mod`.

## Test strategy

```mermaid
flowchart TD
    Change(["Change to setup or reports"]) --> Scoped["Scoped Docker check: one bats file, bash -n, shellcheck"]
    Scoped -->|before review| Docker["Docker-isolated full gate: test.sh (Facade)"]
    Docker --> VM["Multipass e2e: test.sh --vm"]
    VM --> Keep["--keep: seed VM and leave it running"]
    Keep --> Reuse["--reuse: full re-run on seeded VM"]
    Reuse -->|edit setup scripts| Reuse
    Reuse --> Gate["full --reuse gate before PR"]
```

Scoped checks run in Docker while editing. The full gate runs before the first
local review, and again before a pull request only when review feedback changed code.
`--keep` and `--reuse` are valid only with `--vm`, and the per-worktree VM lock
allows one e2e run per checkout at a time. The test facade runs before any
Multipass VM work, so a failed container check never launches a VM.
