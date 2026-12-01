# Test suite

The tiers are cumulative: each adds isolation and runs only after the one below
it is green. `tests/test.sh` (Facade) is the single entry point for the static
and e2e tiers, and it also discovers every `*.bats` file under `tests/`.

Development tools are supplied by the root `Dockerfile`, not by the host. Install
the Dev Containers CLI with `npm install -g @devcontainers/cli`, then use the named
commands: `bash scripts/dev.sh config` validates the config, `bash scripts/dev.sh
check` runs the full gate (the same command CI runs), and `bash scripts/dev.sh
compose` runs the isolated fallback. See [CONTRIBUTING.md](../CONTRIBUTING.md).

Host prerequisites for `--vm` e2e only: Multipass, `git`, `curl`, `tar` and the
Go toolchain pinned in `go.mod`. Static checks need none of these on the host.

## Test strategy

```mermaid
flowchart TD
    Change(["Change to setup or reports"]) --> Scoped["Scoped check: one bats file, bash -n, shellcheck"]
    Scoped -->|before review| Static["Static host checks: test.sh (Facade)"]
    Static --> Docker["Docker-isolated static: compose run"]
    Docker --> VM["Multipass e2e: test.sh --vm"]
    VM --> Keep["--keep: seed VM and leave it running"]
    Keep --> Reuse["--reuse: full re-run on seeded VM"]
    Reuse -->|edit setup scripts| Reuse
    Reuse --> Gate["full --reuse gate before PR"]
```

Scoped checks run while editing. The full gate runs before the first local
review, and again before a pull request only when review feedback changed code.
`--keep` and `--reuse` are valid only with `--vm`, and the per-worktree VM lock
allows one e2e run per checkout at a time. The host static tier sources library
scripts, so use the Docker-isolated tier for an untrusted checkout.
