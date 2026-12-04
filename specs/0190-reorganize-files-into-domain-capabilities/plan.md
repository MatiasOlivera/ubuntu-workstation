# plan.md - `0190-reorganize-files-into-domain-capabilities`

## Architecture

Four trees under `provision/`, with the two phase entry points and shared libraries
kept at their current paths (`workstation/internal/command/command.go:84`,
`tests/test.sh:112,126`, `tests/source-only-check.sh:61`, `opencode.json:21-48`):

| Tree | Responsibility |
| --- | --- |
| `provision/install.sh`, `provision/post-install.sh` | Orchestration: source capabilities, run steps in the same order. Paths unchanged. |
| `provision/shared/` | Shared source-only libraries, unchanged (`dispatcher.sh`, `download.sh`, `apt-source.sh`, `remote-installer.sh`, `steps.sh`, `observability.sh`, shims). |
| `provision/repository/<repo>/` | Shared repository definition, one per apt source; a repository may serve several applications. |
| `provision/application/<product>/` | One product capability: install/version/config functions, metadata parser, functional test, report manifest. |
| `provision/task/<step>/` | Standalone imperative step with no install or version semantics (credential sync), with its test and manifest. |

Data flow: orchestrators source capability scripts and call their functions;
capabilities source only their own files, shared repository definitions and
`shared/`; reports source capability scripts and read their manifests; the new
static check parses source lines and manifests as text without sourcing them.

Allowed source direction (one-way):

| From | To | Result |
| --- | --- | --- |
| phase entry points | any tree | allowed |
| application / task capability | its own files, `repository/`, `shared/` | allowed |
| repository module | its own files, `shared/` | allowed |
| application / task | another application or task | rejected |
| repository | another repository | rejected |
| any capability | a file inside another capability | rejected |

The rule implements the issue's convention boundary: sourced Bash has no module
system, so the check is textual and fail-closed. No app script sources another
app script today (`provision/**` source lines, verified by dependency survey), so
the check starts green and guards future changes.

Initial migration map, derived from the function definitions in `provision/`:

- Repositories: `chrome`, `cursor`, `docker`, `fsearch`, `github-cli`,
  `spotify`, `vscode`, `beekeeper-studio` — the eight scripts calling
  `apt_source_write`.
- Split products: `cursor.sh` → `cursor-cli` (remote installer) and `cursor-ide`
  (apt, owns the Cursor repository); `obs.sh` → `obs` and `obs-plugins`;
  `docker.sh` → `docker` and `docker-compose`. The new product steps use the
  existing `*_version` guards; installed targets stay the same.
- Configuration scripts stay beside their product (`zsh`, `ghostty`, `fnm`,
  `handy`, `deja-vu`); they continue to be reported as Configuration rows.
- `credential-sync.sh` moves to `task/`, keeps its advisory invocation.
- Every other script becomes one single-product application capability.

Sequencing (each phase leaves the tree checkable):

1. Decision and spec — done (`docs/decisions/0027-…`, this folder).
2. Add the dependency checker and its hermetic fixtures first; wire a new tier
   into `tests/test.sh` and prove it fails on a fixture that crosses capability
   boundaries before any file moves.
3. Move repository definitions, then application and task capabilities,
   updating phase sources, relative helper sources, tests and Python fixtures.
   Existing function names and step labels are preserved; only the newly split
   products gain steps.
4. Move report rows from `reports/versions.sh` and `reports/config.sh` into
   per-capability manifests and switch the aggregators to discovery. Keep the
   report headers, labels and values; row order becomes capability order.
5. Colocate each capability's bats test and parser test with its script, and
   extend `tests/test.sh` discovery to the capability trees. Cross-cutting
   checks stay under `tests/`.
6. Update `docs/domain/` with the Repository model and index entry, and update
   the local skills and runbooks that name the old buckets.
7. The three follow-ups are filed as #225 (domain alignment) and #226 (helpers
   rename) in the current structure milestone, to run in parallel after this
   issue, and #227 (Go migration) in the backlog, blocked by both. Run the full
   gate (`tests/test.sh`) and the Multipass e2e (`tests/test.sh --vm`), then
   open the pull request.

## Data models

