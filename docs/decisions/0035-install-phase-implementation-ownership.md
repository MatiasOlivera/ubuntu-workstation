# Install-phase implementation ownership

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-08

## Context and Problem Statement

Earlier decisions kept install-time authoring in Bash, grandfathered the Python
metadata parsers, and used Go only for typed domain contracts, resolution and a
verified CLI. ADR 0029 put Go ahead of the shell phase rather than inside it;
ADR 0030 placed the artifact lifecycle in the shared install-time layer "until
the migration arrives". Issue #227 is that migration: the domain contracts and
the verified delivery path already exist, but the capabilities, phase
orchestration and conformance reports still run in the legacy languages. The
choice is which language owns the finished behavior.

## Decision Drivers

- One implementation of each capability, expressed in the recorded domain vocabulary.
- Installed state, installed versions, integrity decisions and report output stay unchanged.
- A fresh machine gains no development toolchain or new runtime.
- The typed contracts settled before the migration are reused, not redesigned.
- Change is attributable and reversible one capability family at a time.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Go owns phases, capabilities and reports | Won: one language and one vocabulary at the end of the migration; parity can be checked per stage. | Largest change; every observable behavior must be reproduced and locked by fixtures. |
| Keep Bash phase orchestration and port only capability bodies | Lost: phase and report rules keep a second implementation, and reports still depend on legacy checkers. | Smaller diff, mixed ownership remains. |
| Replace only the metadata parsers | Lost: the remaining capability implementations stay legacy, so the issue is not closed. | Smallest diff. |

## Decision Outcome

Chosen option: **Go owns phases, capabilities and reports**, because a single
owner makes the already aligned domain contracts authoritative instead of
leaving a permanent translation between two implementations. This supersedes
ADR 0029 and ADR 0030: no legacy implementation remains after the migration,
and the toolchain stays a development concern. Installed behavior, integrity
decisions and reports are demonstrated equivalent before legacy code is
removed; the domain documentation remains the vocabulary authority.

### Positive Consequences

- A reader maps capability code to one domain model without translating languages.
- Verification, dependency ordering and reporting share one typed contract.
- No long-lived compatibility layer or fallback implementation is left to maintain.

### Negative Consequences

- The change is broad and needs staged verification to stay reviewable.
- Report output must be captured and locked before the legacy generator is removed.
- Any orchestration detail lost in translation changes a fresh-machine result; the existing VM check mitigates this.
