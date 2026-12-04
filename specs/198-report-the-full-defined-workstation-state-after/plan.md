# plan.md - `198-report-the-full-defined-workstation-state-after`

## Architecture

Three new scripts in `reports/` compose with the two existing reports. The
existing version table stays the source for applications; the new configuration
report owns configuration; the new summary owns the verdict. The entry point
creates a temporary results file and passes its path to each child through the
environment.

| Component                    | Responsibility                                                        |
| ---------------------------- | --------------------------------------------------------------------- |
| `reports/report.sh`          | Entry point: create results file, run three reports, clean up, exit 0  |
| `reports/versions.sh`        | Existing app/tool table; append one result line                       |
| `reports/config.sh`          | Configuration rows from paired guard functions and chezmoi verify    |
| `reports/summary.sh`         | Turn result lines into the overall statement; exit 0                  |
| `reports/gaps.sh`            | Unchanged, standalone decision-support inventory                      |
| `provision/*.sh`                 | Host the read-only guard functions beside their `config_*` steps     |
| `provision/install.sh`, `post-install.sh` | Call the entry point instead of `versions.sh`                 |
| `tests/reports/*.bats`       | Hermetic coverage of each report and the entry point                  |
| `tests/test.sh`              | One Multipass assertion that the verdict is present after both phases |

Data flow:

```
provision/install.sh  ─┐
provision/post-install.sh ─┴─> report.sh
                            ├─ versions.sh ── app rows ──┐
                            ├─ config.sh ─── config rows ┼─> results file -> summary.sh
                            └─ summary.sh <-─────────────┘
gaps.sh  (standalone only; not called by report.sh)
```

Both setup phases keep calling one report step; only the script and step label
change. The entry point always succeeds, so step timing, failure collection and
phase exit status behave exactly as they do with `versions.sh` today.

## Data models

No persistent data. The results file is a temporary, line-oriented channel:

```
<area><TAB><present><TAB><total><TAB><not-verifiable><TAB><informational>
apps	51	52	0	0
config	7	8	1	2
```

`summary.sh` reads every line, ignores blank lines and unknown areas, and treats
a missing or empty file as "not reported" rather than as a failure. Counts are
integers; a line with a non-integer field is ignored.

State vocabulary for table rows:

| State            | Meaning                                                               |
| ---------------- | --------------------------------------------------------------------- |
| `PRESENT`        | The defined value holds on this machine                                |
| `MISSING`        | The defined value does not hold, or the managed item is absent         |
| `NOT VERIFIABLE` | The prerequisite command of the check is absent; excluded from verdict |
| Informational    | Manual or advisory item, listed but never scored                      |

## API contracts

- `reports/report.sh` takes no arguments, creates the results file, exports its
  path as `UW_REPORT_RESULTS`, runs `versions.sh`, `config.sh` and `summary.sh`
  in that order with inherited streams, removes the file on exit and exits 0.
  It does not call `gaps.sh`.
- `reports/versions.sh` keeps its current table and standalone behavior. When
  `UW_REPORT_RESULTS` is set it appends one `apps` line counting `chk` outcomes.
  Its four existing configuration rows move to `config.sh`; app/tool rows stay
  byte-compatible so existing report tests keep passing.
- `reports/config.sh` sources the setup libraries that define guard functions.
  A guard function named `<stem>_config_guard` prints exactly one of the
  state words above on stdout and exits 0; the report treats unexpected output
  or a non-zero status as `MISSING`. When `UW_REPORT_RESULTS` is set it appends
  one `config` line.
- Checks that can be performed directly in the configuration report: git name
  and email are non-empty, and rendered dotfiles match source state. The latter
  uses a read-only verification command and never applies changes.
- `reports/summary.sh` reads `UW_REPORT_RESULTS` (or a path given as its first
  argument), prints a per-area count table and one of:
  `Defined state: PRESENT (N/N automated checks; X not verifiable; Y informational)`
  or `Defined state: INCOMPLETE: <comma-separated labels>`. With no results it
  prints `Defined state: NOT REPORTED`. It always exits 0 and never re-runs a
  check.
- Every guard function shares its expected value with the `config_*` function
  in the same file: the install function and the guard function read the same
  literal or constant. Adding a guard function neither calls an installer nor
  changes the step's behavior.
- Both phases replace `step versions bash .../versions.sh` with
  `step report bash .../report.sh`. No other step changes.

## Decisions

- `docs/decisions/0024-conformance-reporting-structure.md` records the choice
  of composable reports, the exclusion of the unmanaged-app inventory from
  install-time reporting, and the rule for unverifiable configuration.

## Risks

- **Coverage drift:** a new setup step could have no report row. Mitigation: a
  hermetic coverage test derives expected rows from the phase scripts and fails
  when a step or guard function is missing.
- **Unverifiable misused as a pass:** a wrong value must never be labelled
  `NOT VERIFIABLE`. Mitigation: the guard function may use that state only
  when `command -v` for its prerequisite fails; bats cases assert both paths.
- **Stale login shell:** the current `$SHELL` check can read the pre-install
  shell. Mitigation: the guard function reads the account's login shell from
  the system account database, changing the check only, not setup.
- **Chezmoi state:** verification needs the same source and data the apply step
  uses. Mitigation: point verification at the repo's dotfiles source and the
  user's existing config; a headless VM sets the identity data during install.
- **Result channel lifecycle:** a stale or partial results file could mislead
  the summary. Mitigation: the entry point truncates a fresh temporary file and
  removes it on exit; the summary standalone case is covered by a test.
- **Setup output growth:** the extra report output is intentional; phase exit
  status and installs are protected by the existing gate and the e2e check.
- **Upstream artifact failures:** a fresh VM can legitimately miss an app when a
  release download fails. The e2e check asserts that the verdict agrees with the
  reported rows, not that the machine is perfect; the report names the missing
  item instead of hiding it.

## Assumptions

- Setup phases call the version report today: `provision/install.sh:170` and
  `provision/post-install.sh:52`. Verification: the wiring task changes only those
  two lines; full gate and e2e still run both phases.
- Version functions are the single source used by install guards and the
  report: `reports/versions.sh:28-31` and the install scripts' `*_version()`
  definitions. Verification: the coverage test fails when a `chk` row is
  missing.
- `config_deja_vu` no-ops without `gnome-extensions`:
  `provision/desktop-apps/gnome-extensions/deja-vu.sh`. Verification: e2e verdict
  is complete with its row `NOT VERIFIABLE`.
- Read-only chezmoi verification and the `--source` flag: Context7
  `/websites/chezmoi_io`, queried 2026-11-30. Verification: bats stubs a
  mutating command and asserts it is never called.
- Report scripts always exit 0: `.agents/skills/reports/SKILL.md`. Verification:
  every new bats case asserts status 0 with missing or mismatched fixtures.
- No observability consumer hard-codes the `versions` step label:
  `provision/shared/observability.sh` and `tests/observability/` use recorded step
  data generically. Verification: full gate with the e2e observability checks.
