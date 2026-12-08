# 0227 — Migrate legacy Bash and Python capabilities to Go

## Architecture

Go becomes the owner of phases, capabilities and reports. The domain packages
and the verified delivery path stay as they are; only their callers change.

```
workstation/cmd/uw/main.go                 unchanged process entry point
workstation/internal/command/command.go    phase, report and capability dispatch
workstation/internal/phase/                ordered install/post-install steps,
                                           sudo keepalive, advisory and failed-step
                                           behavior, observability emission
workstation/internal/capability/           registry + temporary legacy bridge +
                                           one package per domain family
  repository/, packages/, task/, application/
workstation/internal/report/               versions, config and summary generators
workstation/internal/{app,artifact,checksums,dependency,integrity,metadata,
                      resolve,repository,task}   unchanged domain contracts
provision/<tree>/<name>/                   report.tsv, dependencies.json and
                                           behavior fixtures stay colocated here
```

Control flow after migration: `uw install|post-install` → `internal/phase`
ordered steps → typed registry lookups (`Repositories().Register(name)`,
`Packages().Install(name)`, `Tasks().Apply(name)` / `Guard(name)`,
`Applications().Install(name)` / `Version(name)`) → Go capability → domain
package → external command or artifact. Strings identify capabilities and verbs
only at the CLI boundary; domain code does not reproduce the Bash dispatcher's
dynamic dispatch. The registry also answers read-only checks for `uw report`.
Unmigrated names resolve through the temporary legacy bridge to the existing
Bash leaf; the bridge shrinks as stages land and is deleted last.

## Go conventions

The durable agent-facing rules for this subtree live in `workstation/AGENTS.md`.
They are written as deltas from the current repository gaps, because the
existing files are not a reliable style reference.

New and touched Go code follows the standard layout and idioms already used in
`workstation/cmd/` and `workstation/internal/`; it is not a line-by-line port of
Bash structure.

- Package names are short, lowercase nouns without stutter
  (`capability.Route`, not `capability.Capability`); `package` is avoided as an
  identifier because it is a Go keyword. Acronyms keep their case (`CLI`,
  `URL`, `SHA`). Kebab-case capability names are converted once in the registry.
- Exported identifiers have name-first doc comments; packages have a package
  comment stating their responsibility. Comments explain why, never restate the
  code, and the Bash `[Architecture]` marker is not copied into Go files.
- Errors are sentinel values where callers distinguish them and wrapped with
  `%w` where context is added. `context.Context` is the first parameter of
  operations that can be cancelled; I/O is injected with the existing
  `WithRunner` / `WithFetch` function-field pattern rather than an interface
  framework.
- Tests are table-driven `_test.go` files beside the code, use `t.Run` subtests
  and keep fixtures under `testdata/`. Network and host mutation stay mocked;
  observable install behavior is still checked by bats and the VM gate.
- `gofmt -l` and `go vet ./...` join the hermetic Go gate in the prerequisite
  baseline change, before any migration stage. Formatting or documentation of
  untouched Go files is not part of a migration stage.

Python is an expiring trust-boundary implementation, not a second language to
preserve. No new Python module is created. Changes to a grandfathered parser
before its stage ends stay standard-library-only and PEP 8 (`snake_case`
identifiers, four-space indentation, no new dependency or type-checker
configuration); they exist only to keep the legacy path working. Its `unittest`
fixtures are ported into Go table-driven tests under `testdata/` before the
parser and its test file are deleted.

The phase step list is explicit Go code mirroring the current order in
`provision/install.sh` and `provision/post-install.sh`. No new manifest format
is introduced: report rows and dependency declarations keep their existing
capability-owned files. Observability records stay owned by the phase runner;
the existing shell emitter and its shims remain test instrumentation, not
install-time behavior.

Decisions: [ADR 0035](../../docs/decisions/0035-install-phase-implementation-ownership.md)
(ownership), [ADR 0036](../../docs/decisions/0036-legacy-capability-migration-sequencing.md)
(staging).

## Data models

No persisted schema and no migration of stored data. `report.tsv`,
`dependencies.json`, chezmoi source state and observability record format keep
their current contracts. Go in-memory models are the ones already aligned with
`docs/domain/` by ADR 0032; no domain type is added, renamed or given a legacy
shape. The only new data is test fixtures: golden report output and capability
check fixtures captured before legacy code is removed.

## API contracts

These bind the acceptance scenarios in `spec.md`.

1. **Phase execution** — `uw install` and `uw post-install` keep their command
   surface and exit status behavior. Steps run in the same order as today,
   prerequisites are satisfied first, an already-installed target is skipped,
   advisory steps stay advisory, and a failed step is reported before a nonzero
   exit. Rerunning on a set-up machine changes nothing.
2. **Capability verbs** — the CLI accepts `register` for Repository,
   `install` for Package and Application, `apply`/`guard` for Task, and
   `version` for Application, then calls the matching typed registry method.
   Each migrated name resolves to one Go implementation built on the domain
   packages; an unmigrated name resolves to the legacy bridge until its stage
   flips. A guard still returns PRESENT, MISSING or NOT VERIFIABLE.