- `report.tsv` — one per capability, hand-maintained, never generated. Three
  tab-separated columns: `kind` (`version` or `config`), `label`, `checker`
  (function name). Validation: labels unique within a kind; checker declared by
  a script in the same capability; no row duplicates a fact owned elsewhere.
- Repository model — new `docs/domain/repository.md`, describing the concept
  and its relationship to Application; no implementation detail, per
  `docs/domain/AGENTS.md`.
- No other persisted format changes; observability records and report results
  stay as they are.

## API contracts

- Capability script: source-only (at least one `install_*` or `config_*`
  function, no top-level commands, per `tests/source-only-check.sh`); may
  source its own files, shared repository modules and helpers; exposes the
  functions its manifest names.
- Repository module: defines the `install_*_repository` function used by the
  phase orchestration; may source helpers only; used by one or more products.
- Dependency check: reads every script under the capability trees as text;
  exit 0 when all sources point inside the same capability, `repository/` or
  `shared/`, or are entry-point sources; exit 1 with file and line for any
  other target. Hermetic bats fixtures cover allowed and rejected sources.
- Report aggregators: `versions.sh` and `config.sh` emit the same headers,
  labels and values as before, with rows discovered from manifests; no new
  external commands, because `tests/reports/versions.bats:17-20` supplies a
  closed PATH of `bash`, `cat`, `dirname`, `grep`, `head`.
- Scenario links: one-folder locatability → "locate a capability from one
  place"; split products → "multi-product scripts become one capability per
  product"; shared repositories → "one repository serves several applications";
  config placement → "configuration defaults stay with their product"; advisory
  step → "advisory work is not an application"; domain model → "the domain
  records the repository concept"; checker → "dependency direction is checked";
  reports → "report rows come from the capabilities"; parity → "setup behaviour
  is unchanged"; gate → "the full gate stays green"; docs → "documentation
  matches the layout".

## Decisions

- [ADR 0027 — Setup organization and dependency direction](../../docs/decisions/0027-setup-organization-and-dependency-direction.md),
  accepted 2026-12-03. It records the capability taxonomy, repository as a
  shared concept, the one-way direction and capability-owned report rows.
- The helpers rename is deferred to a follow-up; the report-row mechanism,
  split depth, defaults grouping, directory names and sequencing were settled
  with the owner before specification and are recorded in `spec.md`.

## Risks

- **Mechanical breakage**: roughly 50 version rows, 5 config rows, 30 bats
  tests and 8 Python fixtures name the old paths. Mitigation: focused checks
  during each phase and the full gate before review.
- **Layout literals in checks**: `tests/test.sh:112,126` exempts `shared/` by
  path, `tests/test.sh:143` finds `*config*.sh` by filename, and
  `tests/contract-check.sh:25-28` matches source targets by basename. Keep the
  helpers path, keep `config` in config filenames and keep unique script
  basenames.
- **Dispatcher namespace**: `provision/shared/dispatcher.sh:31-40` falls back to a
  function-name scan across every sourced script. Unique function names and the
  existing direct-invocation bats cases mitigate a wrong selection.
- **Strict split of shared installs**: separating OBS plugins and the Docker
  compose plugin changes install granularity. Mitigation: use the existing
  version guards and verify end state with the fresh-VM report in
  `tests/test.sh:349-362`.
- **Report ordering**: row order changes from grouped to capability order.
  Mitigation: compare row content rather than position in the report tests.
- **Hermetic report tests**: a new external command in the aggregators would
  fail `tests/reports/versions.bats`; use bash builtins and pathname expansion.
- **Follow-up churn**: domain alignment and Go migration will touch the same
  capabilities. Mitigation: the ADR fixes the boundary before either starts.

## Assumptions

- The split products can be installed separately with the same end state:
  source and verification are recorded in `spec.md` Assumptions.
- The eight `apt_source_write` callers are the complete repository set: source
  is the `source .../shared/apt-source.sh` lines in `provision/`; verification is
  a grep-based check that no other script calls `apt_source_write`.
- Report row order changes but content does not: source is the `src`/`chk`
  lists in `reports/versions.sh` and `reports/config.sh`; verification is a
  before/after output comparison in the report functional tests.
- The dispatcher fallback resolves each function after the move: source is
  `provision/shared/dispatcher.sh:31-40`; verification is the existing bats cases
  that invoke scripts directly.
