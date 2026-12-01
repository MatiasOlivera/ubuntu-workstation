# plan.md - `205-remove-implicit-global-dependencies-from-develop`

## Architecture

One environment definition, three consumers.

| Consumer | How it obtains the environment | Change |
| --- | --- | --- |
| Local developer | Dev container configuration at `.devcontainer/devcontainer.json` builds the root `Dockerfile` with the repository root as context; its toolchain is the repository's, not the host's | New configuration; image moved from `tests/Dockerfile` to `Dockerfile` with contents unchanged |
| CI gate | The single `test` job runs the suite through Compose, which builds the same root `Dockerfile` from the checkout on every trigger | Remove the host static job (ad-hoc apt install, `setup-go`, separate Python step); keep build-from-checkout per ADR 0017 |
| Isolated / e2e | Compose and `test-image.yml` point at the relocated `Dockerfile`; `--vm` keeps launching Multipass from the host | Path updates only; no e2e behavior change |

The facade (`tests/test.sh`) becomes the only entry point for every check tier: syntax,
contract, source-only, standalone guards, mandatory shellcheck, Go pin plus Go unit tests,
Python unit tests, and every discovered `*.bats` file. `tests/go-test.sh` calls
`tests/go-toolchain-test.sh` before `go test`, so the declared pin is checked rather than
orphaned. Python runs with `PYTHONDONTWRITEBYTECODE=1` and no network.

A hermetic guard test (`tests/dev-environment.bats`) asserts the wiring as text: one root
image definition, a dev container configuration that builds it, no stale path in live
config/docs, no ad-hoc apt installation in CI, and no silent-skip branch in the facade.
It reads files only and runs no container or network request.

Documentation: host-only e2e prerequisites and the container entry point are declared in
`tests/README.md` and `.agents/skills/run-tests/SKILL.md`; `tests/AGENTS.md` and the
development direction's deferred-work item are updated. Historical `specs/` and
`docs/decisions/` records keep their original wording. `README.md` is not touched.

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
absence of `setup/`/`dotfiles/` edits; relocated-definition scenario → path updates and
the guard test's stale-path check.

## Decisions

- `docs/decisions/0024-development-environment-declaration.md`: one declared container
  environment, facade fail-closed, host e2e prerequisites documented. Supersedes ADR 0020
  only on the developer-machine environment option; its toolchain pin is untouched.

## Risks

- **Dev container CLI absent on this host** (`command -v devcontainer` returned nothing on
  2026-11-30). The config is validated by a text guard test and its Dockerfile is exercised
  by Compose in CI; the local devcontainer path is documented but not run here. This is a
  known limit, not a silent skip.
- **Relocation breaks references.** Guard test plus a grep of live files catch stale
  `tests/Dockerfile` paths; historical records intentionally keep them.
- **CI consolidation changes delivery.** Mitigation: keep Compose building from the
  checkout on every trigger (ADR 0017) and keep the image's isolated, no-network settings
  (ADR 0006/0010); no published image becomes authoritative.
- **New facade tiers change timing and output.** Python and Go pin checks run inside the
  image where both tools already exist; no host install is added.
- **Rollback.** Revert the moved file, configuration, workflow, facade, guard test and doc
  edits together; no published artifact or persistent state is mutated.

## Assumptions

- The image already supplies bats, shellcheck, python3, git, curl, pinned Go and
  checksum-verified chezmoi. Source: `tests/Dockerfile:1-18` and `tests/docker/install-*.sh`
  at `631c152`. Verification: build the relocated image and run the suite in it.
- `build.dockerfile` and `build.context` are relative to `devcontainer.json`, and the
  reference CLI supports `build`, `up` and `exec`. Source: Context7 `/devcontainers/spec`
  and `/devcontainers/cli`, queried 2026-11-30. Verification: guard test on the config,
  then a fresh local `devcontainer up` / `exec` run if the CLI is available.
- The current gate already runs the suite through Compose from the checkout. Source:
  `.github/workflows/test.yml:36-37` and `tests/compose.yml:3-13` at `631c152`.
  Verification: the consolidated job keeps that command unchanged.
- `./tests/test.sh --vm` uses host Multipass and builds the CLI on the host. Source:
  `tests/test.sh:186-248` at `631c152`. Verification: e2e is unchanged and its
  prerequisites are named in the test docs.
- Historical specs and ADRs keep their original path references. Source: `mo-recording-adrs`
  rule 6. Verification: the guard test greps only live config and docs.
