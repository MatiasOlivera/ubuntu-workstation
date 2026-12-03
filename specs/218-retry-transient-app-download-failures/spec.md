# spec.md - `218-retry-transient-app-download-failures`

## Context

Issue [#218](https://github.com/MatiasOlivera/ubuntu-workstation/issues/218)
reports that a failed release download can leave an application absent while
its setup step still succeeds. A fresh setup run must not report success when
an application artifact could not be obtained or accepted.

## User stories

- As the workstation owner, I want transient download failures retried and
  unresolved failures reported by setup, so a successful run means downloaded
  applications and managed Git-based shell add-ons are installed.

## Acceptance criteria (BDD)

```gherkin
Scenario: A transfer failure recovers
  Given setup is installing a managed application from a downloaded artifact
  And a transfer failure occurs before a later attempt can complete
  When setup retries the download up to three times
  Then the application is installed when a later attempt obtains a valid artifact
  And the setup step succeeds

Scenario: Repeated transfer failures fail setup
  Given setup is installing a managed application from a downloaded artifact
  And every download attempt fails
  When the three retries are exhausted
  Then the setup step is reported as failed
  And the setup run does not report overall success
  And the application is not installed from the failed artifact

Scenario: An invalid downloaded artifact is rejected
  Given setup has downloaded an artifact for a managed application
  When the artifact fails its applicable integrity or content validation
  Then the setup step is reported as failed
  And the application is not installed from that artifact
  And setup does not retry the download solely because validation failed

Scenario: An already installed application remains a no-op on rerun
  Given the managed application is already installed
  When setup runs again
  Then the application is skipped without downloading its artifacts
  And the setup step succeeds

Scenario: A managed shell add-on clone recovers
  Given setup is installing a managed shell theme or plugin from Git
  And a clone attempt fails before a later attempt can complete
  When setup retries the clone up to three times
  Then the theme or plugin is installed when a later attempt succeeds
  And the setup step succeeds

Scenario: Exhausted shell add-on clones fail cleanly
  Given setup is installing a managed shell theme or plugin from Git
  And every clone attempt fails
  When the three retries are exhausted
  Then the setup step is reported as failed
  And no partial checkout is treated as an installed theme or plugin
```

## Constraints

- Retry only application installers' artifact downloads and the metadata or
  checksum downloads required by those installers, plus Git checkouts of
  managed shell themes and plugins; unrelated repository-key fetches and
  apt/Flatpak installations are out of scope.
- Retry all transfer errors for those downloads, including HTTP/2 stream
  failures, and failed Git clone attempts, with a bound of three retries after
  the initial attempt.
- Existing integrity and content validation remains authoritative. Adding
  checksum validation to artifacts that do not currently have it is out of
  scope.
- Do not retry a download solely because a successfully transferred artifact
  fails integrity or content validation.
- Preserve rerun-safe behavior for applications already installed.
- Do not change the setup step runner's existing failure-reporting contract.
