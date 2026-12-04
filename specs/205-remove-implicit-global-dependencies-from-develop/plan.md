# plan.md - `205-remove-implicit-global-dependencies-from-develop`

## Architecture

One environment definition, three consumers.

| Consumer | How it obtains the environment | Change |
| --- | --- | --- |
| Local developer | Named commands in `scripts/dev.sh` enter the dev container defined by `.devcontainer/devcontainer.json`, which builds the root `Dockerfile` with the repository root as context | New configuration and wrapper; image moved from `tests/Dockerfile` to `Dockerfile` with contents unchanged |
| CI gate | The single `test` job installs the Dev Containers CLI and calls the same named command as contributors; the container builds from the checkout on every trigger | Remove the host static job (ad-hoc apt install, `setup-go`, separate Python step); keep build-from-checkout per ADR 0017 |
| Isolated / e2e | Compose remains the fallback; `test-image.yml` points at the relocated `Dockerfile`; `--vm` keeps launching Multipass from the host | Path updates only; no e2e behavior change |

The facade (`tests/test.sh`) becomes the only entry point for every check tier: syntax,
contract, source-only, standalone guards, mandatory shellcheck, Go pin plus Go unit tests,
Python unit tests, and every discovered `*.bats` file. `tests/go-test.sh` calls
`tests/go-toolchain-test.sh` before `go test`, so the declared pin is checked rather than
orphaned. Python runs with `PYTHONDONTWRITEBYTECODE=1` and no network.

Hermetic guard tests assert the wiring as text: `tests/dev-environment.bats` covers one
root image definition, the dev container build, no stale path in live config/docs, no
ad-hoc apt installation in CI, and no silent-skip branch in the facade;
`tests/dev-commands.bats` stubs the container clients to pin the named commands;
`tests/isolation.bats` checks that the dev container has the same capability, privilege,
network and cache constraints as the isolated path. They read files only.

Documentation: prerequisites and named commands are declared in `CONTRIBUTING.md` and
linked from `README.md` with the owner's authorization; `tests/README.md` and the
`run-tests` skill use the same commands, and `tests/AGENTS.md` and the development
direction's deferred-work item are updated. Historical `specs/` and `docs/decisions/`
records keep their original wording.

## Data models

- `.devcontainer/devcontainer.json`: declarative build configuration; no state, no
  versions. `build.dockerfile` points at the root `Dockerfile` and `build.context` at the
  repository root, both relative to the configuration file.
- `Dockerfile`: the former `tests/Dockerfile`, unchanged in behavior. It keeps the apt
  tool list, the `ARG` pins and digests, and the `COPY` paths (the context stays the
  repository root).
- No persisted runtime state, migration, or new version fact.

## API contracts

None external. The observable contract is the facade's exit status and named output: every
declared tool is checked, a missing or wrong tool fails by name, and no tier reports a
silent skip. Acceptance scenarios map as follows: fresh-checkout and single-environment
scenarios → CI job and dev container wiring plus the guard test; missing-tool scenario →
fail-closed facade changes; host-requirements and unchanged-state scenarios → docs and the
absence of `provision/`/`dotfiles/` edits; relocated-definition scenario → path updates and
the guard test's stale-path check.

## Decisions

- `docs/decisions/0024-development-environment-declaration.md`: one declared container
  environment, facade fail-closed, host e2e prerequisites documented. Supersedes ADR 0020
  only on the developer-machine environment option; its toolchain pin is untouched.

## Risks

- **Contributor needs a Dev Containers CLI.** It was absent on this host on 2026-11-30 and
  installed at v0.91.0 before verification; `read-configuration` and the named check both
  pass. CI installs the same CLI; the Compose fallback remains for untrusted checkouts.
- **Relocation breaks references.** Guard test plus a grep of live files catch stale
  `tests/Dockerfile` paths; historical records intentionally keep them.
- **CI consolidation changes delivery.** Mitigation: keep build-from-checkout on every
  trigger (ADR 0017) and declare the same capability, privilege and network limits in the
  dev container as in Compose (ADR 0006/0010); the published image is cache only.
- **New facade tiers change timing and output.** Python and Go pin checks run inside the
  image where both tools already exist; no host install is added.
- **Rollback.** Revert the moved file, configuration, workflow, facade, guard test and doc
  edits together; no published artifact or persistent state is mutated.

## Assumptions

- The image already supplies bats, shellcheck, python3, git, curl, pinned Go and
  checksum-verified chezmoi. Source: `tests/Dockerfile:1-18` and `tests/docker/install-*.sh`
  at `631c152`. Verification: build the relocated image and run the suite in it.
- `build.dockerfile` and `build.context` are relative to `devcontainer.json`, and the
  reference CLI supports `build`, `up`, `exec` and `build.cacheFrom`. Source: Context7
  `/devcontainers/spec` and `/devcontainers/cli`, queried 2026-12-01. Verification: named
  commands pass against the installed CLI v0.91.0, including a full gate run.
- The gate originally ran the suite through Compose from the checkout. Source:
  `.github/workflows/test.yml:36-37` and `tests/compose.yml:3-13` at `631c152`.
  Verification: the consolidated job now calls the same named command as local work,
  and Compose remains available as the fallback.
- `./tests/test.sh --vm` uses host Multipass and builds the CLI on the host. Source:
  `tests/test.sh:186-248` at `631c152`. Verification: e2e is unchanged and its
  prerequisites are named in the test docs.
- Historical specs and ADRs keep their original path references. Source: `mo-recording-adrs`
  rule 6. Verification: the guard test greps only live config and docs.
