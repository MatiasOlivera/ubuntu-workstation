# Legacy capability migration sequencing

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-08

## Context and Problem Statement

The migration covers many capability families with different coupling: shared
sources, plain package installs, imperative tasks, applications that install
from repositories, and applications that resolve release metadata at the trust
boundary. Conformance reports currently derive their rows from the legacy
checkers, so removing a capability's legacy checker before its replacement is
verified would change the report mid-migration. The owner wants each step
independently reviewable, with no fallback implementation retained after a step
is complete.

## Decision Drivers

- Every stage must be verifiable against the same installed-state and report baseline.
- Changes should move from least coupled to most coupled, so early stages prove the seam cheaply.
- Report output must stay identical while capability checkers are replaced one at a time.
- No stage may leave two implementations of the same capability behind.
- The highest-trust-boundary work should come last, when the rest of the path is proven.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Staged replacement with a temporary translation layer and a parity harness | Won: one capability family changes at a time, and reports stay comparable throughout. | Temporary routing and translation code that must be deleted deliberately. |
| One big-bang replacement | Lost: a regression cannot be attributed to a capability, and the report cannot be compared during the change. | Lower coordination cost, highest risk. |
| Migrate capabilities first and reports last | Lost: reports depend on the legacy checkers, so deleting a checker changes report output before a replacement exists. | Defers report work, breaks parity mid-migration. |
| Migrate the trust boundary first | Lost: it is the most coupled and highest-risk work, and the owner chose it last. | Would prove the hardest slice before the seam exists. |

## Decision Outcome

Chosen option: **staged replacement with a temporary translation layer and a
parity harness**, because it keeps one vocabulary and one implementation at the
end while making every intermediate state observable. A harness stage captures
the behavior baseline before any legacy code is deleted. The order moves from
shared sources and plain packages through tasks and ordinary applications to
applications that resolve release metadata last. A capability is switched only
after its replacement passes the baseline, and its legacy code is removed in
the same step. The translation layer shrinks with each step and disappears with
the last legacy checker; follow-up changes track the stages.

### Positive Consequences

- Each stage has a narrow diff and a clear parity verdict.
- The report remains a useful oracle throughout the migration.
- The riskiest metadata path is migrated after the orchestration is already proven.

### Negative Consequences

- Routing and translation code exists temporarily and must be tracked to deletion.
- More stages mean more reviews and more baseline captures.
- A stage that flips a capability without deleting its legacy code creates drift; the gate must forbid it.
