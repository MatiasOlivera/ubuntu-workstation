# plan.md - `0262-resolve-the-unreported-credential-sync-guard`

## Architecture

The task domain will add an `Observation` value object that combines a generic
`GuardResult` with a `ConformanceRole`. Roles distinguish observations that
contribute to the conformance verdict from those shown only as informational.
Existing guard outcomes remain unchanged.

The task report manifest will declare credential sync as informational. The
report will read the guard and render its state in the informational section.
Only verdict-bearing observations contribute to present, missing, and
not-verifiable aggregate counts. Existing manual-step information remains
informational.

The reporting path stays read-only. Credential values are neither read into
report output nor included in the observation.

## Data models

- `Observation`: a value object containing one `GuardResult` and one
  `ConformanceRole`.
- `ConformanceRole`: verdict-bearing or informational.
- Manifest row kinds: `version`, verdict-bearing `config`, and `informational`.
- An informational observation can carry any valid guard result. It increases
  the informational count and is excluded from all verdict-bearing counts.

No persisted data or compatibility migration is involved; report manifests are
embedded repository data.

## API contracts

- The existing task guard contract continues to return PRESENT, MISSING, or
  NOT VERIFIABLE.
- The report renders the credential-sync guard result under Informational for
  every valid outcome, as required by the acceptance scenarios in `spec.md`.
- The summary verdict is computed only from verdict-bearing observations, so
  an informational MISSING result cannot make the defined state incomplete.
- The credential-sync runbook describes report status as keyring presence only
  and directs readers to consumer checks for provider acceptance and usability.

## Decisions

- [ADR 0037: Informational observation role](../../docs/decisions/0037-informational-observation-role.md)

## Risks

- A manifest role parsing error could omit or misclassify a row. Existing
  manifest and report tests will cover accepted row kinds and verdict
  aggregation.
- Rendering a guard result makes a read-only keyring lookup part of report
  generation. The existing guard is read-only and its three outcomes are
  covered by task capability tests.

## Assumptions

- The current report generator is the owner of both the informational section
  and verdict aggregates, as shown in `workstation/internal/report/report.go`.
- The current credential-sync guard checks presence in GNOME Keyring, as shown
  by `credentialSyncGuard` and `secretSpec.present` in
  `workstation/internal/capability/task.go`.
