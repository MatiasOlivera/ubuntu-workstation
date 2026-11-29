# Go development toolchain pin

- Status: accepted
- Deciders: Matias Olivera
- Date: 2026-11-29

## Context and Problem Statement

Go is the chosen language for new repository tooling, but nothing in the
repository records which Go toolchain is meant. Developer machines, CI and the
isolated test image must agree on a version for a Go check to mean the same
thing everywhere. The workstation definition must not acquire a Go dependency:
the toolchain belongs to development, not installation.

## Decision Drivers

- One source of truth per environment fact (constitution).
- A downloaded toolchain artifact has its integrity checked before use
  (constitution, preferred).
- A check must fail when its toolchain is missing or wrong, never skip.
- Local checks stay hermetic and need no new tool manager or installer.
- The scheduled cache-free image rebuild remains the authority for upstream
  health (ADR 0010, ADR 0017).

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| One authoritative version declaration consumed by developer machines, CI and the test image | Won: one fact, no sync guard, all environments agree | Image build reads the declaration from the checkout |
| Mirror the version in the image definition and guard equality with a test | Lost: two records to keep in sync and a test whose only job is detecting drift | Extra guard test |
| Separate version file consumed by CI and the image, mirrored in the module declaration | Lost: three places to sync, no reduction in the declaration count | Extra file and guards |
| Dev container or version manager for developer machines | Lost: adds a dependency and a second install path without a demonstrated need | New tool, configuration and onboarding surface |

## Decision Outcome

Chosen option: **one authoritative version declaration consumed by every
environment**, because it is the only option where the version is recorded
once and every check derives it from the same fact.

- The module declaration owns the exact toolchain version; CI and the isolated
  image derive it from that declaration rather than repeating it.
- The image verifies the downloaded toolchain artifact against a recorded
  digest before installing it; changing the version alone fails the build, so
  a bump is deliberate and the nightly cache-free rebuild exercises it.
- A discovered local check compares the installed toolchain with the recorded
  version and fails closed when Go is missing or different. It makes no network
  request.
- Developer machines obtain the toolchain from the published Go distribution
  as documented; no install script, dev container or version manager is added.
- No Go toolchain is added to the workstation install; the boundary in the
  development direction stays intact.

### Positive Consequences

- A single edit changes the version everywhere.
- A wrong or missing toolchain is reported by the local gate before a push.
- CI and the isolated check use what the checkout declares, not a runner or
  registry default.
- The nightly cache-free rebuild remains the independent health signal.

### Negative Consequences

- Developers must install the exact version themselves; there is no managed
  installer, so local setup is a documented step.
- A version bump requires updating the artifact digest as well; forgetting it
  breaks the image build by design.
- The local gate now requires Go on developer machines, so a machine without
  it cannot run the full suite.
