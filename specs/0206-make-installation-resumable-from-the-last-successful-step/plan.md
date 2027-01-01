# plan.md - `0206-make-installation-resumable-from-the-last-successful-step`

## Architecture

The change stays in the Go phase runner (`workstation/internal/phase`).
`phase.Run` (`phase.go:205`) already owns step ordering, timing, diagnostics,
failure policy and observability spans, and is called for both phases by
`runPhase` (`workstation/internal/command/command.go:419`). No CLI command or
`command.Context` change is needed.

A new file in `phase` owns a small SQLite-backed progress store:

1. Derive a stable, OS-instance-scoped state directory under `$XDG_STATE_HOME`
   (default `$HOME/.local/state`, following `application_resolved.go:411`).
   The scope is a keyed SHA-256 hash of `/etc/machine-id`, never the raw ID; an
   unreadable ID falls back to a fixed "unknown" scope. `Config.StateDir`
   overrides the derived directory for hermetic tests.
2. Open the SQLite database, create the four tables if absent, upsert the
   declared `phase` and its `step` rows (keyed by `(phase_id, label)` with
   `ordinal`), and insert a new `phase_run` row with a fresh `run_id` (reusing
   `randomHex(16)` at `phase.go:453`), `phase_id` and `started_at`.
3. Load the resume set: labels whose most recent `step_result.status` for this
   phase is `ok`. `UW_RESET_STEPS=1` yields an empty set without deleting
   history. If opening or reading fails, warn on `c.ErrOut` and continue with an
   empty set (existing behavior), so progress storage faults cannot block a
   setup run.
4. In the existing step loop (`phase.go:215`), skip `step.Run` when the label is
   in the set, while still printing the step label and the observability span
   (`rec.StepBegin`/`rec.StepEnd`) so record shape stays unchanged; per-step
   `[+Ns]` timing lines were removed in spec 0247. Record a `skipped`
   `step_result` for `(run_id, step_id)`. Two
   steps are exempt from skipping: `report` (observation, not work) and
   `register_flathub` (sets `FLATHUB_AVAILABLE` at `phase.go:198`, read by
   `application_flatpak.go:79`).
5. For each executed step, insert its `step_result` immediately with `status`
   (`ok`, `failed` or `advisory_failed`) and `recorded_at`; on insert failure,
   warn on `c.ErrOut` and continue. At the end of `Run`, update the `phase_run`
   row with `ended_at` and its `ok`/`failed` status. FailFast, advisory handling
   and the final failure summary stay as they are.

Cross-phase isolation uses the phase label passed to `Run` ("install" or
"post-install"). Step labels are the stable identifiers built by `stepLabel`
(`phase.go:137`) and the fixed `commandStep` labels; adding or renaming a step in
a later CLI version causes that step to run once.

`dependencyInstall` (`command.go:473`) is unchanged: it is outside the step list
and its targets are already guarded by capability convergence.

## Data models

Four normalized tables (3NF/BCNF) in a user-owned SQLite database under the
scoped state directory; `phase` and `step` define the domain catalog synced from
Go on run start, while `phase_run` and `step_result` form the append-only
execution history used as the single source of truth for resumption:

| Table | Columns | Purpose |
| --- | --- | --- |
| `phase` | `phase_id` (TEXT PK), `name` (TEXT UNIQUE) | Declared setup phase (`install`, `post-install`) |
| `step` | `step_id` (TEXT PK), `phase_id` (TEXT FK -> `phase`), `label` (TEXT), `ordinal` (INTEGER); `UNIQUE(phase_id, label)` | Declared step within a phase |
| `phase_run` | `run_id` (TEXT PK), `phase_id` (TEXT FK -> `phase`), `started_at` (TEXT), `ended_at` (TEXT), `status` (TEXT `CHECK(status IN ('running', 'ok', 'failed'))`) | One row per phase invocation, distinguishing repeat runs |
| `step_result` | `run_id` (TEXT FK -> `phase_run`), `step_id` (TEXT FK -> `step`), `status` (TEXT `CHECK(status IN ('ok', 'failed', 'advisory_failed', 'skipped'))`), `recorded_at` (TEXT); PK `(run_id, step_id)` | Every step's outcome in each run |

