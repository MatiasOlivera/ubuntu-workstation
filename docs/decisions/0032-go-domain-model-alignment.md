# Go domain model alignment

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-05

## Context and Problem Statement

The Go domain packages represent part of the recorded vocabulary, but three
models diverge from it: a task's guard is a boolean rather than a capability
returning a verifiable state, a checksums file is nested inside integrity rather
than standing as its own model, and there is no repository model. A later
migration to Go is planned, and it should start from contracts that already match
the vocabulary rather than fixing them mid-flight. Replacing the implementation
language is separate tracked work.

## Decision Drivers

- One vocabulary across languages, owned by the domain documentation.
- The later migration starts from contracts that already match the domain.
- Installed behaviour, conformance reports and the verification gate stay
  unchanged.
- No change to which language implements the install-time behaviour.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Align the Go contracts alongside the capability alignment | Won: one vocabulary everywhere and a migration that moves model by model. | A two-language change with no behaviour change to show for it. |
| Leave the Go contracts until the migration | Lost: the migration inherits divergent contracts and fixes them mid-flight. | Smaller change now. |
| Replace the install-time implementation with Go now | Lost: pulls the migration forward beyond the scope settled here. | Highest risk to unchanged installed behaviour. |

## Decision Outcome

Chosen option: **align the Go contracts alongside the capability alignment**,
because a migration is easier when every language already names the same models
before the migration begins.

- A task guard is a capability that returns a verifiable state rather than a
  boolean.
- A checksums file is a model independent of integrity; integrity consumes the
  digest that resolution supplies.
- A repository model exists in the same archive as the other domain models.
- Installed behaviour and report output are unchanged; the effect is structural.

### Positive Consequences

- A reader sees the same domain vocabulary in documentation, shell and Go.
- The later migration can replace one capability at a time without redesigning
  contracts.
- Divergence is caught by the existing Go tests before it spreads.

### Negative Consequences

- The change touches two languages and needs both test suites green.
- The benefit is structural, so reviewers must verify no behaviour changed.
- Any contract change that looks harmless in Go can break a shell caller; the
  integration tests must cover that boundary.
