# spec.md - `198-report-the-full-defined-workstation-state-after`

## Context

Issue #198 asks for reports that show whether a freshly installed machine
matches the workstation's defined state. The scope brief from #196 (delivered
in #200) records the definition of done in `specs/constitution.md`: a fresh
machine ends up in the defined workstation state, observable through reports.

Today `reports/versions.sh` prints versions for the tools the setup manages plus
four hand-written configuration rows; `reports/gaps.sh` lists host applications
the repo does not manage. Neither states whether the machine as a whole conforms
to the definition. A reader has to infer conformance by scanning for `MISSING`
rows and knowing which parts of the definition are not reported at all.

The approach was settled with the owner before specification: three new reports
— an entry point, a configuration report and a summary report — called from both
setup phases. Managed applications keep their existing version checks (the same
functions the install guards use). Expected configuration values live in paired
read-only guard functions beside the `config_*` steps that set them. Reports
stay read-only and always exit 0; no install behavior changes.

Rejected alternatives: a verdict inside `versions.sh` alone (mixes raw data and
conformance, and leaves config checks hard-coded in the report); a new Go CLI
command (no released binary yet and a second definition source); a new install
verification gate (out of scope: the gate stays independent); including the gaps
inventory at install time (it is a decision-support tool for choosing what to
add to the repo, not an install-time report).

## User stories

- As the owner, after a fresh install I want one report command that tells me
  whether the machine matches the defined state, so I can trust the rebuild
  without auditing tables myself.
- As the owner, I want applications and configuration reported separately, so I
  can see exactly what is missing when the verdict is incomplete.
- As the owner, I want manual and advisory items marked as informational, so a
  headless fresh machine is not falsely reported as non-conformant.
- As a maintainer, I want expected configuration values declared next to the
  steps that apply them, so the report cannot drift from the setup definition.
- As a maintainer, I want the gaps inventory to stay a separate tool, so install
  output does not list applications unrelated to the defined workstation.
- As a developer, I want the report covered by hermetic tests and one fresh-VM
  assertion, so a broken verdict fails before it reaches the owner.
- As the owner, I want reports to install nothing and always succeed, so a
  report can never break setup.

## Acceptance criteria (BDD)

```gherkin
Scenario: one command reports the full defined state after a fresh install
  Given a fresh installation has completed both setup phases
  When the owner runs ./reports/report.sh
  Then the output lists every managed application and tool with a PRESENT or MISSING state
  And lists every automated configuration item with PRESENT, MISSING or NOT VERIFIABLE
  And ends with a summary stating whether the defined workstation state is present

Scenario: a missing application is named in the summary
  Given a managed tool is absent from the machine
  When the owner runs the report
  Then its table row shows MISSING
  And the summary names it and states the defined state is incomplete
  And the command still exits successfully

Scenario: a changed configuration is named in the summary
  Given an applied configuration value no longer matches the definition
  When the owner runs the report
  Then that configuration row shows MISSING
  And the summary names it and states the defined state is incomplete

Scenario: applied dotfiles are checked against the source definition
  Given a chezmoi-managed dotfile has been edited away from its source
  When the owner runs the report
  Then the configuration table shows the dotfiles as MISSING
  And the summary names them
  And the report leaves the file unchanged

Scenario: an unavailable check is explained rather than counted as a failure
  Given the machine has no command needed to verify a configuration item
  When the owner runs the report
  Then that item shows NOT VERIFIABLE
  And the summary counts it separately from present and missing items
  And it does not make the defined state incomplete

Scenario: manual and advisory items do not decide the verdict
  Given credential sync or a documented manual step is not completed
  When the owner runs the report
  Then those items appear only as informational
  And the verdict reflects the automated defined state alone

Scenario: setup ends with the report but installs nothing new
  Given a fresh clone
  When the owner runs install.sh and post-install.sh
  Then each phase ends with the report output
  And the phase exit status is unchanged by reporting
  And no installer command is invoked by the report itself

Scenario: gaps stay a separate decision tool
  Given the report entry point
  When the owner runs it
  Then no unmanaged-application inventory is printed
  And running ./reports/gaps.sh directly still prints that inventory

Scenario: the full gate proves the fresh-machine claim
  Given the complete change
  When the full test gate runs
  Then the hermetic report tests pass
  And the Multipass e2e asserts the verdict is consistent with the reported rows after both phases
  And no existing check is skipped or weakened
```

## Constraints

- [ ] All report scripts stay report-only: they exit 0, install nothing, mutate
      no target state, and are never used to gate setup.
- [ ] Three new scripts under `reports/`: `report.sh` (entry point),
      `config.sh` (configuration), `summary.sh` (verdict). `versions.sh` keeps
      its existing table and standalone behavior; `gaps.sh` is unchanged and is
      not called by the entry point.
- [ ] The entry point runs `versions.sh`, `config.sh` and `summary.sh` only, in
      that order. Both setup phases call the entry point in place of
      `versions.sh`; report output may grow, but installs and phase exit status
      do not change.
- [ ] Results reach the summary through a temporary results file exported by
      the entry point; each report appends one machine-readable line. The
      summary does not parse report tables or re-run checks.
- [ ] Expected configuration values are declared once, in read-only status
      functions placed beside the `config_*` functions that apply them in the
      same setup library scripts. Adding a guard function does not change what
      its setup step installs or how it behaves.
- [ ] The configuration verdict covers automated config steps and chezmoi
      source state (`chezmoi verify --source dotfiles/`, read-only). Credential
      sync and the documented manual steps are informational and excluded.
- [ ] A config row may be `NOT VERIFIABLE` only when the command its check needs
      is absent (for example `gnome-extensions` in the headless e2e VM), never
      when the command exists and reports a wrong value. The name is fixed so a
      reader can tell it apart from `MISSING`.
- [ ] New report scripts are covered by hermetic bats tests; the coverage test
      fails when a managed app or automated config step has no report row. The
      Multipass e2e adds one assertion that the verdict is fully present after
      both phases.
- [ ] Documentation invalidated by the change lands in the same PR: the reports
      skill records the new entry point and the decision-support purpose of the
      gaps report; `tests/AGENTS.md` lists the new script that sources setup
      libraries. `README.md` is not changed without explicit owner approval.
- [ ] `README.md`, setup install behavior, the Go CLI and the test gate's
      existing tiers are unchanged.
- [ ] Changes follow the repo's tests-first contract: a failing check before the
      code, the smallest change to go green, and the full gate before review.

## Assumptions

- `chezmoi verify --source <dir>` is read-only and exits non-zero when a target
  differs from rendered source state. Source: Context7 `/websites/chezmoi_io`,
  queried 2026-11-30 (`verify` and global `--source` references). Verification:
  the report captures the status and still exits 0; a bats case stubs a mutating
  command and asserts it is never called.
- Setup phases call `reports/versions.sh` today at `provision/install.sh:170` and
  `provision/post-install.sh:52`. Verification: the wiring task changes only those
  two lines and the full gate confirms both phases still run.
- `config_deja_vu` deliberately no-ops without `gnome-extensions`, so the
  headless e2e VM cannot verify that item. Source:
  `provision/desktop-apps/gnome-extensions/deja-vu.sh` (`config_deja_vu`).
  Verification: the e2e verdict is complete with that row `NOT VERIFIABLE`.
- Reports always exit 0 by convention. Source: `.agents/skills/reports/SKILL.md`
  (`versions.sh` and `gaps.sh` are report-only). Verification: every new
  bats case asserts status 0 even with missing or mismatched fixtures.
