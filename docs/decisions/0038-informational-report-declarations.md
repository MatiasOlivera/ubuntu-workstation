# Informational report declarations

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-24

## Context and Problem Statement

Informational report rows can describe automated observations or manual
guidance. Automated observations have owned state and a guard; the manual-steps
entry is only a pointer to guidance that already exists. Showing that pointer
does not add an observation, and supporting it as separate report data would
add another ownership path for a one-off row.

## Decision Drivers

- Report rows should describe useful observations.
- Manual guidance should remain available to readers.
- Informational observations should remain visible without affecting
  conformance.
- Avoid a separate declaration form for a one-off pointer.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Model manual guidance as a task capability | Lost: it has no automated target or guard, so the task model would imply behavior that does not exist. | Reuses capability ownership but stretches the task concept. |
| Add a separate declaration for the manual informational row | Lost: it preserves a pointer that adds no observation and creates a second report-input form for one entry. | Adds parsing and maintenance for a one-off row. |
| Remove the manual-steps row and keep capability-owned observations | Won: reports retain useful observed state without duplicating manual guidance. | Removes one existing report row. |

## Decision Outcome

Chosen option: **remove manual-only informational pointers and retain
capability-owned observations**, because the report should show state readers
can use while manual guidance remains in its document.

Automated informational observations remain visible and do not affect
conformance. Manual guidance is maintained in its own documentation and is not
represented as a report observation.

### Positive Consequences

- The report has no second source for manual informational text.
- Informational counts follow displayed capability observations.
- Manual guidance stays distinct from automated observations.

### Negative Consequences

- Report output loses the manual-steps pointer row; readers find those steps in
  the existing manual guidance document.
