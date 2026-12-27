# Setup convergence scope

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-27

## Context and Problem Statement

Setup was originally written for rebuilding a fresh Ubuntu install and its
documentation describes that scope exclusively. In practice the same idempotent
capabilities are valuable on an already-installed Ubuntu, where the owner wants
setup to converge toward the declared workstation state much like a
configuration-management tool. This decision supersedes the fresh-install-only
scope statement in `specs/constitution.md` and the matching statements in the
repository guidance and user documentation.

## Decision Drivers

- The Constitution's hard constraint requires rerun-safe convergence: an
  already-set-up machine is left alone on rerun.
- A fresh Ubuntu install must still install everything, even when the home
  directory from a previous install is preserved.
- Existing machines with OS release upgrades or unrelated manual customization
  are not the target of this project.
- One command surface should serve both fresh and existing installations without
  a second implementation.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Converge fresh and already-installed Ubuntu | Won: one idempotent command serves the declared-state model on both, matching the owner's preference for configuration-tool behavior. | Requires progress state to be invalidated across OS reinstalls and documentation scope updates. |
| Fresh install only | Lost: forces a rebuild to apply the declared state to an existing machine even though capabilities already guard installed work. | No state-scoping requirement, but narrower utility. |

## Decision Outcome

Chosen option: **converge fresh and already-installed Ubuntu**, because setup
already behaves idempotently at the capability level and one command surface can
serve both without a second implementation. OS release upgrades and other
people's environments remain out of scope.

### Positive Consequences

- Running setup again after pulling changes brings an existing machine toward
  the declared state without redoing completed work.
- Reports and the unmanaged-app inventory stay useful for observing drift on
  existing machines.

### Negative Consequences

- State recorded on a previous OS installation must never cause steps to be
  skipped on a new OS that preserves the home directory.
- Live documentation and the Constitution must be updated together so the
  stated scope matches the command's behavior.
