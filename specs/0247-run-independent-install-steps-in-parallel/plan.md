# plan.md - `0247-run-independent-install-steps-in-parallel`

## Architecture

The change stays inside the Go install-time layer. No CLI command, manifest,
installed application or configuration contract changes.

### Wave scheduling in `phase`

`Step` in `workstation/internal/phase/phase.go` gains two declarative fields:
`Barrier bool` (run alone after every in-flight step finishes) and
`After string` (label of another step that must complete first). The declared
order of `InstallSteps()` and `PostInstallSteps()` stays unchanged; only these
ordering edges are added:

- Barriers: `register_flathub` (sets process-wide `FLATHUB_AVAILABLE`),
  `apt_update`, `apply_git_identity`, `apply_dotfiles`,
  `apply_credential_sync`, `report` in `InstallSteps()`; `apt_update`,
  `apt_upgrade`, `report` in `PostInstallSteps()`.
- `After` edges: `apply_handy`, `apply_deja_vu`, `apply_zsh`, `apply_ghostty`
  after their matching `install_*` steps in `InstallSteps()`; `apply_fnm`
  after `install_fnm` in `PostInstallSteps()`.

`phase.Run` walks steps in declared order:

1. A barrier step waits for the current wave (`sync.WaitGroup.Wait()`) and then
   runs alone with the existing skip/resume, span and failure handling.
2. Every other step starts in a goroutine (`sync.WaitGroup.Add` before launch,
   `Done` deferred), waits on its `After` completion channel if set, then
   acquires a 4-slot buffered-channel semaphore before calling `step.Run` and
   releases it via `defer`. At most four steps execute at once; waiting
   goroutines hold no semaphore slot.
3. Each step keeps its own `observability.StepBegin` context, `StepEnd` span,
   `progressStore.shouldSkip` check and `recordStep` outcome, plus `Advisory`
   and `FailFast` handling. `startKeepalive` continues to run once per phase.
4. Per-step outcome lines are stored by declared index and flushed in declared
   order at each barrier and at phase end; `[+%ds] <label>` lines are removed,
   while `FAILED: <label> (status n)`, `%d step(s) failed`, phase status and
   exit code stay. On `FailFast`, a derived `context.WithCancel` cancels
   in-flight steps and `Run` waits for `wg.Wait()` before returning so no
   goroutine outlives the phase.
5. `progressStore.recordStep` is guarded by a `sync.Mutex` because all
   concurrent step goroutines share one store; a `PRAGMA busy_timeout = 5000`
   protects reads while a run is active. Store failures still warn and continue.

### Serialized install methods

`observability.CommandResource(args []string) string` extends the existing
`classifyCommand` switch to return the serialized resource of a command
(`apt`, `flatpak`, `snap`, or empty). This keeps command-to-method
classification in one place and derives the resource from the declared install
method rather than duplicating a per-step lock field.

`phase.NewResourceLocker()` holds a one-slot channel per serialized resource
and exposes `Acquire(ctx, resource) (release func(), err error)`, which selects
between the slot and `ctx.Done()`. Releasing happens via `defer`, so every exit
path frees the slot.

`capability.Registry.WithCommandLock` wraps `AppDeps.Run` (the single execution
seam `appExec` in `workstation/internal/capability/application.go`) using the
existing `WithRunner`/`WithFetch` function-field pattern: when a command has a
serialized resource, it acquires the corresponding lock around that command
only; all other commands (including Go downloads and integrity verification)
run without waiting. This gives downloads in mixed steps such as `handy` and
`orca` full overlap while only `sudo apt install` serializes.

`command.runPhase` creates one locker per phase invocation, passes it to
`registry.WithCommandLock`, and wraps `phase.Config.Run` (`runPhaseCommand`)
with the same locker so `apt_update` and `apt_upgrade` share the `apt` slot.
`phase` itself does not depend on `capability`.

### Verification and docs

- `workstation/internal/phase/phase_test.go`: table-driven tests for wave
  overlap, cap of four, barrier and `After` ordering, collect-all-failures,
  advisory policy, `FailFast`, resume with concurrent `recordStep`, absence of
  `[+Ns]` lines, and per-step spans.
- `workstation/internal/capability/observability_test.go`: table-driven test
  for `WithCommandLock` classification and release on error.
- `workstation/internal/observability/observability_test.go`: table-driven test
  for `CommandResource`.
