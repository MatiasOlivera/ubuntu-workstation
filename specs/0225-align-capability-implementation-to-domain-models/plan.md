# 0225 — Align capability implementation to the domain models

## Architecture

The install entry point keeps driving phases; capability folders remain the unit
of change. Four layers are reshaped, in dependency order so each step can be
verified before the next begins:

1. **Shared verification layer** — add the missing artifact lifecycle helpers to
   `provision/shared/` alongside the existing download and source helpers.
   Metadata parsers keep their current standard-library form. A verified-artifact
   capability declares its artifact properties and calls the shared layer instead
   of repeating digest lookup, integrity checking, staging and publication. Control
   stays one-way: no capability calls the verified CLI back (ADR 0029, ADR 0030).
2. **Task layer** — move standalone imperative work out of the entry point and
   reporting layer into `provision/task/`. Each gets an apply action, a guard with
   a PRESENT/MISSING/NOT VERIFIABLE result, and a report manifest; hardcoded guards
   in the reporting layer are removed. Product configuration stays inside its
   product's capability (ADR 0027).
3. **Repository layer** — register the shared source from a repository capability
   rather than from a consuming application, and move repository-focused tests to
   the repository capabilities. Remove the leftover cross-layer source between an
   application and a repository definition.
4. **Capability boundaries and names** — separate distinct products currently
   bundled in one folder, drop the misclassified version row, and replace all
   capability interface names with the verb of the model they implement. The
   orchestration and test callers are updated in the same step, so no aliases are
   needed.

Data flow after the change: entry point → capability (declare properties + call
shared helper) → shared helper → artifact. Reports only aggregate rows declared by
application and task manifests; they never own a fact. The Go domain packages are
aligned last so the migration starts from contracts that already match the
vocabulary.

Sequencing follows that list. Each step is independently verifiable by its own
behavior test; the full gate runs once at the end. No step changes what is
installed on a fresh machine.

## Data models

No persisted schema or migration. The report manifests are source data whose
contract is described below; the Go changes are in-memory type contracts. The
only intentional data change is the removal of one misclassified version row
(ADR 0031, spec decision D2).

## API contracts

These bind the acceptance scenarios in `spec.md`:

1. **Capability dispatch** — the entry point accepts `install`/`version` for an
   Application, `apply`/`guard` for a Task, and `register` for a Repository.
   Each verb resolves to the function of the same name on the capability; an
   unknown verb or capability fails with a usage error. The component form is
   retained for capabilities with more than one component. No previous verb
   names survive as aliases, because every caller is updated together
   ("Dispatcher uses domain verbs", "Standalone tasks live in the Task capability
   layer", "Repository registration is a separate capability").
2. **Shared artifact lifecycle** — a capability supplies metadata and the asset
   it needs; the shared layer resolves the artifact, looks up the digest in the
   checksums file where one is published, verifies the bytes before use, stages
   the artifact, smoke-checks a staged binary, and publishes it atomically. A
   missing or invalid digest fails closed ("Shared verification lifecycle has one
   implementation", "One-way install control is preserved").
3. **Report manifest** — each application and task capability declares rows of
   the form `version|config`, label, and checker. Version rows name Applications
   only; config rows describe Task state. The configuration row for the ydotool
   unit stays, and its behavior checks stay unchanged ("Conformance reports stay
   equivalent except the approved row").
4. **Go domain contracts** — a Task guard is a capability returning a verifiable
   state rather than a boolean; a checksums file is a model independent of
   integrity; a repository model exists. Existing `Apply` behavior and all Go
   tests are preserved ("Go domain types match the vocabulary").
5. **Orchestration** — install and post-install phases invoke capabilities
   through the same step mechanism as today. Moving standalone work into the Task
   layer adds steps but does not add, remove or reorder installed software
   ("Full gate and rerun convergence are preserved").

## Decisions

- [ADR 0030 — Artifact verification ownership](../../docs/decisions/0030-artifact-verification-ownership.md):
  the shared install-time layer owns the verification lifecycle; no call-back to
  the CLI.
- [ADR 0031 — Capability model alignment](../../docs/decisions/0031-capability-model-alignment.md):
  strict one-to-one capability/model mapping, domain-verb interfaces, and one
  approved report row removal.
- [ADR 0032 — Go domain model alignment](../../docs/decisions/0032-go-domain-model-alignment.md):
  align Go contracts in the same change without replacing the implementation
  language.

## Risks

- **Broad rename fallout.** Every capability and its callers change name. Mitigate
  by renaming in one dependency-ordered step and running the full gate; a missed
  caller fails dispatch or the report check.
- **Report drift.** Only the approved ydotool version row may disappear. Mitigate
  by capturing version and config report output before and after and diffing them.
- **Verification behavior drift during helper extraction.** The shared helpers
  must stay fail-closed. Mitigate by migrating one verified-artifact capability at
  a time, keeping its existing behavior test green after each migration.
- **One-way control regression.** A tempting shortcut is to call the verified CLI
  from shell. Mitigate by keeping metadata parsers in their current form and
  checking the dependency direction in the verification gate.
- **Go/shell contract mismatch.** A Go type change can break a CLI caller.
  Mitigate with the Go tests plus the CLI-level tests before the final gate.
- **Rerun convergence.** Splitting capabilities adds steps, which must still skip
  on an already-set-up machine. Mitigate by checking rerun behavior in the gate.
- **Scope tension.** The approved row removal deviates from issue #225's "reports
  unchanged" verification line. It is explicit in the spec and ADR 0031; reviewers
  should confirm it before merge.

## Assumptions

- The duplication across verified-artifact capabilities is taken from the current
  application scripts (for example the inline parser and checksum invocations in
  `bun.sh`, `chezmoi_metadata.py`, `copilot.sh` and `uv.sh`). Verify the exact list
  with a grep over `provision/application/` when extracting the shared helpers;
  the helper API does not depend on the count.
- The Go divergence is taken from `workstation/internal/task/task.go` (boolean
  guard) and `workstation/internal/integrity/integrity.go` (checksums file nested
  in integrity), with no repository package present. Verify by reading those files
  before changing the contracts.
- No branch or pull request targets issue #225, and HEAD is
  `9f8479f791c486be5ade68819012126d78ca936b` as of 2026-12-04; re-check before
  opening the pull request.
