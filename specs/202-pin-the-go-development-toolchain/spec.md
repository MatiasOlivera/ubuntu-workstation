# spec.md - `202-pin-the-go-development-toolchain`

## Context

Issue #202: the development direction chooses Go for new repository tooling,
but no Go toolchain is declared anywhere in the repository. A developer's
machine, CI and the isolated test image therefore cannot agree on a version,
and what "Go" means in a check is left implicit. A toolchain available on only
one machine also makes Go work unverifiable in CI and in the isolated check.

This change defines one pinned Go toolchain, declares the module and its
dependency checksums, and makes the existing nightly, cache-free image rebuild
the refresh path when the pin moves. The development direction records the
boundary: a development toolchain never becomes a dependency of the installed
workstation.

The approach was settled with the owner before specification: one version
record, consumed by every environment; a fail-closed local check; and
documentation rather than a new installer or tool manager for developer
machines. Mirroring the version in a second file, adopting a separate version
file, and adding a dev container or a version manager were considered and
rejected because they duplicate the version fact or add a dependency without a
demonstrated need.

## User stories

- As a contributor, I want one recorded Go version that my local checks, CI and
  the isolated check all use, so a green result means the same toolchain
  everywhere.
- As a contributor, I want a missing or mismatched Go toolchain to fail the gate
  with a clear message, so I notice before pushing instead of assuming the check
  passed.
- As a maintainer, I want to bump the version in one place and have the nightly
  image rebuild verify it from upstream, so a refresh is deliberate and not
  hidden by a published cache.
- As a developer, I want the rationale for the pin recorded in contributor docs,
  so I understand why the checks require Go without a second copy of the version.
- As a reviewer, I want the module and its dependency checksum file present in
  the checkout, so future Go tooling has an explicit dependency record.

## Acceptance criteria (BDD)

```gherkin
Scenario: one recorded version drives every check
  Given one Go version is recorded in the checkout
  When I run the local gate, CI and the isolated check
  Then each one uses that same version
  And no check carries a second, independently chosen Go version

Scenario: a developer machine without Go fails the gate clearly
  Given a machine with no Go toolchain installed
  When I run the local gate
  Then it fails
  And the failure names the required version and where to obtain it

Scenario: a wrong local toolchain fails the gate clearly
  Given a local Go toolchain that differs from the recorded version
  When I run the local gate
  Then it fails
  And the failure shows the expected and the actual version

Scenario: the module and checksum record exist in a fresh checkout
  Given a fresh checkout with no Go tooling installed
  When I inspect the repository
  Then a Go module is declared
  And a dependency checksum file is present
  And the checksum file holds no entries until a dependency is added

Scenario: CI uses the recorded version
  Given a CI run on a change that does not touch the version record
  When the static job starts
  Then it provisions the recorded Go version
  And its checks report that version

Scenario: the isolated check uses the pinned toolchain
  Given a checkout that records a Go version
  When the isolated test image is built
  Then the image contains that Go version
  And the artifact is verified before it is installed
  And the full static suite runs with the pinned version available

Scenario: a version bump is refreshed through the nightly check
  Given the recorded version has been bumped on the main development branch
  When the nightly image job runs
  Then it rebuilds without using the published cache
  And the full suite runs against the rebuilt image
  And a subsequent isolated check reports the new version

Scenario: the full gate stays green
  Given the pinned toolchain is present
  When I run the full test gate
  Then every existing tier passes
  And no check is skipped to accommodate a missing Go toolchain

Scenario: the installed workstation is unchanged
  Given a fresh workstation install from this repository
  When the install steps finish
  Then no Go toolchain is installed on the target machine
  And no existing install behavior has changed
```

## Constraints

- [ ] One source of truth per environment fact: the version is recorded once
      (constitution).
- [ ] Any downloaded toolchain artifact has its integrity checked before use
      (constitution, preferred).
- [ ] The development toolchain never becomes a dependency of the installed
      workstation (`docs/development-direction.md`).
- [ ] A missing tool fails closed; no check is weakened or skipped because Go
      is absent.
- [ ] Local checks stay hermetic: they make no network request and run no
      system-mutating install.
- [ ] The full test gate stays green.
- [ ] Documentation changes land in the same change as the behavior.
- [ ] Out of scope: changing `provision/` or what it installs, building a CLI,
      migrating existing tooling, adding a dev container or a version manager,
      and adding Go source or dependencies.

## Assumptions

- `go1.27.4` is the latest stable Go release as of 2026-11-29, with published
  linux-amd64 SHA-256 `7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840`.
  Source: `https://go.dev/dl/?mode=json`, fetched 2026-11-29. Verification:
  implementation uses the published checksum and the nightly build re-fetches
  the artifact.
- `actions/setup-go` reads the `toolchain` directive from `go.mod` through
  `go-version-file`. Source: Context7 `/actions/setup-go` docs, queried
  2026-11-29. Verification: first CI static run reports the pinned version.
- An empty `go.sum` is valid for a module with no dependencies. Source: Context7
  `/golang/website` module reference, queried 2026-11-29. Verification:
  `go mod tidy` during implementation leaves it unchanged.
- Go verifies toolchain downloads through its checksum database rather than
  `go.sum`. Source: `https://go.dev/doc/toolchain`, fetched 2026-11-29.
  Verification: toolchain provisioning succeeds in CI and Docker without
  toolchain entries in `go.sum`.