Timestamps are UTC RFC3339; step timing/durations stay in observability
(`observability/spans.jsonl`) rather than `step_result`. No migration framework;
table creation is `CREATE TABLE IF NOT EXISTS`. A step is considered complete
for resume when its latest `step_result.status` in the phase is `ok`;
`UW_RESET_STEPS=1` ignores prior results for one run and its own results
supersede them, so history is never erased. The schema leaves room for later
parallel-claim and artifact-cache tables (#247, #246) in the same database
without migrating step history.

A pure-Go SQLite driver is required to keep the standalone binary free of cgo
and a target-side runtime (`docs/development-direction.md:12`). Because the test
container runs with `network_mode: none` (`tests/compose.yml:18`), the release
build runs with `--network=none` (`release.yml:33`), and both set `GOPROXY=off`
(`tests/go-test.sh:10`, `release.yml:34`), the driver must be made available
offline via vendoring or by warming the module cache during `docker build`
(before network isolation). This is a prerequisite task, not a runtime concern.

## API contracts

The CLI gains `uw progress` (`--path`, `--run <run_id>`) to inspect recorded
phase runs and step outcomes and to resolve the `state.db` path without
computing the machine scope hash. One optional field on `phase.Config`:
`StateDir string` (doc-commented; empty means derive from XDG state and machine
scope) for hermetic tests, plus `MachineID string` for scope tests. `Run`'s
signature and all existing `Config` fields are unchanged.

One new environment input, `UW_RESET_STEPS=1`, recognized by `phase.Run` to
ignore prior results for one run without deleting history. Behavior-to-scenario
mapping:

| Behavior | Spec scenario |
| --- | --- |
| Empty store runs every step and `report` | Fresh install installs everything |
| Latest `ok` labels skip `Run`, failed/unrun labels execute | Re-run after failure resumes from the incomplete steps |
| All labels present, `report` still executes | A converged machine skips completed work |
| Capability guards + progress skip installed work | An already-installed Ubuntu converges toward the declared state |
| Different machine scope has no matching rows | Reinstalling Ubuntu while keeping the home directory installs everything |
| Failed steps recorded as `failed`, not `ok` | A failed step is never treated as complete |
| Advisory failure recorded as `advisory_failed`, phase exit unchanged | An advisory failure does not fail setup and is not recorded as complete |
| `UW_RESET_STEPS=1` ignores prior results for one run | The owner can force a full re-run |
| Distinct `run_id` per invocation with each step's status | Each run is identifiable and records its own step outcomes |
| Open/insert errors warn and do not affect exit status | Progress storage is unavailable |

## Decisions

- [ADR 0039](../../docs/decisions/0039-install-progress-persistence.md) —
  embedded relational progress store scoped to the OS instance; supersedes the
  flat-file data store choice in `docs/development-direction.md`.
- [ADR 0040](../../docs/decisions/0040-setup-convergence-scope.md) — setup
  converges both fresh and already-installed Ubuntu; supersedes the
  fresh-install-only scope in `specs/constitution.md`.

## Risks

- **Stale progress:** a step marked complete can become out of date without an
  OS reinstall. Mitigated by `UW_RESET_STEPS=1` and `report` always running so
  drift stays visible; `machine-id` scope covers OS reinstalls preserving
  `/home`.
- **Offline dependency gate:** a new `go.mod` entry can break the hermetic
  test/release builds until the module is available offline. Mitigated by
  completing the dependency-availability task first and verifying
  `tests/go-test.sh` and a `--network=none` build.
- **Database corruption or lock contention on power loss:** SQLite atomic
  commits and serialized writers reduce both; on any open/read/insert error the
  runner warns and degrades to no-progress rather than failing setup.
- **Observability record drift:** skipped steps must still emit spans so
  `observability/e2e-observability.sh:77` summary generation keeps its row per
  step. Mitigated by keeping `rec.stepBegin`/`rec.stepEnd` outside the skip
  branch.
- **Rollback:** removing the new package file, Config field and `go.mod` entry
  restores the prior runner; no on-machine state is required to be deleted.

## Assumptions

- `/etc/machine-id` is present on Ubuntu and changes across OS installations
  (source: [machine-id(5)](https://man7.org/linux/man-pages/man5/machine-id.5.html)).
  Verify with a table-driven test of the scope helper using injected IDs plus an
  e2e check on the fresh Multipass VM.
- `$XDG_STATE_HOME` / `$HOME/.local/state` is writable by the owner and persists
  between runs (source: XDG Base Directory Specification v0.8). Verify in the
  fresh Multipass VM e2e run (`tests/e2e-test.sh:166`).
- A pure-Go SQLite driver works with the pinned Go 1.27 toolchain and
  `golangci-lint` 2.16.0 (`Dockerfile:8`), and its module can be supplied
  offline to the test and release images. Verify with `tests/go-test.sh` and an
  offline `go build -o uw-linux-amd64 ./workstation/cmd/uw`.
