# Dependency installation boundary

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-04

## Context and Problem Statement

The dependency graph has one Go owner, while the install phase and its
capability installers are shell scripts. The verified CLI is available on a
fresh machine without a development toolchain, so Go code can run before the
phase scripts. Support packages are currently installed just-in-time inside
capability scripts after their skip guards, which duplicates shared packages
and couples dependency timing to the order of phase steps. The choice is where
dependency satisfaction ends and the existing phase begins.

## Decision Drivers

- One direction of control between languages; no call-back into the caller.
- Installed state, reports and rerun behavior stay unchanged.
- No Go toolchain on the installed workstation.
- Whole-phase migration is separate tracked work and must not be pulled here.
- An outdated verified binary must fail closed rather than use a second path.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Phase scripts call Go, which calls shell installers | Lost: control alternates between languages and a fallback implementation becomes tempting. | Round trips and two owners of the same fact. |
| Go satisfies the dependency closure, then runs the existing phase | Won: one-way control, deduplication across the whole run, and the phase keeps its desired-state role. | New CLI behavior and a release dependency. |
| Go replaces the whole install phase with graph-driven order | Lost: pulls the broader migration forward and changes repository, update and configuration behavior. | Highest risk to unchanged installed behavior. |

## Decision Outcome

Chosen option: **Go satisfies the dependency closure, then runs the existing
phase**, because it keeps one direction of control while leaving the declared
workstation state where it already lives.

- The CLI resolves and installs the dependency closure before invoking the
  install phase. Dependency execution is ordered, deduplicated and checked for
  cycles by the graph owner.
- Capability scripts keep installing the product they own and no longer install
  support dependencies. Repository and task capabilities declare their support
  packages in the same graph as applications.
- An existing binary that cannot resolve dependencies fails with a clear
  refresh instruction; there is no fallback implementation.
- Migrating the remaining phase orchestration stays separate follow-up work.

### Positive Consequences

- No parser, generated data file or second language sits in the install path.
- A shared dependency is installed once for the whole run.
- The phase scripts and reports keep their current behavior and ownership.
- The CLI builds and is tested with the pinned toolchain before release.

### Negative Consequences

- The change depends on a published binary that carries the new behavior; a
  stale binary needs refreshing before an install will work.
- Running the phase scripts directly no longer satisfies dependencies, so that
  path must be guarded.
- Dependency installation happens earlier in the run than today; the installed
  end state is unchanged but phase output order differs.
