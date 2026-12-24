# spec.md - `0261-move-informational-report-rows-into-capability-de`

## Context

Issue [#261](https://github.com/MatiasOlivera/ubuntu-workstation/issues/261)
identified informational report text that was hardcoded in the report
generator. The credential-sync item is now a capability-owned observation. The
manual-steps entry is only a pointer to an existing guide and has no observed
state. Remove that report row rather than adding a separate declaration format
for a one-off text entry.

## User stories

- As the workstation owner, I want report rows to describe capability-owned
  observations so that the report shows useful state without duplicating
  manual guidance.

## Acceptance criteria (BDD)

```gherkin
Scenario: Report capability-owned informational observations
  Given a capability declares an informational observation
  When I generate the conformance report
  Then the observation appears with its observed result
  And it does not affect the conformance verdict
  And the informational count equals the number of displayed observations

Scenario: Manual guidance stays in its document
  Given manual setup guidance is listed in the manual-steps document
  When I generate the conformance report
  Then no manual-steps row appears in the informational section

Scenario: Preserve other report output
  Given the workstation has the same capability observations as before
  When I generate the conformance report
  Then the report matches the updated golden output with only the manual-steps
    row removed
```

## Constraints

- Informational task observations remain visible and do not affect the verdict.
- The informational count is derived from displayed capability observations.
- Manual guidance remains available in its document.
- Out of scope: changing task observations, manual guidance, or workstation
  configuration.

