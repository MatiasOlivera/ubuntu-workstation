# spec.md - `203-define-a-typed-application-contract-and-migrate`

## Context

Issue #203: release metadata parsing lives in Python scripts introduced because
Bash cannot handle structured data, and the application boundary is only
partial. The Go toolchain blocker (#202) is resolved and #204 has added a
source-only Go CLI. The domain vocabulary lives in `docs/domain/` on this
branch.

The approach was settled with the owner before specification: define a typed
application contract as source-only Go, implement the new metadata-resolution
path from scratch against the domain models, and verify behavior parity with
the current scripts. `setup/` and what it installs stay unchanged; no Go enters
the install path and no binary is distributed here (that remains #210).

The application model was refined during planning: scripts with several products
or components map to several Applications, imperative work outside application
installation is a Setup step, and credential sync is an exception left out of
scope. `Application` is a struct with an install-method value, not an interface.
A Setup step has `Name`, `Target` and `Guard` properties and an `Apply`
capability, as recorded in `docs/domain/setup-step.md`. Packages follow the
domain (`app`, `artifact`, `integrity`, `metadata`), with `workstation/internal/resolve` as
the metadata-resolution layer between the CLI and those models.

The CLI keeps #204's flat phase commands. The new path is exposed through a
model-scoped `artifact resolve` command and a parallel `v2-install` command;
version is CLI-level. ADR 0023 will amend ADR 0021's decision that the CLI adds
no behavior, and a `## Migration` rule in `AGENTS.md` records Go as the language
for new general-purpose tooling with Bash and Python as legacy.

Rejected alternatives: replacing Python in setup now (needs verified binary
delivery), a one-to-one port of the Python code (parity of behavior is what
matters), an interface or strategy framework for Application (the domain needs
one entity shape), inlining resolution in the CLI (couples domain to CLI), and
scoping the existing phase commands (would break #204's surface).

## User stories

- As a maintainer, I want one contract for install and version responsibilities,
  so new tooling does not reinvent what an application is.
- As a maintainer, I want the contract to match the recorded domain models, so
  code and vocabulary do not drift apart.
- As a developer, I want to inspect resolved metadata without installing, so I
  can test the new code path on its own.
- As the owner, I want version and integrity reporting unchanged after the
  migration, so I can keep trusting the reports I read today.
- As the owner, I want the same applications installed on a fresh machine, so
  this change does not alter the workstation definition.
- As a maintainer, I want the #204 phase commands unchanged, so the existing
  command surface stays stable.
- As a developer, I want parity checks between the legacy and new resolution
  paths, so a behavior difference fails the gate instead of reaching a release.
- As a maintainer, I want Go checks in both the local gate and CI, so the pinned
  toolchain is verified everywhere.

## Acceptance criteria (BDD)

```gherkin
Scenario: one contract covers application responsibilities
  Given the repository's recorded application model
  When a developer adds new tooling that manages an application
  Then the tool can express the application's name, install method and version query
  And it can report the installed version through the same contract

Scenario: multi-product scripts map to several applications
  Given a setup script that manages more than one product or component
  When the contract describes that script
  Then each product is an application entry
  And the script itself is unchanged

Scenario: setup steps are not applications
  Given an imperative step that sets a machine default during setup
  When I read the domain model
  Then it is a Setup step
  And it is not an Application

Scenario: migrated parsers resolve metadata the same way
  Given release metadata fixtures from the existing parsers
  When the new resolver processes one fixture
  Then it yields the same version, artifact and integrity material as before
  And invalid metadata fails closed instead of yielding a partial result

Scenario: resolved metadata can be inspected without installing
  Given a metadata source and a built CLI
  When I run the scoped artifact resolve command
  Then it reports the selected artifact and integrity material
  And it installs nothing

Scenario: the new install path is parallel to the legacy one
  Given the CLI with both phase commands and the new command
  When I run v2-install
  Then it uses the resolved-metadata path
  And install and post-install behave exactly as before

Scenario: an already-installed application is skipped
  Given an application already installed at the version the setup would select
  When the new install path runs
  Then it reports a skip
  And it resolves no metadata, downloads no artifact and replaces nothing

Scenario: a failed check leaves the installed application intact
  Given an installed application and a tampered artifact
  When verification fails
  Then no artifact is staged and the final application is not replaced
  And the installed application continues to work

Scenario: setup installs the same applications
  Given a fresh machine and this checkout
  When install and post-install finish
  Then the same applications and artifacts are installed as before
  And the phase output is unchanged

Scenario: version and integrity reporting behaves the same
  Given an installed machine and the migrated parsers
  When I read the version table and verify an artifact
  Then the reported versions match the pre-migration output
  And a tampered artifact is still rejected before installation

Scenario: the full gate stays green
  Given a checkout with the pinned Go toolchain
  When I run the full test gate locally and in CI
  Then every existing tier passes
  And the Go contract and resolver are covered by passing checks

Scenario: the installed workstation gains no development toolchain
  Given a fresh workstation install from this checkout
  When the install steps finish
  Then no Go toolchain is installed on the target machine
```

## Constraints

- [ ] One source of truth per environment fact (constitution).
- [ ] Downloaded artifacts have integrity checked before install (constitution,
      preferred; ADR 0007).
- [ ] The development toolchain never becomes a workstation dependency
      (`docs/development-direction.md`, ADR 0020).
- [ ] Missing or invalid metadata fails closed; no check is weakened to pass.
- [ ] Local checks stay hermetic: no network request and no system-mutating
      install.
- [ ] The full test gate stays green, including the #204 CLI and #207 test
      runner tiers, with Go checks in local gate and CI.
- [ ] `Application` is a struct with an install-method value; multi-product
      scripts map to several Applications; imperative work outside application
      installation is a Setup step; credential sync is out of scope.
- [ ] Go packages follow the domain: `workstation/internal/app`, `workstation/internal/artifact`,
      `workstation/internal/integrity`, `workstation/internal/metadata`, with `workstation/internal/resolve` as the
      resolution layer.
- [ ] New resolution code is implemented against the domain models; parity means
      the same observable decisions, not copied Python functions or output.
- [ ] Phase commands stay flat and unchanged; new commands use a model scope;
      version is CLI-level; no `fetch`, `parse` or `verify` commands.
- [ ] No Go code is invoked from Bash phase scripts; Python remains the legacy
      install-time path until verified delivery (#210).
- [ ] The CLI dispatches through `workstation/internal/command` handlers; `workstation/cmd/` imports no
      domain packages.
- [ ] The artifact and its integrity material may be downloaded in parallel;
      installation starts with an already-installed guard, verification completes
      before the verified artifact is staged and replaces the final one, the setup
      step runs after installation, and the CLI reports the final outcome.
- [ ] ADR 0023 amends ADR 0021 for the CLI command surface only; other plan
      choices follow the recorded domain model and need no separate decision
      record. Documentation lands with behavior.
- [ ] Out of scope: changing install behavior or installed applications;
      resumable installs; verified binary distribution; physical splits of
      setup scripts (deferred to #190); rewriting `setup/` in Go or Python.

## Assumptions

- The domain vocabulary is in `docs/domain/`: Application, Setup step, Artifact,
  Integrity, Checksums file, Metadata and its three forms. Source: committed
  files on this branch; verification: each contract type traces to one model.
- The setup tree has roughly 47 application scripts with shared
  `install_<pkg>` / `<pkg>_version` conventions and several multi-product
  exceptions. Source: the `setup/` tree; verification: each Application entry
  maps to existing function pairs without changing the scripts.
- #204 ships a source-only Go CLI with delivery deferred to #210 (ADR 0021);
  ADR 0023 will record the new commands. Source: those decision records;
  verification: the CLI scenarios above.
- #190 remains open; physical file splits are deferred and a suggested approach
  was posted at https://github.com/MatiasOlivera/ubuntu-workstation/issues/190#issuecomment-7256504376 .
  Source: issue and comment; verification: no setup file is moved here.
- The Go toolchain pin is `toolchain go1.27.4`. Source: `go.mod`; verification:
  the pin check in `tests/go-toolchain-test.sh`.
