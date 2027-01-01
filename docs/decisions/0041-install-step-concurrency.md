# Install step concurrency

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-29

## Context and Problem Statement

Install-time work is already owned by Go (#227, ADR 0035), with durable
per-step progress (#206, ADR 0039) and step and child spans (#284). Recorded
end-to-end runs show step durations summing to the whole install phase, so no
install work overlaps today. That time is split between independent downloads
and package managers that serialize on shared machine facilities. Issue #247
asks how the Install process should execute its declared Steps to shorten setup
without changing the resulting workstation state.

## Decision Drivers

- Reduce fresh-install wall-clock time from measured evidence before
  optimizing, per ADR 0013.
- Preserve declared dependencies between steps, rerun-safe convergence,
  integrity checking, and honest per-step failure and resume semantics
  (`specs/constitution.md`, specs 030 and 0206).
- Some install methods serialize on shared machine facilities; ADR 0034
  already rejected parallel package installs for this reason.
- Simultaneous independent work must stay bounded on the declared test
  machine, where downloads hold whole artifacts in memory and share network
  bandwidth.
- No runtime or development toolchain dependency is added to the installed
  workstation (ADR 0035).

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Bounded concurrent steps with serialization per install method | Won: overlaps independent work while preserving dependencies, per-step outcomes and package-manager safety. | Added orchestration complexity and coordinated shared state. |
| Unbounded concurrent steps with serialization per install method | Lost: marginal additional modeled gain with memory and bandwidth exhaustion risk on the declared test machine; kept as a separate larger-machine experiment. | Same orchestration plus resource-exhaustion risk. |
| One shared concurrency limit across all step kinds | Lost: work waiting on a serialized facility can occupy capacity needed by independent work, and coordinating multiple constraints invites ordering hazards. | Comparable cost with subtler failure modes. |
| Sequential execution | Lost: leaves the measured wall-clock bottleneck untouched. | None. |
| Coalesce package-manager calls into bulk transactions | Deferred: changes step granularity, resume checkpoints and failure attribution. | Spec and contract changes beyond this decision. |

## Decision Outcome

Chosen option: **bounded concurrent steps with serialization per install
method**, because it captures the measured overlap available in independent
downloads while keeping package-manager installs serialized and preserving
per-step progress, failure reporting and convergence.

- Independent steps in a wave may progress together up to a small bound chosen
  for the declared test machine.
- An install method that relies on a shared machine facility admits one
  installation at a time; serialization applies only to that installation, so
  downloading and verifying an artifact can overlap other installations.
- Declared dependencies, advisory and collect-all-failure policies, opt-in
  fail-fast, durable resumable progress and the conformance observation at the
  end are unchanged.

### Positive Consequences

- Fresh-install wall-clock is substantially lower without changing installed
  state, integrity decisions or conformance verdicts.
- Serialized facilities are protected by construction rather than by
  coordination scattered across capabilities.

### Negative Consequences

- Concurrent execution requires coordination of shared output and progress
  state, which adds orchestration complexity.
- Per-step byte attribution in observability becomes approximate while steps
  overlap; step durations and parent-linked child spans stay accurate.
- Step durations may inflate under real network contention, so the modeled
  improvement is an estimate.
