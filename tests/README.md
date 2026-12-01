# Test suite

The tiers are cumulative: each adds isolation and runs only after the one below
it is green. `tests/test.sh` (Facade) is the single entry point for the static
and e2e tiers, and it also discovers every `*.bats` file under `tests/`.

Development tools are supplied by the root `Dockerfile`, not by the host. Use
the Dev Containers CLI (`npm install -g @devcontainers/cli`) with `devcontainer up
--workspace-folder .` and `devcontainer exec --workspace-folder . ./tests/test.sh`;
`devcontainer read-configuration --workspace-folder .` validates the config. A
machine with Docker can run the same suite with
`docker compose -f tests/compose.yml run --rm test`.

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
