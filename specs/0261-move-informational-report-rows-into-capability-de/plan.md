# plan.md - `0261-move-informational-report-rows-into-capability-de`

## Architecture

Keep capability-owned informational observations in their existing
`report.tsv` declarations. Remove the manual-steps row and its fixed count
increment from `internal/report`; manual guidance remains in its document and
does not become an automated observation. The report continues to count each
informational observation as it renders it.

## Data models

No new manifest format or persisted data. Capability report declarations and
task observation roles remain unchanged.

## API contracts

- **Capability observations** (spec scenario 1): informational guard results
  render in the Informational section and do not contribute to conformance
  totals or missing results.
- **Manual guidance** (spec scenario 2): the report does not display a
  manual-steps row; the guidance remains in its document.
- **Output and count** (spec scenario 3): output matches the golden report with
  the manual-steps row removed, and the informational count equals the number
  of capability observations rendered.

## Decisions

- [ADR 0038 — Informational report declarations](../../docs/decisions/0038-informational-report-declarations.md)

## Risks

- **Golden output drift:** removing the row changes report bytes intentionally.
  Update config and full-report goldens and keep all other bytes unchanged.
- **Count drift:** test the count against a capability informational
  observation and verify that it remains excluded from the verdict.

## Assumptions

- Manual guidance remains documented outside the report. Source:
  `docs/manual-steps.md`; verification: the report test confirms the
  manual-steps label is absent while the documentation remains unchanged.
- Credential-sync is already declared as an informational observation.
  Source: `workstation/internal/manifest/data/task/credential-sync/report.tsv`;
  verification: report tests retain its displayed guard result and informational
  verdict exclusion.
