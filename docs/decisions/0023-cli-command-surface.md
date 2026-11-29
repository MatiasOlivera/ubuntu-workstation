# CLI command surface

- Status: accepted
- Deciders: Matias Olivera
- Date: 2026-11-29

## Context and Problem Statement

ADR 0021 introduced a command surface that only wraps the two setup phases and
adds no behavior of its own. The typed application contract and the new
metadata-resolution path need a way to be exercised before installing, and a
parallel install path is needed so the new flow can be developed and reviewed
without changing the existing one. This decision reopens only the command
surface question; delivery and verification of a published binary stay deferred.

## Decision Drivers

- The existing phase commands and their observable behavior must stay unchanged.
- The new path needs a discoverable entry point that does not install anything.
- The contract and resolver must remain usable without a released binary.
- The target workstation must not gain a development toolchain.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Keep the command surface limited to phase wrappers | Lost: no stable place to exercise the contract or resolution without installing | New tooling would have no discoverable entry point |
| Extend the command surface with contract-backed commands and a parallel install path | Won: separates the new path from the legacy phases while keeping one interface | More commands to keep stable and test |
| Replace the phase scripts with Go installers | Lost: changes installed behavior and crosses the development-toolchain boundary | Rewrites setup and pulls delivery work into scope |

## Decision Outcome

Chosen option: **extend the command surface with contract-backed commands and a
parallel install path**. This supersedes `0021-cli-command-surface-and-delivery`
in prose; that record remains intact as history. The existing phase commands keep
their current behavior. New commands may report resolved metadata without
installing and may run the new install path; neither changes what the legacy
phases install. One version is reported for the whole command surface. Binary
packaging and verified delivery remain deferred.

### Positive Consequences

- The new code path can be exercised and reviewed on its own.
- The legacy phases stay byte-for-byte equivalent for existing users.
- Resumable installs and future commands have a stable place to attach.

### Negative Consequences

- Two install paths coexist until delivery of a verified binary is resolved.
- Every new command becomes part of the public surface and must be tested.
- The CLI now owns behavior, so phase parity needs explicit protection.
