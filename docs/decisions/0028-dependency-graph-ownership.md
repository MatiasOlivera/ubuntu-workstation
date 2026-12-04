# Dependency graph ownership

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-04

## Context and Problem Statement

Applications, repositories and tasks install support packages in varying
numbers. Those needs are currently implicit in imperative functions, inline
installs, repeated tool checks and phase order. The same package is declared by
several capabilities, so there is no single fact to change, and an application
that needs another application is only visible as ordering in the install
phase. The repository has no named model for a package or a dependency, and the
earlier boundary decision forbade capabilities from depending on one another.
A model is needed before implementation changes accumulate.

## Decision Drivers

- One source of truth per environment fact.
- A reader can see one graph covering packages and applications alike.
- Rerun-safe convergence and unchanged installed behavior.
- Capability boundaries must survive the later language migration.
- Verification fails closed without adding tools to the installed workstation.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Keep imperative declarations colocated with each capability | Lost: shared packages are declared several times and the relationship stays implicit. | Smallest immediate diff. |
| Keep declarations in capability data but let shell code own resolution | Lost: a second parser enters the install path and application edges need a different mechanism. | New runtime machinery without one graph. |
| Let the Go model own one graph and invoke installers as leaves | Won: one definition per dependency, uniform package and application targets, deduplication and cycle detection in one place. | More Go code before the broader migration. |

## Decision Outcome

Chosen option: **let the Go model own one graph and invoke installers as
leaves**, because it makes a dependency a first-class fact with a single owner
and one resolution path for both packages and applications.

- `Package` is a node; `Dependency` is the relationship from a capability to a
  node that is either a package or an application.
- Each dependency is defined once. Capabilities reference it from declarations
  they own, so a shared package is one definition with several edges.
- The graph is resolved and ordered by the Go model; installers remain leaves
  invoked by that owner, never callers that invoke the owner back.
- A capability may declare a dependency on another capability. The source
  direction still forbids a capability from sourcing another capability; the
  edge is owned and executed by the orchestrator.

This supersedes `0027-setup-organization-and-dependency-direction` on the point
that a capability may not declare a dependency on another capability. The
one-way source rule in that record remains intact.

### Positive Consequences

- A shared package has one definition and a visible set of consumers.
- Application-to-application relationships use the same representation as
  package relationships.
- Cycles and missing targets become checkable before an install is attempted.
- The graph gives the later language migration a stable unit.

### Negative Consequences

- The CLI gains a behavior beyond wrapping the two phases, so its surface needs
  explicit tests.
- Declaring a capability as a dependency makes ordering a model concern as well
  as a phase concern; a stale phase order can disagree with the graph.
- The graph must stay consistent with the capability installers it points at;
  a check is required to keep them honest.