- Local `go test -race ./workstation/internal/phase` verifies no data races.
- Update the specs whose constraints fix sequential order or `[+Ns]` output:
  `specs/0206-make-installation-resumable-from-the-last-successful-step/spec.md`,
  `specs/077-e2e-observability/spec.md`, `specs/030-surface-failed-install-steps/spec.md`
  and `plan.md`, `specs/110-one-e2e-run-per-vm/spec.md`,
  `specs/078-speed-up-e2e-verification/spec.md`.

## Data models

No persisted schema change: the four SQLite tables in
`workstation/internal/phase/progress.go` stay as they are. `Step` and
`progressStore` gain in-memory fields only (`Barrier`, `After`, `mu`). The
SQLite store gains a `busy_timeout` pragma at open time; `PrintProgress` and
`uw progress` output stay unchanged.

## API contracts

- CLI: `uw install`, `uw post-install`, `uw progress`, `uw report` keep their
  arguments and exit codes.
- Console: per-step `[+Ns] <label>` lines disappear; `FAILED:` diagnostics,
  the failed-step count and phase-level gate timings remain, in declared step
  order.
- Observability: one step span per executed step with `start_ns`, `end_ns`,
  `duration_ms`, `status`, `log_ref` and parent-linked download /
  package-manager child spans, unchanged in shape. `bytes_net_approx` on step
  spans is approximate while steps overlap (recorded in ADR 0041).
- Progress: one `step_result` per step and run with `ok`, `failed`,
  `advisory_failed` or `skipped`; resumption and `UW_RESET_STEPS=1` unchanged.

Acceptance scenario mapping: wave overlap and cap → "Independent steps
progress together"; resource locker → "Steps sharing a serialized facility do
not overlap" and "Downloads of mixed steps overlap serialized installs";
barriers and `After` → "Declared dependencies still hold"; `progressStore` →
"Rerun resumes accurately after an overlapping failure"; `errors.Join` and
`Advisory`/`FailFast` → "Collect-all-failures and advisory policy are
preserved" and "Fail-fast stops dependent work"; console and spans → "Step
timing is reported only in observability records"; all e2e scenarios →
"Measured improvement is recorded" and "Concurrency bound experiment on a
larger machine".

## Decisions

- [ADR 0041 — Install step concurrency](../../docs/decisions/0041-install-step-concurrency.md):
  bounded concurrent steps with serialization per install method; unbounded
  concurrency deferred to a larger-machine experiment; coalescing deferred.
  Builds on [ADR 0034](../../docs/decisions/0034-cold-install-package-cache.md)
  (package managers serialize), [ADR 0039](../../docs/decisions/0039-install-progress-persistence.md)
  (concurrent progress writes) and [ADR 0035](../../docs/decisions/0035-install-phase-implementation-ownership.md)
  (Go owns phases and capabilities).

## Risks

- **Real contention may inflate step durations.** The 45–61% modeled reduction
  assumes durations stay constant under overlap. Mitigation: one post-change
  warm-cache e2e run compared against the recorded resource-class breakdown.
- **Head-of-line blocking with the shared 4-slot cap.** A step waiting on an
  apt/flatpak/snap slot holds one of the four slots. On the current step order
  the modeled makespan matches dedicated per-method lanes (229.6s vs 229.5s on
  `20261228T214824Z`); if future step ordering clusters serialized steps,
  switch to dedicated lanes.
- **SQLite `SQLITE_BUSY` under concurrent writes.** Mitigation:
  `progressStore.mu`, `busy_timeout`, and the existing warn-and-continue on
  store errors.
- **Process-global `FLATHUB_AVAILABLE`.** `flathubStep` calls `os.Setenv`;
  keeping `register_flathub` a barrier prevents a race with readers.
- **Approximate `bytes_net_approx`.** `Recorder.NetBytes()` is a host-global
  counter; parallel steps share its delta, so per-step byte attribution is
  approximate while step duration and child spans remain accurate.
- **Pre-existing `FAIL_FAST` wiring gap.** `Config.FailFast` is set only in
  tests today, not from the `FAIL_FAST` environment variable. Fixing that is
  out of scope here; `FailFast` cancellation is still tested directly.
- **Larger-machine unbounded experiment.** Manual, outside the automated gate;
  its measurement is recorded when performed.

## Assumptions

- Recorded warm-cache step durations and child-span attribution support the
  modeled improvement. Sources:
  `~/.local/share/ubuntu-workstation/observability/20261228T214824Z-71045/install/spans.jsonl`
  (587.6s phase, 587.4s step sum),
  `20261227T074152Z-1112771/install/spans.jsonl` (511.1s),
  `20261227T060130Z-865586/install/spans.jsonl` (620.7s), and
  `20261212T235405Z-391386/install/spans.jsonl` (download/package-manager
  child spans). Verify with one post-change e2e run.
