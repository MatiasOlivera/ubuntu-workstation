# Development environment declaration

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-11-30

## Context and Problem Statement

Development checks depend on tools being present on the host, so their requirements are
hidden and a result can depend on machine state rather than on the checkout. The same
tool list is recorded in more than one place, and some checks degrade to skips when a
tool is absent. A fresh environment must be able to run every documented check from
declarations in the repository, without changing what the workstation installs or
re-deciding tool versions.

Earlier records were made under different questions and are context here, not vetoes.
This record supersedes `0020-go-development-toolchain-pin` on the developer-machine
environment option only: the single authoritative version declaration from that record
still stands.

## Decision Drivers

- A fresh checkout must run the documented checks from declared dependencies alone.
- The environment used locally and in CI must be the same, so a green result means the
  same thing in both places.
- One source of truth per environment fact; no duplicated or drifting declarations.
- A missing or wrong tool must fail its check by name, never skip silently.
- No change to install-time behavior or to the installed workstation.
- No new version choices; existing authoritative declarations keep their role.
- Contributor and CI cost must be weighed against the fit and integrity drivers above.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Declared container environment built from the repository's existing test image | Won: one environment definition supplies every static, functional and scripted check locally and in CI, reusing the already-verified toolchain pins | Contributors need a container client; host-only e2e tooling stays a documented prerequisite |
| Shared package manifest consumed by CI and the image | Lost: still requires a host install step, so host checks remain dependent on machine state | Lowest change surface |
| Version-manager manifest with CI action | Lost: cache restoration is trusted without lock verification, and a second version record is easy to create | New bootstrap tool, manifest and lockfile |
| Container plus package manifest | Lost: declares the same tools twice for no added capability | Largest declaration surface |
| Keep implicit host tools | Lost: fails fresh-checkout sufficiency and fail-closed requirements | None |

## Decision Outcome

Chosen option: **declared container environment**, because it removes the dependence on
host-installed development tools instead of merely documenting them, and keeps one
verified environment definition as the authority for local work and CI.

- The container definition is the single declaration of development tools; CI uses it as
  the gate rather than provisioning a separate host toolchain.
- The test facade becomes the single entry point for all check tiers, including the
  scripted unit checks, and fails closed when a declared tool is missing or wrong.
- Host-only e2e tooling remains outside the declared environment and is named explicitly
  in the developer-facing test documentation.
- Install-time definitions and tool versions are untouched; the existing authoritative
  version declarations continue to be consumed by the environment build.

### Positive Consequences

- A fresh checkout runs the same checks as CI without host tool installation.
- Tool declarations have one owner and cannot drift between CI and local work.
- Missing or mismatched tools produce named failures instead of silent skips.
- The already-verified toolchain pins remain the only version facts.

### Negative Consequences

- Contributors need a container-capable client or CLI as an entry point.
- The host static job is consolidated, so fast host-only feedback is no longer a
  separate CI signal.
- e2e still needs host tooling that the declared environment cannot supply; it is
  documented rather than removed.
