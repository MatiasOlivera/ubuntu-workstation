# CLI binary delivery and verification

- Status: accepted
- Deciders: Matias Olivera
- Date: 2026-12-02

## Context and Problem Statement

The command surface added for the setup phases is Go source only, so a fresh
machine cannot use it without a development toolchain. Earlier decisions
delivered the interface first and left binary packaging and verified delivery to
a tracked follow-up. That follow-up must now answer how the binary is produced
and trusted on a fresh install, without adding Go to the workstation or changing
what the setup phases do.

## Decision Drivers

- One verified command per phase must work from a fresh clone.
- The installed workstation must gain no development toolchain.
- Bytes must be checked against recorded integrity material before they run.
- The published artifact should come from the same pinned toolchain the gate
  tests, so release output matches verified output.
- Verification must stay hermetic in checks and require no new tool on the
  target machine.
- Distribution must stay reviewable: no unreviewable artifact in the source of
  truth and no undeclared second version fact.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Prebuilt binary committed to the repository | Lost: unreviewable binary diff and no independent integrity record | Artifact rot in every commit |
| Require a Go toolchain on the fresh machine | Lost: crosses the development-toolchain boundary | New target dependency and a second install path |
| Published binary with maintainer-generated integrity material, built in the declared environment and installed by a one-time bootstrap | Won: verified one-command-per-phase use without Go on the target | Release path depends on the declared build environment; first use needs network |
| Self-verifying command wrapper | Lost: download and verification sit inside the normal command path, mixing two concerns | More logic in the trust path and a cached-binary state to manage |
| Version pinned in the repository | Lost: a second version fact to keep in sync, while integrity material already travels with the release | Extra release automation and drift guard |
| Rely only on platform-computed asset digests | Lost: a fresh machine has no platform CLI, and parsing the response needs a general-purpose language | New target prerequisite |

## Decision Outcome

Chosen option: **a published binary with maintainer-generated integrity
material, built in the declared environment and installed by a one-time
bootstrap**, because it gives the owner a verified command without moving
development tooling onto the target.

- The release produces one binary for the platform the repository already
  targets and publishes its digest as separate integrity material generated from
  those exact bytes.
- The binary is built with the toolchain the gate pins, so a released artifact
  is traceable to the same environment that tested the source.
- A one-time, rerun-safe bootstrap fetches the latest published release, checks
  the bytes against that material, and only then installs the command. Phase
  invocation stays separate from download and verification.
- The setup phases and the installed workstation's tool set are unchanged.

This supersedes `0021-cli-command-surface-and-delivery` and
`0023-cli-command-surface` on the point that binary packaging and verified
delivery are deferred; those records remain intact as history.

### Positive Consequences

- A fresh clone reaches both setup phases through one verified command each.
- Nothing unverified is executed during bootstrap, and failures are visible.
- Integrity material is published by the same maintainer as the binary, rather
  than self-recorded in source.
- The release artifact has a clear provenance from the pinned toolchain.

### Negative Consequences

- The release path depends on the declared build environment; a change to it
  becomes a release concern as well as a test concern.
- Only the currently declared platform is published; other architectures need
  a later decision and additional assets.
- Bootstrap needs network access on first use, though phase commands do not.
- Binary and integrity material come from the same release channel, so a
  compromise of that channel remains the residual risk recorded in ADR 0007.
