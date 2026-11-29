# 207-adopt-a-shell-test-runner-for-functional-tests

## Context

Issue #207 asks for one test runner for the shell functional tests and migration
of the existing checks onto it, while keeping discovery through the single test
facade. Today `tests/test.sh` finds every `*-test.sh` under `tests/` and runs
each as a standalone Bash process. All 46 scripts reimplement their own
pass/fail counters, temporary directories, cleanup traps and stubs; assertions
and fixtures vary in style, so a failing check is hard to read and each new
check repeats the same harness.

The recorded development direction defers "a shell test runner replacing flat
Bash test scripts" but also rejects "a new test framework" as a dependency
without a demonstrated problem. This change is the deliberate decision to adopt
one and must leave the direction coherent with it.

Decisions settled with the repository owner:

- Runner: bats-core.
- Functional test files are renamed to `*.bats`.
- The runner is declared in the repository's test toolchain and CI, not assumed
  to be present on a developer host.

## User stories

- As the owner, I want every functional check expressed with the same assertion
  vocabulary so a failure reads consistently.
- As the owner, I want each check isolated from the others so a leaked variable
  or trap cannot mask a failure.
- As a contributor, I want to run one functional test file with a documented
  command and see each named case reported.
- As CI, I want the test toolchain declared in the repository so a fresh
  checkout runs the same gate as a developer machine.
- As a reviewer, I want documentation that matches how tests are discovered and
  run.

## Acceptance criteria (BDD)

```gherkin
Scenario: Every existing functional check still runs
  Given a trusted checkout with the declared test toolchain available
  When the owner runs the full documented test gate
  Then every functional check that existed before this change is executed
  And each check reports its individual named cases
  And the gate exits successfully only when all cases pass

Scenario: A failing functional check fails the gate
  Given a functional check whose assertion does not hold
  When the owner runs the full documented test gate
  Then the failing case is named in the output
  And the gate exits with a failure status

Scenario: Checks are isolated from each other
  Given two cases in one functional file where the first changes shell state
  When that file is run
  Then the second case observes the same clean starting state as the first

Scenario: A single functional file can be checked on its own
  Given a contributor changing one functional test
  When they run the documented scoped check for that file
  Then only that file's cases run and each result is reported

Scenario: Fresh environments get the runner without host installation
  Given a fresh checkout with only the documented container tooling on the host
  When the isolated documented check is run
  Then the test runner is present and all functional checks run

Scenario: Setup behavior and Python tests are unchanged
  Given no setup, dotfile or Python unit test files changed by this work
  When the full gate runs
  Then installed applications and setup behavior are unchanged
  And the Python unit tests still pass through their existing invocation

Scenario: Documentation matches the gate
  Given the renamed functional tests and the declared runner
  When a contributor reads the test documentation and development direction
  Then discovery, naming, required tools and the recorded decision agree with
  the gate
```

## Constraints

- [ ] Discovery stays through the single test facade; no second entry point for
      the functional tier.
- [ ] Functional checks stay hermetic: stubbed network and system commands,
      per-case temporary state, no system-mutating setup scripts on the host.
- [ ] Setup behavior, installed applications and Python unit tests are untouched.
- [ ] The gate stays fail-closed: any failing case makes the facade exit nonzero.
- [ ] All 46 existing functional files are renamed to `*.bats` and keep their
      existing assertion cases.
- [ ] The runner is declared in the container test toolchain and CI rather than
      assumed present on a developer machine.

## Assumptions

- The facade currently discovers 46 functional scripts (`find tests -name
  '*-test.sh'`; counted in this checkout). Verification: rerun the count after
  the rename and compare the per-file case inventories.
- bats-core v1.14.0 is the current upstream release (GitHub releases,
  2026-07-21) and Ubuntu 26.04 provides `bats` 1.13.0 in universe
  (packages.ubuntu.com/resolute/bats). Verification: `bats --version` in the
  test image and in CI.
- Bats runs each test case in a separate process (bats-core writing-tests
  documentation). Verification: one case mutates shell state and a second case
  observes a clean state.
- The isolated check is built from the checkout in CI (`tests/Dockerfile`,
  `tests/compose.yml`, `.github/workflows/test.yml`). Verification: run the
  compose command from this checkout.