3. **Report generation** — `uw report` emits the version table, configuration
   table and summary in the current byte-for-byte form, reading the same
   capability-owned manifests. Checks go through the registry, so a capability
   can move from legacy to Go without a report diff.
4. **Artifact lifecycle** — parser-backed applications resolve through the
   existing Go resolver for GitHub release, Homebrew formula and publisher
   manifest forms, resolve a companion checksums file where published, verify
   before staging, and publish atomically. Missing or invalid integrity
   material fails closed and leaves the installed application intact.
5. **Delivery** — the CLI is built from the checkout in e2e and from the
   release path for users; the workstation gains no toolchain. The bootstrap
   command and verified-binary contract do not change.
6. **Legacy retirement** — a route flips only after its capability passes the
   parity baseline, and the legacy implementation is deleted in the same
   change. The gate rejects a capability that has both a Go route and a legacy
   implementation, and rejects any remaining bridge entry after the last stage.

## Sequencing

Each stage is one follow-up issue and one change, ends with the full gate green,
and deletes only the legacy code it replaces. The prerequisite baseline change
blocks all stages so new Go code has a compliant reference from the start.

- **Prerequisite — Go style baseline.** Bring existing Go packages up to the
  doc-comment convention and add `gofmt`/`go vet` to the hermetic gate; no
  behavior or domain change.
- **Stage 0 — parity harness and report port.** Capture golden report and
  checker fixtures; add the registry and legacy bridge; port the three report
  generators; wire `uw report` into the phase runner. No capability is deleted.
- **Stage 1 — repositories.** Move the nine repository capabilities to Go and
  delete their Bash implementations.
- **Stage 2 — packages.** Move the plain package capabilities to Go.
- **Stage 3 — tasks.** Move the three task capabilities, preserving tri-state
  guards and the advisory credential-sync step.
- **Stage 4 — simple applications.** Move the applications that need no
  metadata parser, grouped internally by install method to keep the diff
  reviewable.
- **Stage 5 — parser-backed applications.** Move the nine applications that
  use Python release-metadata parsers, delete all Python parsers and their
  unit-test files after their fixture cases pass against the Go resolver, then
  delete the bridge and the remaining Bash phase/report files. Update
  `docs/development-direction.md` and the migration rule in `AGENTS.md` in this
  stage.

## Decisions

- [ADR 0035 — Install-phase implementation ownership](../../docs/decisions/0035-install-phase-implementation-ownership.md)
- [ADR 0036 — Legacy capability migration sequencing](../../docs/decisions/0036-legacy-capability-migration-sequencing.md)

## Risks

- **Report drift.** Mitigate with golden output from the current report and the
  VM report check at every stage; a diff blocks the stage.
- **Orchestration drift.** The Go step list mirrors the current order; the
  fresh-VM install and rerun checks are the backstop. A missed skip or advisory
  step changes installed state or exit status and fails the gate.
- **Legacy conventions leaking into the domain.** The bridge is the only place
  that parses legacy checker output. A Go test enforces that domain packages
  do not import it.
- **Two implementations drifting.** The static gate rejects a migrated name
  that still has a legacy implementation and a bridge entry that has no
  unmigrated capability behind it.
- **Parser parity gaps.** Eight parsers have Python unit tests; `fnm` has only
  bats fixtures. Port both bodies of fixtures to Go tests before deleting any
  parser.
- **Toolchain on the workstation.** Keep building in the declared container and
  keep the e2e assertion that the VM has no Go.
- **Observability changes.** Keep the record emitter and shims contract intact
  and run the existing observability checks in each stage's gate.

## Assumptions

- The capability families contain 52 applications, 13 packages, nine
  repositories and three tasks under `provision/`; nine applications use Python
  metadata parsers. Source: `find provision/<tree> -mindepth 1 -maxdepth 1 -type d`
  and the `provision/application/*/*.py` listing; verification: re-run the
  listings at each stage and use them to check that every declared capability
  has exactly one route.
- Reports currently derive rows from capability checkers. Source:
  `reports/versions.sh:40-49` and `reports/config.sh:9-12,46-50`; verification:
  the golden report fixture fails if a Go checker returns a different row.
- Eight Python parsers have `unittest` coverage and `fnm` is covered only by
  bats. Source: `provision/application/*/test_*.py` and `fnm.bats`;
  verification: the ported Go fixture suite must include cases from both.
- The e2e path builds the CLI from the local checkout and transfers it to the
  VM. Source: `tests/e2e-test.sh:102-132`; verification: the VM install succeeds
  against local Go changes without Go installed on the VM.
- Go has no external module dependencies. Source: `go.mod`, empty `go.sum`;
  verification: `tests/go-test.sh` runs with `GOPROXY=off GOSUMDB=off`.
- The staged order and report-first decision come from the owner's answers
  during #227 planning. Source: `spec.md` Context; verification: the follow-up
  issues and task ledger match that order.
- Go conventions follow standard `gofmt` / `go vet` practice and the existing
  `workstation/cmd/` and `workstation/internal/` layout rather than a separate
  house style. Source: those directories and `tests/go-test.sh`; verification:
  the prerequisite baseline adds the formatting and vet checks and the gate stays green. Context7
  was unavailable during planning, so no live Go documentation was consulted.
