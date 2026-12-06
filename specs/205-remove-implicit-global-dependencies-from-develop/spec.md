# spec.md - `205-remove-implicit-global-dependencies-from-develop`

## Context

[Issue #205](https://github.com/MatiasOlivera/ubuntu-workstation/issues/205) records that
development checks depend on tools being present on the host rather than declared by the
repository, so their requirements are hidden and results depend on machine state. Today the
apt tool list is duplicated between `.github/workflows/test.yml` and `tests/Dockerfile`,
shellcheck is silently skipped when absent (`tests/test.sh`), Python tests run only in CI,
and the Go pin check is not called by any entry point since the bats migration.

The owner chose a dev container that reuses the repository's test image as the single
declared development environment. The image definition moves from `tests/Dockerfile` to a
root `Dockerfile`; `.devcontainer/devcontainer.json` builds from it with context at the
repository root. Local work and CI enter it through the same named commands, and host-only
e2e prerequisites are declared in contributor documentation. Tool versions remain
where they are already declared (`go.mod`, the image's checksum-guarded build arguments);
this work declares tools and environment boundaries, not versions. Prior decisions
(ADRs 0020, 0022) are context, not binding vetoes.

## User stories

- As the owner, I want a fresh checkout with only the documented host tooling to run every
  documented check without manually installing development tools on the host.
- As a contributor, I want the local and CI checks to use the same declared environment so
  a green result means the same thing everywhere.
- As the owner, I want host-only e2e prerequisites named explicitly so nothing is hidden.
- As a reviewer, I want a missing or wrong declared tool to fail the gate by name rather
  than turn a check into a silent skip.
- As a reviewer, I want documentation and the decision record to agree with how the gate
  actually runs.

## Acceptance criteria (BDD)

```gherkin
Scenario: A fresh checkout runs the documented checks without host dev tools
  Given a fresh checkout and the documented minimum host capability
  When the contributor runs the documented container check
  Then the static, functional, Python and Go checks all run
  And the gate exits successfully only when every check passes
  And no bats, shellcheck, python3 or Go installation on the host is required

Scenario: One declared environment serves local work and CI
  Given the same commit is checked locally and by CI
  When both run the documented checks
  Then both use the same environment definition from the checkout
  And the tools the checks need are declared once in that definition
  And neither run depends on a runner or registry default for those tools

Scenario: A missing or wrong declared tool fails the gate by name
  Given a declared tool is missing or does not match its existing pin
  When the gate runs
  Then the failing check names the tool and the missing or wrong version
  And the gate exits with a failure status
  And no check reports a silent skip

Scenario: Host e2e requirements are visible before a VM run
  Given a contributor preparing a fresh host for e2e verification
  When they read the documented developer workflow
  Then the host-only tools for the VM tier are named with their purpose
  And the static checks are documented as runnable without those host tools

Scenario: Installed workstation state is unchanged
  Given a checkout with no changes under provision/ or dotfiles/
  When the full documented gate runs
  Then no setup script mutates the host during static checks
  And the workstation state and its version report are unchanged

Scenario: The relocated environment definition resolves everywhere
  Given the image definition now lives at the repository root
  When a contributor builds or runs the declared environment from a fresh checkout
  Then the build succeeds with the same toolchain pins
  And every live configuration and document that referenced the old path resolves
```

## Constraints

- [ ] No changes under `provision/`, `dotfiles/`, or to what the workstation installs.
- [ ] No `README.md` modification without explicit authorization.
- [ ] No toolchain version choice or change; existing declarations stay authoritative.
- [ ] Checks stay hermetic and fail closed: no silent skip, no host-mutating setup on the
      static path, no live network in unit tests.
- [ ] One source of truth per environment fact in live config and docs; historical
      `specs/` and `docs/decisions/` records keep their original wording.
- [ ] Python unit tests and the Go pin check run through the single test facade.
- [ ] The relocated image keeps the same apt tools and checksum-guarded pins.
- [ ] The dev container configuration lives at `.devcontainer/devcontainer.json` and builds
      the root `Dockerfile` with the repository root as context.
- [ ] Host-only e2e prerequisites are declared in `tests/README.md` and
      `.agents/skills/run-tests/SKILL.md` only.
- [ ] Out of scope: release tooling manifests (`scripts/git-cliff.sh` already declares its
      own tool), new language runtime versions, and changes to delivery infrastructure
      beyond removing the duplicated tool installation.

## Assumptions

- The test image already supplies bats, shellcheck, python3, git, curl, pinned Go and
  checksum-verified chezmoi. Source: `tests/Dockerfile:1-18` and
  `tests/docker/install-*.sh` at `631c152`. Verification: build the image from the new
  path and run the suite in it.
- The dev container specification supports `build.dockerfile` / `build.context`, and the
  reference CLI supports `build`, `up` and `exec` against that configuration. Source:
  Context7 `/devcontainers/spec` and `/devcontainers/cli`, queried 2026-11-30.
  Verification: the documented local and CI commands succeed on a fresh checkout.
- `./tests/test.sh --vm` launches Multipass from the host and builds the CLI on the host.
  Source: `tests/test.sh:186-248` at `631c152`. Verification: the e2e tier is unchanged
  and its prerequisites are documented.
- Historical specs and ADRs reference `tests/Dockerfile`; they are records, not live
  configuration. Source: `mo-recording-adrs` rule 6 and repo convention. Verification:
  a grep of live config and docs shows no stale path.

