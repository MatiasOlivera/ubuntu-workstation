# Artifact verification ownership

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-05

## Context and Problem Statement

Several applications fetch a downloaded artifact and verify it using the same
sequence of domain steps: resolve metadata, locate the artifact, read the
expected digest from a checksums file, verify the bytes, then stage and publish
the result. Today each of those capabilities repeats the whole sequence, while
the shared layer covers only download and source registration. A verified CLI
already implements these models, but exposing them back to shell capabilities
would reverse the direction of control and tie install-time to a published
release. The choice is where the verification lifecycle is owned until the
language migration arrives.

## Decision Drivers

- One direction of control between the entry point and capabilities; no
  call-back into the caller.
- Installed state, conformance reports and rerun behavior stay unchanged.
- A fresh install needs no development toolchain and gains no new runtime
  dependency.
- Verification stays fail-closed; a missing or invalid digest blocks install.
- Replacing the implementation language is separate tracked work.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Shared install-time layer owns the lifecycle; capabilities declare their artifact properties | Won: one owner for verification, control direction unchanged, no release coupling. | Verification stays in the install-time language until the migration reaches it. |
| Capabilities delegate metadata and integrity to the verified CLI | Lost: reverses control direction, adds bootstrap and release coupling, and pulls the migration forward. | Two owners of the same fact and a stale-binary failure mode. |
| Each application keeps its own verification sequence | Lost: duplication and drift, no single place to fix a verification rule. | Lowest immediate diff. |

## Decision Outcome

Chosen option: **shared install-time layer owns the lifecycle**, because it
keeps a single owner for verification without changing who drives the install.

- The shared layer owns digest lookup, integrity checking, staging and
  publication. A capability declares the properties of the artifact it needs
  and calls that layer rather than reimplementing the sequence.
- Metadata parsers stay in the grandfathered standard-library form until the
  migration replaces them; capabilities do not call the verified CLI back.
- Installed end state, reported values and rerun behavior are unchanged.

### Positive Consequences

- A verification rule is changed in one place.
- Fresh installs keep the same bootstrap path and dependency surface.
- The later migration can move one model at a time without changing behavior.

### Negative Consequences

- The lifecycle remains in the install-time language until the migration.
- Text-level contracts between capabilities and the shared layer are not
  type-checked; the verification gate must cover them.
- The migration must preserve the shared layer's behavior when it replaces it.
