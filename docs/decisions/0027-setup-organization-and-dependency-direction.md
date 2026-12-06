# Setup organization and dependency direction

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-03

## Context and Problem Statement

Finding everything that belongs to a feature currently means looking across
several areas of the repository. Files are grouped by technical role, so it is
unclear which scripts, tests and report entries belong together. Some scripts
manage more than one product, while a repository definition can serve several
products, so a one-to-one mapping between files and products does not hold.
Report rows are owned centrally, which means adding a product requires edits in
several places. The domain documentation describes the concepts but has no
model for a repository. This is a navigation and maintainability problem, not
broken behaviour.

The boundary decides where a product's code belongs, so it has to be settled
before further structural changes accumulate.

## Decision Drivers

- One source of truth per environment fact.
- Rerun-safe convergence and unchanged installed behaviour.
- Install-time definitions are sourced as text, with no language-level module
  system to enforce boundaries.
- The recorded domain vocabulary owns concept names and relationships.
- Products can have distinct install mechanisms; one repository can serve
  several products.
- Verification must stay fail-closed and green, without adding a dependency to
  the installed workstation.
- Capability boundaries must survive later migrations.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Keep the technical-role grouping and update references | Lost: the navigation problem remains, and report ownership stays split. | Smallest immediate diff. |
| Group by every domain model, splitting a product's install and configuration across model folders | Lost: a product's pieces land in different folders and a configuration capability would depend back on the product it configures. | More folders and a dependency the one-way rule forbids. |
| Group by capability but keep repository knowledge inside each product | Lost: repeated repository definitions and implicit coupling between products that share one. | Fewer folders, but no single place to change a repository. |
| Capability per product, repository as a shared concept, one-way dependencies, report rows owned by capabilities | Won: each product is one place to change; shared facts have one owner; boundaries become checkable. | More folders and a per-capability report manifest; paths change across the repository. |

## Decision Outcome

Chosen option: **capability per product, repository as a shared concept,
one-way dependencies, report rows owned by capabilities**, because it makes a
product the unit of change while keeping shared facts single-sourced and the
boundary mechanically checkable.

- Every product, and every standalone imperative step without install or
  version semantics, is one capability. A product's configuration belongs to
  that product's capability rather than becoming a separate capability.
- Repository is a domain concept and a shared layer: one repository definition
  may serve several products, and no product owns a private copy of it.
- Dependencies point one way: orchestration depends on capabilities,
  capabilities depend on shared repository definitions and shared libraries,
  and repository definitions depend on shared libraries. No capability depends
  on another capability. A text-only check in the verification gate enforces
  the direction.
- A capability declares the report rows for the facts it owns; reports only
  aggregate declared rows. Row declarations are source data, not generated
  output.
- Installed end state and reported labels and values stay unchanged. Where a
  script covered several products, the products become separate capabilities
  with separate install steps.
- The domain vocabulary gains the Repository model; domain documentation
  continues to describe concepts only.

### Positive Consequences

- A reader can find a product's implementation, test and report rows in one
  place.
- Adding or removing a product is local to its capability, except for the
  orchestration that invokes it.
- Previously implicit coupling between products and repositories becomes an
  explicit, checked direction.
- The capability boundary gives later implementation and model changes a stable
  unit to work on.

### Negative Consequences

- One manifest per capability is extra source data to maintain; mitigation is
  a check that validates each declaration against the owning capability.
- Every capability and its references change path, so the change is broad and
  mostly mechanical; mitigation is the existing full verification gate.
- Row order in reports follows capability order rather than the old grouping;
  the content stays the same.
- Separating products that shared one install command adds steps; the installed
  end state is unchanged but phase output gains those steps.
- This settles the boundary only; model alignment and implementation changes
  remain separate work.
