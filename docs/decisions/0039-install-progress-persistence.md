# Install progress persistence

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-27

## Context and Problem Statement

A failed setup run leaves no durable record of which steps succeeded, so the
next run repeats completed work. The existing capabilities already avoid
reinstalling applications that are present, but the phase runner still repeats
repository registration, network probes and package-index updates. Issue #206
asks for resumability, and the owner is considering parallel installations and
artifact caching in the same milestone, which will add concurrent state writes.
This decision supersedes the flat-file data store choice in
`docs/development-direction.md`.

## Decision Drivers

- Step completion must survive process restarts and be scoped to the OS
  instance, so an OS reinstall that keeps the home directory still installs
  everything.
- The owner user must be able to read and write progress without elevated
  privileges, and no service process may be introduced.
- Progress must support several small transactional updates per run and remain
  usable when installation work runs concurrently.
- The declared build environment and distributable CLI must remain self-contained
  without adding a runtime to the target machine.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Embedded relational store | Won: atomic per-step commits, crash recovery, structured records reusable for parallel coordination and artifact-cache metadata; a pure-Go driver keeps the declared environment unchanged. | Binary state file, one new dependency, schema to maintain. |
| Append-only flat file | Lost: adequate for step labels alone, but would need migration once parallel claims or cache metadata arrive, and offers no atomic multi-field updates. | Smallest initial change. |

## Decision Outcome

Chosen option: **embedded relational store**, because it satisfies the durability
and concurrency needs of resumability while supporting the parallel-install and
artifact-cache work planned in the same milestone. Progress is scoped to the OS
instance with a keyed, non-reversible identifier rather than the raw machine
identifier, and remains user-owned with no service process.

### Positive Consequences

- Failed or interrupted steps are distinguishable from completed ones across
  runs, including when steps run concurrently.
- Structured progress can be extended for timing and cache metadata without a
  store migration.
- An OS reinstall with a preserved home directory starts with clean progress.

### Negative Consequences

- Progress is a binary file that is harder to inspect or repair by hand than
  text; a manual reset path is required for recovery.
- The repository gains its first third-party Go dependency, which must be kept
  compatible with the pinned toolchain and standalone binary delivery.
