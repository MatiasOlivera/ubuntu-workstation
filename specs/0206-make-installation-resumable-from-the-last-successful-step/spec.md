# spec.md - `0206-make-installation-resumable-from-the-last-successful-step`

## Context

Issue [#206](https://github.com/MatiasOlivera/ubuntu-workstation/issues/206)
asks that a re-run continue from the last successful install step instead of
repeating completed work. The Go CLI (`workstation/internal/command`,
`workstation/internal/phase`) runs the ordered install and post-install steps,
and capabilities already avoid reinstalling applications that are present. The
phase runner itself, however, keeps no record of which steps succeeded: on a
re-run it repeats repository key downloads, apt-source rewrites, flathub
network probes and `apt update`, and it re-invokes every capability guard.

Because the runner intentionally collects failures instead of stopping at the
first one (spec 030), a single "last successful step" checkpoint would land
after a failed step and never retry it. Completion must therefore be tracked
per step: a re-run skips steps already recorded as successful and repeats the
ones that failed or never ran.

The owner also decided that `uw install` should converge both a fresh Ubuntu
install and an already-installed Ubuntu, like an idempotent configuration tool,
while keeping the fresh-install guarantee even when `/home` is preserved across
an OS reinstall. The current wording in `specs/constitution.md`, `AGENTS.md`
and `README.md` describes fresh install only and must be updated to match.

## User stories

- As the workstation owner, I want a failed install to resume at the steps that
  did not succeed, so I do not wait for work that already completed.
- As the workstation owner, I want to run `./uw install` on a machine that is
  already set up or partially set up, so it converges toward the declared state
  without redoing completed work.
- As the workstation owner, I want a fresh Ubuntu install to install everything
  even if my home directory was preserved from a previous install, so the new
  machine ends up in the defined workstation state.
- As the workstation owner, I want a way to force all steps to run again, so I
  can recover if recorded progress no longer matches the machine.
- As the workstation owner, I want each setup run to be identifiable and its
  step outcomes attributed to that run, so I can tell how many times setup ran
  and which steps passed, failed or were skipped in each run.
- As the workstation owner, I want the conformance report on every run, so I can
  see the resulting state after a resumed or converged run.

## Acceptance criteria (BDD)

```gherkin
Scenario: A fresh install installs everything
  Given no install progress has been recorded for this operating system
  When setup runs for the first time
  Then every declared step is executed, respecting its declared dependencies
  And the conformance report is printed

Scenario: A re-run after failure resumes from the incomplete steps
  Given an earlier run completed several steps and failed at a later step
  When setup runs again
  Then every step that succeeded in the earlier run is skipped
  And the step that failed is executed again
  And any step that never ran is executed
  And the conformance report is printed

Scenario: A converged machine skips completed work
  Given every step of the phase succeeded in an earlier run
  When setup runs again without changes
  Then no install or configuration step is executed again
  And the conformance report is printed

Scenario: An already-installed Ubuntu converges toward the declared state
  Given Ubuntu is already installed with some of the declared applications present
  When setup runs
  Then steps already recorded as successful are skipped
  And remaining steps leave already-installed applications alone
  And missing declared applications are installed

Scenario: Reinstalling Ubuntu while keeping the home directory installs everything
  Given a previous operating system recorded completed install steps in the preserved home directory
  And Ubuntu has since been reinstalled
  When setup runs on the new operating system
  Then no step from the previous operating system is skipped
  And every declared step is executed

Scenario: A failed step is never treated as complete
  Given a step fails during setup
  When setup runs again after the underlying problem is fixed
  Then that step is executed again
  And the phase succeeds

Scenario: An advisory failure does not fail setup and is not recorded as complete
  Given an advisory step fails
  When setup finishes
  Then the phase succeeds without counting the advisory failure
  And the advisory step is attempted again on the next run

Scenario: The owner can force a full re-run
  Given a phase has recorded completed steps
  When the owner requests a reset and runs setup
  Then every declared step is executed again

Scenario: Each run is identifiable and records its own step outcomes
  Given setup has already been run once
  When setup runs a second time
  Then the progress record contains two distinct run identifiers for the phase
  And each step's outcome in each run is attributed to that run's identifier
  And steps repeated or skipped in the second run are distinguishable from steps that passed in the first

Scenario: Progress storage is unavailable
  Given progress cannot be written to the local store during an otherwise successful step
  When setup runs
  Then the step still succeeds and setup reports a diagnostic
  And that step is repeated on the next run

Scenario: The full test gate stays green
  Given the changed checkout
  When the full test gate runs
  Then all static, functional and Go checks pass
```

## Constraints

- [ ] Durable progress lives in a local, user-owned SQLite database under
      `$XDG_STATE_HOME` (default `$HOME/.local/state`); no service process, no
      root or sudo required to read or write it.
- [ ] Progress is scoped to the OS instance using a keyed hash of the machine
      identifier; the raw machine identifier is not written into the store.
- [ ] Declared step dependencies, `FAILED:` diagnostics, the failed-step
      summary, advisory policy and the default collect-all-failures policy from
      spec 030 stay unchanged. Per-step `[+Ns] <label>` timing lines are removed
      from the Go phase runner; step durations live in observability spans
      (spec 0247).
- [ ] `register_flathub` still establishes `FLATHUB_AVAILABLE` for later steps
      when it runs.
- [ ] The `report` step always runs, including on a fully converged rerun.
- [ ] Every phase invocation gets a distinct run identifier, with per-step
      outcomes (passed, failed, advisory-failed, skipped) attributed to that run;
      history is append-only and is the source of truth for resumption.
- [ ] `UW_RESET_STEPS=1` ignores prior outcomes for one run without erasing the
      run history.
- [ ] A failure to record progress warns and continues; it never turns a
      successful step into a failed one.
- [ ] `specs/constitution.md`, `AGENTS.md` and `README.md` are updated so the
      stated scope covers convergence on an already-installed Ubuntu, while OS
      release upgrades and other people's environments stay out of scope.
- [ ] Out of scope: changing `dependencyInstall`, OS release upgrades, parallel
      install execution (#247), a shared artifact download cache (#246), and
      restoring child spans in e2e records (#284).

## Assumptions

- `/etc/machine-id` is present on Ubuntu and changes across OS installations
  (source: [machine-id(5)](https://man7.org/linux/man-pages/man5/machine-id.5.html)).
  Verify with a test that switches the machine identifier source and checks
  that no prior step is skipped.
- `$XDG_STATE_HOME` / `$HOME/.local/state` is user-writable and persists between
  runs (source: [XDG Base Directory Specification v0.8](https://specifications.freedesktop.org/basedir-spec/latest/)).
  Verify in the fresh Multipass VM e2e run.
- A Go SQLite driver can keep the CLI a standalone binary without a runtime or
  cgo dependency (source: `docs/development-direction.md:12`; driver choice to
  verify in plan/implementation via `go test ./...` and the release build).
