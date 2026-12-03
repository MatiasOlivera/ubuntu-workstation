# Application Download Retry Policy

- Status: accepted
- Deciders: Matias Olivera
- Date: 2026-12-02

## Context and Problem Statement

Issue #218 reports a failed application artifact download that left the
application missing while setup still completed successfully. Download retry
behavior currently differs between installers, and managed shell add-ons also
use Git checkouts. The choice is whether retries are governed consistently or
independently by each installer.

## Decision Drivers

- A setup run must not appear successful when a managed application artifact
  or shell add-on checkout could not be obtained.
- Retry behavior should be consistent across managed application downloads and
  shell add-on checkouts.
- Integrity or content validation must continue to reject invalid artifacts.

## Considered Options

| Option                                      | Outcome                                                                 | Cost                                                        |
| ------------------------------------------- | ----------------------------------------------------------------------- | ----------------------------------------------------------- |
| Shared retry policy for managed downloads     | **Chosen** — provides consistent behavior and avoids policy drift.      | Requires each in-scope installer to adopt the shared policy. |
| Retry flags maintained at each call site    | Rejected — duplicates policy and can drift between installers.         | Simpler local edits, more repeated maintenance.             |

## Decision Outcome

Chosen option: **Shared retry policy for managed downloads**, because a
consistent policy avoids retry behavior drifting between installers.

Application artifact transfers and managed shell add-on checkouts use a bounded
retry policy, including transfer errors beyond the HTTP client’s default
transient set. A transfer that succeeds but fails integrity or content
validation is rejected without another download attempt. Exhausted transfer
failures fail the setup step.

### Positive Consequences

- Transient transport failures no longer immediately leave managed
  applications absent.
- One policy makes download recovery behavior predictable across installers.

### Negative Consequences

- Retrying every transfer error may spend extra time on permanent failures;
  the retry bound limits that delay.
- Installers still need to propagate failed downloads and validation results
  for setup to report the step accurately.
