# spec.md — `0229-model-application-dependencies`

## Context

Issue #229. Applications install support packages in a variable number: some
need none, some one, some several. Those relationships are implicit today —
scattered across application, repository and task capability functions, inline
package installs, repeated tool checks, and the order of steps in the install
phase. The owner cannot see one graph of what an application needs, and the same
package is declared independently by several capabilities.

The workstation needs a named domain model for `Package`, with one definition
per dependency and one graph that treats a package and an application as
equally valid dependency targets. Installed behavior and reports
must stay unchanged. Related: #190, #227.

## User stories

- As the owner, I want to see what each application needs in one place, so I can
  review a fresh-machine rebuild without reading install scripts.
- As the owner, I want a package defined once and referenced by every
  application that needs it, so changing it changes all consumers together.
- As the owner, I want an application that depends on another application
  recorded the same way as a package dependency, so OBS plugins and OBS appear
  in one relationship graph.
- As the owner, I want repository and task capabilities to declare their support
  packages in the same graph, so no dependency declaration is left outside it.
- As the owner, I want a fresh install and a rerun to end in the same workstation
  state, so convergence stays safe.
- As a maintainer, I want broken dependency declarations to fail the gate, so a
  missing target or a cycle cannot reach an install.

## Acceptance criteria (BDD)

```gherkin
Scenario: an application with no dependencies installs normally
  Given an application declares no dependencies
  When the install phase runs on a fresh machine
  Then the application is present and its conformance reports are unchanged

Scenario: an application with one dependency installs normally
  Given an application declares one shared package
  When the install phase runs on a fresh machine
  Then that package is present before the application is installed
  And the application is present with unchanged conformance reports

Scenario: an application with several dependencies installs normally
  Given an application declares several dependencies of mixed kinds
  When the install phase runs on a fresh machine
  Then every declared dependency is present before the application is installed
  And the application is present with unchanged conformance reports

Scenario: repository and task dependencies are part of the same graph
  Given a repository capability and a task capability declare support packages
  When the install phase runs on a fresh machine
  Then those packages are present before the phases that use them
  And their declarations are visible from the same graph as application dependencies

Scenario: a shared dependency is installed once
  Given two applications declare the same shared package
  When the install phase runs on a fresh machine
  Then the package is installed once for the whole run

Scenario: an application depends on another application
  Given OBS plugins declare OBS as a dependency
  When the install phase runs on a fresh machine
  Then OBS is present before the plugins are installed
  And the relationship is visible from the same graph as package dependencies

Scenario: a rerun leaves an already-set-up machine alone
  Given the workstation is already in its defined state
  When the install phase runs again
  Then no dependency is installed again
  And the conformance reports are unchanged

Scenario: an unknown dependency fails closed
  Given a capability declares a dependency that has no definition
  When the verification gate runs
  Then it fails and names the capability and the missing dependency

Scenario: a dependency cycle fails closed
  Given two applications declare each other as dependencies
  When the verification gate runs
  Then it fails and reports the cycle before any install is attempted
```

## Constraints

- [ ] Rerun-safe convergence and unchanged installed state, reported labels and
      versions are hard constraints.
- [ ] The installed workstation gains no Go toolchain; the verified CLI is the
      only new executable used on the target.
- [ ] One definition per dependency; an application's references live with that
      application; no capability sources another capability (ADR 0027).
- [ ] The dependency graph is checked by the full static and functional gate,
      including the fresh-install tier.
- [ ] Application, repository and task capabilities all own declared
      dependencies in this change; no dependency declaration is left outside
      the graph.
- [ ] An outdated CLI that cannot resolve dependencies fails with a clear
      refresh instruction instead of falling back to a second implementation.
- [ ] Integration points: the install phase, application capability sources,
      package installers, the CLI command surface, domain documentation, the
      conformance reports and the setup skill contract.
- [ ] Out of scope: changing applications or versions without an
      integrity-reviewed reason; renaming the provisioning tree; migrating the
      whole install phase to Go (#227).

## Assumptions

- The verified CLI is available on a fresh clone after the documented
  one-time bootstrap; source: ADR 0025 and `README.md`; verification: the
  e2e tier bootstraps and runs both phases with no Go on the target.
- Capability scripts can be invoked as leaves through their existing dispatcher;
  source: `provision/shared/dispatcher.sh`; verification: run one capability
  leaf from the CLI during the functional gate.
- Package installers are idempotent on an already-installed package; source:
  existing `apt install -y`, `flatpak install -y` and `snap install` calls;
  verification: the rerun scenario above.
