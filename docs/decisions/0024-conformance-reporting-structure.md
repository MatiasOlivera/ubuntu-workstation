# Conformance reporting structure

- Status: accepted
- Deciders: Matías Olivera
- Date: 2026-11-30

## Context and Problem Statement

The project's definition of done says a fresh machine ends up in the defined
workstation state, observable through reports. Existing reports show managed
tool versions and an inventory of applications the repository does not manage,
but neither states whether the machine as a whole conforms to the definition.
Issue #198 asks for that statement without changing what setup installs or
turning reporting into an install gate. The structure of the reporting and the
scope of what counts toward the verdict need recording before implementation.

## Decision Drivers

- A reader must see one overall statement of conformance after a fresh install.
- Setup installs and observable phase behavior must not change.
- Each expected value must have one authoritative definition.
- Reports must stay read-only and must never fail a run.
- The inventory of unmanaged applications serves a different decision than
  install-time conformance.
- Some desktop configuration cannot be verified on a headless machine.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Add a verdict to the existing version report | Lost: mixes raw observations with the conformance statement and leaves configuration checks hard-coded in the report | Smallest diff, but drifts from the setup definitions |
| Separate composable reports with one entry point that collects their results | Won: each concern has one owner and the reader runs one command | More scripts and an explicit result channel between them |
| Put the report behind the general-purpose command interface | Lost: that interface has no released binary yet and would need a second definition source | New public surface and delivery work in scope |
| Turn conformance into an automated install gate | Lost: changes setup behavior and pulls verification work into this change | Stronger enforcement, out of scope |
| Treat the unmanaged-application inventory as part of conformance | Lost: unrelated applications would decide the verdict | Simpler aggregation, wrong definition of the workstation |

## Decision Outcome

Chosen option: **separate composable reports with one entry point that collects
their results**. Application observations, configuration observations and the
overall statement are distinct concerns. The entry point composes them at run
time and keeps the unmanaged-application inventory out of install-time output;
that inventory remains a separate tool for deciding what to add to the
repository. Expected configuration values are declared with the steps that
apply them, not repeated in reporting code. Configuration that cannot be
verified because its prerequisite tool is absent is stated as such and excluded
from the verdict; a wrong value is never excluded. Manual and advisory steps
are informational and do not decide the verdict.

### Positive Consequences

- One command answers whether a fresh machine matches the definition.
- Each report can be tested and changed without touching the others.
- A fresh headless install can be conformant without pretending every desktop
  setting was checked.
- The unmanaged-application inventory keeps its decision-support role.

### Negative Consequences

- More scripts and a result channel to maintain.
- The verdict depends on the reports actually covering every defined item;
  coverage needs its own check.
- A reader must understand the difference between a missing value and an
  unverifiable one.
