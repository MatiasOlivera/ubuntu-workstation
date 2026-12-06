# Capability model alignment

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-05

## Context and Problem Statement

An earlier decision settled the capability boundary: a product is the unit of
change, repositories are shared, dependencies point one way, and capabilities own their
report rows. The implementation still carries older responsibility splits: some
folders cover more than one product, standalone imperative work sits in the
entry point or the reporting layer, a shared source is registered inside a
product, and capability interfaces are named after the older roles. A reader
therefore cannot map a capability to the domain model it implements. The domain
documentation is the vocabulary authority; installed state must not change.

## Decision Drivers

- A reader can map each capability to one domain model without reading its
  implementation.
- One source of truth per environment fact, with a mechanically checkable
  one-way dependency direction.
- Installed behaviour and the verification gate stay unchanged; conformance
  reports stay equivalent except for one decided exception.
- A product's configuration remains with that product; only distinct products
  are separated.
- Interface names use the vocabulary's model names rather than older role
  names.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Strict one-to-one alignment, including separating distinct products, moving standalone work into the task layer, extracting the shared source, and dropping the misclassified version row | Won: the mapping is unambiguous and checkable, and the version table lists only applications. | More capabilities and wiring edits; one report row is removed. |
| Move only tasks and the shared source, leave multi-product folders as they are | Lost: the mapping stays ambiguous for the remaining folders. | Smaller diff. |
| Align the folders but keep the misclassified version row under a different label | Lost: a package would still appear as an application version. | No report change. |

## Decision Outcome

Chosen option: **strict one-to-one alignment**, because the purpose is a
capability a reader can map directly to a domain model.

- Each capability implements exactly one model. Distinct products that were
  bundled together become separate capabilities with declared dependencies.
- Standalone imperative work becomes its own task capability, with its guard
  and report row declared by the capability rather than hardcoded elsewhere.
- A shared package source is registered by a repository capability, not by a
  product that consumes it.
- Capability interfaces use the verbs of the model they implement. Older names
  are not retained as aliases, so a capability has one unambiguous interface.
- The single report exception is the removal of the version row that reported a
  package as if it were an application version. Configuration-state reporting
  of that unit stays unchanged.

### Positive Consequences

- Model coverage can be checked from the capability layout alone.
- Adding or removing a product is local to its capability and its orchestration.
- Reports name only applications in the version table.

### Negative Consequences

- More capabilities and orchestration edits are needed; the installed end state
  is unchanged but the step list grows.
- One conformance row disappears intentionally; anyone comparing reports across
  the change must account for it.
- Names change throughout the repository, so tests and callers change with them.