- Package managers serialize on the machine's own locks, so one slot per
  serialized method is sufficient. Verify no lock-wait failures on the
  post-change e2e run.
- `go test -race` runs in the declared Docker image (which declares `gcc` and
  `libc6-dev`) and therefore in CI via `tests/go-test.sh`.

## Measurement

Post-change warm-cache e2e run `20270101T004632Z-167314` (2 CPUs, 4 GB RAM
Multipass VM, static gate green, `Defined state: PRESENT (59/59)`):

| Measure | Recorded baseline | Post-change |
| --- | ---: | ---: |
| Install phase wall-clock | 511.1s / 587.6s / 620.7s | 528.7s |
| Sum of step durations | ≈ phase duration (sequential) | 1776.7s (max 4 concurrent) |
| Step / child spans | 64 / 0 (pre-#284) | 64 / 71 (41 download, 30 package-manager) |

No two package-manager child spans for the same resource overlap, confirming
serialization. However, step durations inflated under contention on the small
VM: package-manager child spans sum to 607.6s (baseline ~329s) and download
child spans to 265.2s, so the modeled 45–61% reduction did not materialize.
The run is 10% faster than the most recent baseline (587.6s) and 15% faster
than the median (620.7s), but 3.5% slower than the fastest recorded baseline
(511.1s). This motivates the larger-machine experiment in task 13 and keeping
package-manager coalescing as a separate follow-up.

### Larger-machine unbounded experiment

Two fresh `26.04` virtual machines with 8 CPUs and 16 GB RAM, identical except
for the step concurrency bound, running `uw install` under `/usr/bin/time -v`
(no apt-cacher-ng proxy, so comparable to each other rather than to the
proxy-backed baselines):

| Variant | Wall-clock | Peak RSS | Max concurrent steps |
| --- | ---: | ---: | ---: |
| Bounded (4) | 551.94s | 2746212 KB (~2.62 GiB) | 4 |
| Unbounded (64) | 565.15s | 2399500 KB (~2.29 GiB) | 36 |

Unbounded concurrency was slightly slower and did not raise peak memory;
bandwidth and package-manager serialization dominate even with more hardware.
The cap of four stays as the default, and coalescing package-manager calls
remains the next optimization candidate.

### Cold run on the 4 CPU / 8 GB default VM

`E2E_APT_CACHE=0 ./tests/test.sh --vm` (no apt proxy, fresh 4 CPU / 8 GB VM,
record `20270101T045042Z-716388`, static gate including `go test -race` green,
`Defined state: PRESENT (59/59)`):

| Measure | Result |
| --- | ---: |
| Install phase span | 397.9s |
| Sum of step durations | 1285.2s (max 4 concurrent) |
| Harness install phase / total | 541s / 600s |
| Package-manager / download child spans | 446.8s / 219.1s |

For context only, spec 078 recorded a single clean 4 CPU / 8 G install of 520s
and ADR 0034 recorded ~681s for a cold 2 CPU / 4 G install; neither shares both
the hardware and the no-cache conditions of this run, so they are not strict
before/after pairs.

### Strict before/after on 4 CPU / 8 GB with warm apt cache

Two fresh VMs with identical hardware and the same host apt-cacher-ng cache,
one on the pre-change tip `f6c813e` and one on this branch, both green
(`Defined state: PRESENT (59/59)`):

| Measure | Sequential (`f6c813e`) | Parallel (cap 4) | Ratio |
| --- | ---: | ---: | ---: |
| Install phase span | 580.7s | 300.1s | 1.93x faster (−48.3%) |
| Harness install phase | 737s | 377s | 1.96x faster (−48.8%) |
| Full e2e total | 783s | 430s | 1.82x faster (−45.1%) |
| Sum of step durations | 580.4s (max 1 concurrent) | 1075.7s (max 4) | 1.85x more work in flight |
| Package-manager child spans | 433.9s | 427.6s | ~unchanged |
| Download child spans | 67.6s | 172.5s | 2.55x (overlapped) |

On this hardware package-manager time did not inflate under overlap, while
download step durations grew from bandwidth contention yet overlapped enough
to nearly halve the install phase. The measured 48.3% reduction falls within
the 45–61% modeled range from the recorded historical spans.
