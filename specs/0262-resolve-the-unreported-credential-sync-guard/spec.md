# spec.md - `0262-resolve-the-unreported-credential-sync-guard`

## Context

Issue [#262](https://github.com/MatiasOlivera/ubuntu-workstation/issues/262)
asks whether the credential-sync guard is unused code or an intended
informational status. The task guard already reports whether its configured
credentials are present in GNOME Keyring, but the conformance report does not
show that observation. ADR 0024 requires advisory work to remain informational
and outside the conformance verdict.

## User stories

- As the workstation owner, I want the report to show the credential-sync
  guard status, so that I can see whether credentials are available in the
  current machine's keyring.
- As the workstation owner, I want the report to mark that status as
  informational, so that missing credentials do not make the workstation's
  defined state incomplete.
- As a maintainer, I want the domain to represent an observation's outcome and
  its conformance role separately, so that the same outcomes can be used for
  both verdict-bearing and informational checks.

## Acceptance criteria (BDD)

```gherkin
Scenario: all configured credentials are present
  Given the credential-sync guard can inspect the keyring and all configured
    credentials are present
  When the owner reads the conformance report
  Then the report shows credential sync as PRESENT in the informational section
  And the overall verdict is unchanged by that status

Scenario: a configured credential is missing
  Given the credential-sync guard can inspect the keyring and a configured
    credential is missing
  When the owner reads the conformance report
  Then the report shows credential sync as MISSING in the informational section
  And the overall verdict is unchanged by that status

Scenario: keyring inspection is unavailable
  Given the credential-sync guard cannot inspect the keyring
  When the owner reads the conformance report
  Then the report shows credential sync as NOT VERIFIABLE in the informational
    section
  And the overall verdict is unchanged by that status

Scenario: informational status is explained
  Given the owner reads the report or credential-sync runbook
  When credential sync is shown as informational
  Then its status is described as keyring presence only
  And the runbook explains that provider acceptance and consumer usability need separate checks
```

## Constraints

- [ ] Credential status remains informational for every guard result and never
  affects the conformance verdict.
- [ ] Reporting remains read-only and must not expose credential values.
- [ ] A reusable domain value object pairs an observation outcome with its
  conformance role; PRESENT, MISSING, and NOT VERIFIABLE remain generic outcomes.
- [ ] The full repository gate, including the fresh-VM check, passes.
- [ ] Out of scope: changing credential storage, synchronization, or rotation
  behavior.

