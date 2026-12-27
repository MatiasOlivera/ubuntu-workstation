# Informational observation role

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-12-23

## Context and Problem Statement

Task guards report generic outcomes such as present, missing, or not verifiable.
Some observations describe the defined workstation state; advisory
observations are useful to readers but must not affect whether that state is
conformant. Issue #262 needs the credential-sync observation to be visible
without making missing credentials fail conformance.

## Decision Drivers

- Guard outcomes should retain the same meaning across use cases.
- Informational observations must not affect conformance.
- Readers need to see useful advisory status.
- Advisory behavior must remain explicit and reusable.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Pair an observation outcome with a conformance role in the domain | Won: keeps the observed state separate from whether that state contributes to conformance | Adds a domain concept and requires its role to be supplied where observations are declared |
| Represent informational status only as report-specific presentation | Lost: leaves the distinction outside the domain and easy to omit or score accidentally | Less domain modeling, but interpretation remains coupled to reporting |
| Remove the credential-sync guard | Lost: removes a useful observation despite advisory status being supported by the reporting policy | Less reporting work, but loses visibility into keyring presence |

## Decision Outcome

Chosen option: **Pair an observation outcome with a conformance role in the
domain**, because the observed state and its effect on the conformance verdict
are independent facts.

An observation keeps its outcome (present, missing, or not verifiable) and has
a role that says whether that outcome contributes to conformance or is only
informational. Informational observations remain visible and never affect the
verdict.

### Positive Consequences

- The same outcomes can describe both required and informational observations.
- Readers can distinguish useful advisory status from defined-state checks.

### Negative Consequences

- Each observation needs an explicit conformance role, which adds a modeling
  choice wherever observations are defined.
