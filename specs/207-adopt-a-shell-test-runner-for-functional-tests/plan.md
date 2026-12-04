# 207-adopt-a-shell-test-runner-for-functional-tests

## Architecture

The single facade remains the only entry point for the functional tier. Its
final phase keeps the recursive, sorted, fail-closed loop — only the discovery
pattern and the interpreter change: it finds `*.bats` files and invokes each
with the runner. All earlier phases (syntax, sourced, source-only, standalone
guard, shellcheck) stay as they are.

Components touched:

- `tests/test.sh` (Facade): phase 6 discovery and invocation; a loud,
  fail-closed error when the runner is unavailable; the tool-version banner
  reports the runner version alongside the existing tools.
- 46 functional tests: each `*-test.sh` is renamed to `*.bats` and rewritten
  into named cases with the runner's assertion vocabulary. Every existing
  case, stub, fixture and `*_SRC` override is preserved. Repo-root discovery
  uses the runner's test-file location variable rather than `$0`. Shared
  stubs and temporary state move into per-file or per-case provision/teardown so
  each case starts clean.
- `tests/Dockerfile`: adds the runner to the apt-installed test toolchain, so
  the isolated check and every CI image build get it from the checkout.
- `.github/workflows/test.yml`: the host-static job installs the runner beside
  shellcheck so that tier never silently loses the functional checks.
- `opencode.json`: updates the command permission allow-list for the renamed
  files.
- Documentation: `tests/README.md`, `tests/AGENTS.md`,
  `.agents/skills/run-tests/SKILL.md`, and `docs/development-direction.md`
  (reconcile its blanket rejection of a new framework with this deliberate
  adoption).
- `docs/decisions/0022-shell-functional-test-runner.md`: records the choice.

Not touched: `provision/`, `dotfiles/`, `reports/` production scripts, Python unit
tests, and `tests/docker/chezmoi-ignore-check.sh` (container-only, not
facade-discovered).

Data flow: facade discovers files -> runner preprocesses each file -> each
case runs in a fresh process with stubbed external commands and per-case
temporary state -> the runner emits one named result per case -> the facade
records pass/fail and exits nonzero if any case failed.

Sequencing:

1. Record the decision, declare the toolchain in the image and CI, and switch
   the facade. One pilot file proves the runner works on host, in Docker and
   in CI before the bulk migration.
2. Migrate the remaining files in groups: root-level helpers and release,
   `tests/setup/**`, then observability/agents/reports. Each group stays
   green on its own.
3. Align documentation and permissions with the new naming and discovery.
4. Run the full gate and review it against the acceptance scenarios.

## Data models

None. Fixtures remain temporary directories created per case; no persisted
state is introduced.

## API contracts

- Facade discovery: one recursive, sorted search under `tests/` for `*.bats`;
  one runner invocation per file; every failure is reported and the aggregate
  exit status is nonzero. This backs the "every check still runs" and
  "failing check fails the gate" scenarios.
- Test-file contract: named cases only; no live network, no real package
  manager or secret store, no system-mutating setup on the host; `*_SRC`
  overrides still select the script under test. This backs the isolation and
  scoped-check scenarios.
- Toolchain contract: the runner is part of the declared development
  toolchain and is present in the isolated image and CI; where the host gate
  runs without it, the gate fails with an actionable message instead of
  skipping checks. This backs the fresh-environment scenario.

## Decisions

- [ADR 0022](../../docs/decisions/0022-shell-functional-test-runner.md) —
  adopts a shell functional test runner and makes it part of the declared
  development toolchain. This supersedes the blanket
  "no new test framework" rejection in the development direction for this
  case; the direction is updated in prose as part of the documentation task.

## Risks

- A mechanical migration could drop an assertion case. Mitigation: capture a
  per-file case inventory before migration and compare it after; the full
  gate must stay green.
- Per-case process isolation can expose state that previously leaked between
  sequential checks. Mitigation: move shared stubs and fixtures into
  provision/teardown during migration; the isolation acceptance scenario catches
  regressions.
- Cases that depend on combined versus separate stdout/stderr, or on their own
  `EXIT` traps, can behave differently under the runner. Mitigation: preserve
  existing redirections case by case and verify each migrated file
  individually before the facade gate.
- The host static tier now needs the runner installed. Mitigation: CI installs
  it, the isolated container supplies it, and the host tier fails loud with
  an install hint rather than silently skipping.
- Rollback is a straight revert of the change's commits; setup behavior and
  installed applications never change.

## Assumptions

- The runner version available from Ubuntu 26.04 supports named cases,
  `setup`/`teardown` hooks and separate-stderr capture (bats-core 1.13.0;
  packages.ubuntu.com/resolute/bats, upstream v1.14.0 release notes).
  Verification: `bats --version` in the isolated image and a pilot case that
  asserts on stderr.
- Renaming all 46 files is safe because no production script references test
  filenames. Verification: search the repository for `*-test.sh` references
  and update only documentation and permission entries.
- The container toolchain is rebuilt from the checkout in CI
  (`tests/Dockerfile`, `tests/compose.yml`, `.github/workflows/test.yml`).
  Verification: the CI job and the compose command both run the suite from
  this checkout during the verification task.
