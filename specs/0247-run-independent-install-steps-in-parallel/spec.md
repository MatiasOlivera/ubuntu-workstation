# spec.md - `0247-run-independent-install-steps-in-parallel`

## Context

Issue [#247](https://github.com/MatiasOlivera/ubuntu-workstation/issues/247)
originally asked to migrate the provision scripts from Bash to Go so installs
could run in parallel. That migration is complete (#227, ADR 0035), along with
resumable step progress (#206, ADR 0039) and parent-linked step and child spans
(#284). The remaining work is how the Install process executes its declared
Steps.

Recorded end-to-end runs show that step durations sum to the whole phase
duration (for example 587.4s of steps in a 587.6s install phase in run
`20261228T214824Z`), so nothing overlaps today. Child spans from run
`20261212T235405Z` show that time is split across independent downloads and
package managers that serialize on shared machine facilities. The domain now
names a [Step](../../docs/domain/step.md) and a
[Wave](../../docs/domain/wave.md), and states that a step's serialized resource
is determined by its install method rather than declared separately.

Letting independent Steps progress together should shorten setup without
changing the installed workstation state or its conformance verdict.

## User stories

- As the workstation owner, I want independent install steps to progress
  together, so a fresh install finishes sooner.
- As the workstation owner, I want steps that use the same serialized machine
  facility to wait for one another, so package-manager state is never corrupted.
- As the workstation owner, I want declared dependencies between steps to hold
  (repositories before an index update, installation before configuration, and
  the conformance observation last), so the resulting state is reproducible.
- As the workstation owner, I want progress, resume, failure reporting and
  advisory policy to stay accurate when steps overlap, so a failed setup is
  still reported honestly and a rerun does no completed work twice.
- As the workstation owner, I want step timing to live in the observability
  spans only, so console output is not a second, redundant timing source.

## Acceptance criteria (BDD)

```gherkin
Scenario: Independent steps progress together
  Given an install phase with declared steps that have no dependency on one another
  When setup runs
  Then the phase finishes in less wall-clock time than the sum of those steps' durations
  And every executed step has its own recorded span with its duration

Scenario: Steps sharing a serialized facility do not overlap
  Given several declared steps whose install methods require the same serialized machine facility
  When setup runs
  Then only one installation using that facility is in progress at any moment
  And every step reaches its declared installed state

Scenario: Downloads of mixed steps overlap serialized installs
  Given a step that downloads and verifies an artifact before installing it through a serialized machine facility
  When setup runs
  Then its download and verification progress while another installation using that facility is in progress
  And only its installation waits for the serialized facility

Scenario: Declared dependencies still hold
  Given repository registrations, a package index update, installations and configuration steps
  When setup runs
  Then all registrations finish before the index update
  And the index update finishes before installations that use it
  And each configuration step finishes after its installation
  And the conformance report runs last

Scenario: Rerun resumes accurately after an overlapping failure
  Given an earlier run where overlapping steps included one failure
  When setup runs again
  Then steps recorded as successful are skipped
  And the failed step and any unattempted steps are executed
  And the conformance report is printed

Scenario: Collect-all-failures and advisory policy are preserved
  Given overlapping steps where one non-advisory step fails and an advisory step fails
  When setup runs with the default failure policy
  Then the remaining independent steps are still attempted
  And the non-advisory failure is named with its status and makes the run exit nonzero
  And the advisory failure does not make the run exit nonzero
  And the final summary counts only non-advisory failures

Scenario: Fail-fast stops dependent work
  Given overlapping steps and fail-fast requested
  When a non-advisory step fails
  Then no step that depends on later work starts
  And setup exits nonzero

Scenario: Step timing is reported only in observability records
  Given an install or post-install run with step spans recorded
  When setup prints its progress
  Then each step's outcome and failure diagnostic is still reported
  And no per-step elapsed-time timing line is printed
  And each executed step has its own span carrying duration and parent-linked child spans

Scenario: An already-converged machine stays unchanged
  Given every step of a phase succeeded in an earlier run
  When setup runs again
  Then no already-completed installation or configuration work is repeated
  And the conformance report is printed

Scenario: Measured improvement is recorded
  Given comparable recorded end-to-end runs before and after the change
  When the wall-clock times are compared
  Then a reduction is observed and recorded with the evidence used
  And the full verification gate stays green

Scenario: Concurrency bound experiment on a larger machine
  Given a virtual machine with substantially more memory and CPUs than the declared test virtual machine
  When setup runs with no limit on simultaneous independent steps
  Then wall-clock time and peak memory are recorded alongside the bounded default
  And the result informs whether the default bound should change
```

## Constraints

- [ ] Rerun-safe convergence and one source of truth per environment fact
      (`specs/constitution.md`): a serialized facility follows from the step's
      install method, not from a second per-step declaration.
- [ ] Integrity checks before installation and bounded download retries
      remain unchanged (ADR 0007, ADR 0008, ADR 0026, ADR 0030).
- [ ] Per-step durable progress in the user-owned SQLite store stays scoped to
      the OS instance (ADR 0039); `report` always runs and
      `register_flathub` still establishes `FLATHUB_AVAILABLE` for later steps.
- [ ] A serialized machine facility is required only while installing, not
      while downloading or verifying an artifact, so downloads of mixed steps
      still overlap serialized installations.
- [ ] At most four independent steps progress together by default, bounding
      in-memory artifacts and bandwidth on the declared 4 GB test virtual
      machine; an experiment with no bound on a larger virtual machine is
      recorded separately at the end of the work.
- [ ] Per-step `[+Ns] <label>` console timing lines are removed; `FAILED:`
      diagnostics, the failed-step summary and phase-level gate timings remain.
- [ ] No development toolchain or new runtime is added to the installed
      workstation (ADR 0035, `docs/development-direction.md`).
- [ ] Coalescing several package-manager calls into one transaction is out of
      scope and tracked separately if post-change measurement justifies it;
      also out of scope: changing installed applications or configuration,
      changing the dependency closure before the phase, and adopting new
      Grafana stack tools (ADR 0012, #193).

## Assumptions

- Warm-cache step durations from recorded runs
  (`~/.local/share/ubuntu-workstation/observability/20261228T214824Z-71045`,
  `20261227T074152Z-1112771`, `20261227T060130Z-865586`) and child-span
  attribution (`20261212T235405Z-391386`) give a modeled 45–61% wall-clock
  reduction when independent steps overlap. Verify with one post-change e2e run,
  since the model assumes step durations do not inflate under contention.
- Package managers serialize on the machine's own locks, so steps sharing an
  install method must not run at the same time. Verify on the post-change e2e
  run that no lock-wait failures appear.
- A cap of four simultaneous independent steps avoids memory and bandwidth
  saturation on the 4 GB test virtual machine. On the recorded runs, removing
  the cap adds about 1% on the highest-variance run and nothing on the typical
  runs, while `appFetch` holds each whole artifact in memory (recorded
  `bytes_net_approx` reaches ~984 MB on `install_anythingllm` and ~353 MB on
  `install_fonts`). Verify that post-change step durations do not inflate
  compared with the recorded baseline, and record a separate unbounded
  experiment on a larger virtual machine.
