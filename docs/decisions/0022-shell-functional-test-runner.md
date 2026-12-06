# Shell functional test runner

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-11-29

## Context and Problem Statement

The shell functional tests are standalone scripts discovered by the test
facade. Each script reimplements its own pass/fail counting, temporary
directories, cleanup and stubs, so assertions and fixtures drift in style and
a failure is hard to read. The development direction defers a shell test
runner while also rejecting a new test framework as an unjustified dependency.
Issue #207 is the deliberate decision to adopt one; the direction must say so
without reopening the rest of its verification choices.

Feature fit was assessed first, on 2026-11-29, against what these tests need:
named cases with one assertion vocabulary, isolation between cases, fixture
lifecycle hooks, a built-in way to assert command status and output, and a
runner available from the declared toolchain. Adoption was checked only as a
secondary signal: bats-core has 6,376 GitHub stars and ~2.7M monthly npm
downloads, against shunit2 1,740, shellspec 1,409, sharness 395 and shpec 383
stars. Stars measure visibility, not suitability.

## Decision Drivers

- Named cases with a consistent assertion vocabulary across all checks.
- Isolation between cases so leaked shell state cannot hide a failure.
- Fixture lifecycle hooks for temporary directories and stubbed commands.
- A built-in command helper for status and output assertions, replacing
  hand-rolled capture of stdout, stderr and exit codes.
- Hermetic checks: no live network and no system-mutating setup on the host.
- A runner that is available in the declared development toolchain and
  identical in local isolated checks and CI.
- Active maintenance and a low ongoing maintenance burden.
- No change to install-time behavior, installed applications or the Python
  unit tests.

## Considered Options

| Option | Feature fit | Cost |
| ------ | ----------- | ---- |
| bats-core | Won: named `@test` cases, a built-in `run` helper for status and output, per-case process isolation, provision/teardown hooks at case, file and suite level, TAP and JUnit output, name/tag filters. Bash-only, which matches these Bash tests. Bash 3.2+ and a distro package. | One declared development dependency and a one-time migration of every functional check |
| shunit2 | Lost: xUnit `test*` functions with `assertEquals`/`assertTrue`/`assertContains` and lifecycle hooks, but cases run in one shell, so state can leak; JUnit XML output is still unreleased. Runs on Bourne shells, a fit advantage this repo does not need. | No dependency install, but dormant releases and manual fixture resets |
| shellspec | Lost: the richest feature set — BDD `Describe`/`It`, matchers, command and function mocks, parameterized tests, parallel execution, coverage and TAP/JUnit output — across POSIX shells. More capability than these black-box Bash checks need. | Another tool to declare and maintain, a different syntax to learn, and no fit advantage for these checks |
| sharness / shpec | Lost: sharness gives TAP and a sandboxed HOME per test; shpec is a small BDD library. Neither adds a capability the chosen runner lacks. | Vendoring or a small ecosystem, and a bespoke migration |
| Home-grown harness | Lost: no new dependency, but the repository would own the framework and keep hand-written assertions. | Ongoing maintenance for no new capability |
| Keep flat Bash scripts | Lost: this is the current problem and the issue asks for a runner. | Continued drift in assertion style and repeated harness code |

## Decision Outcome

Chosen option: **bats-core**, because its case isolation, fixture hooks and
built-in command-result helper directly replace the hand-written harness in
these tests. Its TAP output, name filtering and distro availability fit the
existing gate. Ecosystem adoption corroborates the choice but did not decide
it.

The runner becomes part of the declared development toolchain: it is available
in the isolated check and in CI, and its absence is reported rather than
silently skipping functional checks. This decision supersedes the blanket
rejection of a new test framework in the development direction for the
functional-test case; the direction states that exception in prose. No
install-time behavior changes.

### Positive Consequences

- Named cases and consistent failures, easier to review and debug.
- Case isolation reduces contamination between checks.
- One helper covers command status and output assertions instead of repeated
  capture code.
- Upstream maintenance is current rather than dormant.
- A declared toolchain makes a fresh checkout behave like a developer machine.

### Negative Consequences

- A new development dependency must be declared and refreshed over time.
- Every existing functional check must be migrated once.
- Bash-only: a future POSIX-shell test suite would need a separate runner.
- Host runs need the runner installed, or must use the isolated environment.
- Isolation can expose shared state that earlier sequential checks relied on,
  requiring fixture resets during migration.
