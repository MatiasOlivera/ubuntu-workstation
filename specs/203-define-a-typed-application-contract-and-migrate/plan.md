# plan.md - `203-define-a-typed-application-contract-and-migrate`

## Architecture

Source-only Go, split by domain, with the CLI as a thin adapter.

| Package | Responsibility |
| --- | --- |
| `workstation/cmd/ubuntu-workstation` | Parse arguments, dispatch to command handlers, report version and final outcome. Imports no domain package. |
| `workstation/internal/command` | One handler per command: phase wrappers, `artifact resolve`, `v2-install`. Delegates to `workstation/internal/resolve` or the phase scripts. |
| `workstation/internal/resolve` | Fetch a metadata description from a source, select the artifact and integrity material, return domain values. No CLI imports. |
| `workstation/internal/app` | `Application` struct with install/version capabilities. |
| `workstation/internal/setup` | `Setup step` sibling model with `Guard` and `Apply`. |
| `workstation/internal/artifact` | `Artifact` and its download capability. |
| `workstation/internal/integrity` | `Integrity`, `Checksums file`, `Resolve digest` and `Verify`. |
| `workstation/internal/metadata` | `Metadata` and its three forms: GitHub release, Homebrew formula, publisher manifest. |

Dependencies run one way: `cmd` → `workstation/internal/command` → `workstation/internal/resolve` →
domain packages. Domain packages never import the CLI or command layer.

Sequence:

1. Write failing Go tests from the existing parser fixtures and the acceptance
   scenarios: domain types, resolver behavior, parity and fail-closed cases.
2. Implement domain packages with the six-field `Application` struct, `Setup
   step`, `Artifact`, `Integrity`, `Checksums file` and `Metadata` forms.
3. Implement `workstation/internal/resolve` from scratch: fetch description, select artifact
   and integrity material, fail closed on missing, duplicate or malformed data.
4. Add command handlers: `artifact resolve` reports the resolved artifact without
   installing; `v2-install` runs the new path with an already-installed guard,
   parallel download, verification, staged replacement and setup steps.
5. Wire Go checks into `tests/test.sh` and `.github/workflows/test.yml`; Python
   parsers and shell phase tests stay in the legacy tier.
6. Update `docs/development-direction.md` to remove the delivered deferred item;
   ADR 0023 records the CLI amendment.

`setup/`, installed applications, the legacy `install` and `post-install`
commands, and the workstation boundary are unchanged.

## Data models

- `Application`: `Name`, `InstallMethod`, `Source`, `TargetVersion`,
  `InstallLocation`, `VersionCommand`. Methods: `Install(ctx) error`,
  `Version(ctx) (string, error)` with a sentinel for "not installed".
- `Setup step`: `Name`, `Target`, `Guard`. Method: `Apply(ctx) error`.
- `Artifact`: file name, version, architecture, download URL, format. Method:
  `Download(ctx) ([]byte, error)`.
- `Integrity`: algorithm, digest, material source. `Checksums file`: file name,
  URL, format. Methods: `Resolve digest`, `Verify(artifact, material) error`.
- `Metadata`: origin; forms for GitHub release, Homebrew formula and publisher
  manifest. Capability: `Resolve artifact`.
- No persisted state, schema migration or new dependency; Go stdlib supplies
  JSON, hashing and assertion parsing.

## API contracts

- CLI: existing `install`, `post-install` and `help` keep their arguments,
  streams and exit statuses. `artifact resolve <source>` prints the resolved
  artifact and integrity as JSON and installs nothing. `v2-install` runs the new
  path. `version` and `--version` report one CLI-level version.
- `Application.Install` starts with the installed guard and stages the verified
  artifact before final replacement. `Application.Version` returns MISSING to
  reports through a sentinel error, not a separate capability.
- `workstation/internal/resolve` returns `(Artifact, Integrity, error)` from a source
  description; every invalid input returns an error and no partial result.
- Each acceptance scenario in `spec.md` maps to a Go test, a CLI test or an
  unchanged shell phase test.

## Decisions

- `docs/decisions/0023-cli-command-surface.md`: the CLI gains contract-backed
  commands and a parallel install path; it supersedes ADR 0021 in prose. No
  other decision record is needed — the remaining choices implement the recorded
  domain model.

## Risks

- The legacy Python parsers remain the parity reference; fixtures must be shared
  so behavior comparison does not drift into output-string comparison.
- The inventory of roughly 47 setup scripts is an assumption; mapping a
  multi-product script to several Application entries may need adjustment during
  implementation.
- Two install paths coexist until verified binary delivery (#210); the new path
  is not usable from a fresh clone with only the documented commands.
- The command surface grows; each new command must be covered by a test.
- The standing sequence diagram uses Mermaid `alt` and `par` blocks not yet
  previewed on GitHub.
- Rollback is local: revert the Go packages, handlers, gate wiring and docs
  together; no published artifact or persisted state is changed.

## Assumptions

- Issue #203 is open with no pull request; the branch is based on develop after
  #204 and #207 merged. Source: GitHub issue list and local `git log`;
  verification: no open PR references the issue.
- Domain vocabulary and relationships are committed under `docs/domain/`.
  Source: those files; verification: each type traces to one model file.
- #190 remains open; physical setup-file splits are deferred and were proposed
  in an issue comment. Source: issue and comment; verification: no setup file is
  moved here.
- The Go toolchain pin is `toolchain go1.27.4`. Source: `go.mod`; verification:
  `tests/go-toolchain-test.sh`.
- The existing parser fixtures cover enough valid and invalid metadata to prove
  parity. Source: `tests/python/`; verification: the red Go tests consume the
  same fixtures.
