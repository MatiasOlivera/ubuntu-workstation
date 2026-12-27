# spec.md - `0227-migrate-legacy-bash-and-python-capabilities-to-go`

## Context

Issue #227 is the last step in the sequence settled by #190, #225 and ADR 0027–0032. The capability boundary and domain vocabulary are stable, the Go domain contracts already match them, and a verified CLI binary can reach a fresh machine without installing Go. Today the capability implementations are still Bash, with nine Python release-metadata parsers at the trust boundary, and the Go CLI only delegates its phase commands back to Bash.

The owner decided that Go drives the whole install and post-install phases, including the conformance reports. The migration is one umbrella issue with follow-up issues in this order: repositories, packages, tasks, simple applications, then parser-backed applications. Legacy implementation is deleted capability by capability after parity is demonstrated; it is not kept as a fallback. Installed applications, installed configuration, domain models and capability boundaries do not change.

## User stories

- As the owner, I want a fresh machine to end up in exactly the same defined state after the migration, so my next rebuild stays trustworthy.
- As the owner, I want the conformance report output to stay identical, so I can keep comparing runs across this change.
- As the owner, I want artifact integrity decisions unchanged, so a bad download is still rejected before it is used.
- As the owner, I want no Go toolchain on the installed workstation, so the development toolchain stays a development concern.
- As a maintainer, I want each capability implemented once in Go behind the domain verb of its model, so a reader can map code to the vocabulary without translation.
- As a maintainer, I want legacy Bash and Python removed as soon as a capability reaches parity, so there is no second implementation to maintain.
- As a maintainer, I want staged, independently verifiable changes, so a regression is attributable to one capability family.
- As a maintainer, I want the typed contract and domain models untouched, so this change does not reopen settled decisions.

## Acceptance criteria (BDD)

```gherkin
Scenario: a fresh machine reaches the same defined state
  Given a fresh Ubuntu machine and this checkout
  When the owner runs one install command and one post-install command
  Then the same applications, packages, repositories and configuration are present as before
  And the installed versions match the pre-migration result

Scenario: reports stay identical after being ported to Go
  Given the report output captured before the migration
  When the Go implementation generates the version, configuration and summary reports
  Then the output is byte-identical
  And every report row is still owned by its capability manifest

Scenario: integrity decisions are unchanged
  Given a valid artifact with its integrity material and a tampered artifact
  When the Go implementation resolves and verifies both
  Then the valid artifact is accepted and installed
  And the tampered artifact or missing digest is rejected before installation
  And the installed application is left intact on failure

Scenario: a rerun converges without reinstalling
  Given a machine already set up by the migrated CLI
  When the owner runs the same commands again
  Then installed applications and configuration are left alone
  And the report output is unchanged

Scenario: every capability implements its model verb
  Given a repository, package, task, simple application or parser-backed application capability
  When the phase invokes that capability
  Then it performs the same register, install, apply/guard or install/version action as before
  And a guard still reports PRESENT, MISSING or NOT VERIFIABLE

Scenario: a stage removes its legacy implementation
  Given one migration stage is complete
  When a maintainer inspects that capability family
  Then no Bash or Python implementation of it remains
  And its behavior tests and report ownership remain with the capability

Scenario: no workstation dependency is added
  Given a fresh install performed through the migrated CLI
  When the owner inspects the installed machine
  Then no Go toolchain or new runtime is installed
  And the CLI binary runs from the checkout without source code

Scenario: the staged migration stays green at every step
  Given any completed migration stage
  When the full test gate runs locally and in CI
  Then every tier passes, including the fresh-install check
  And no check is skipped or weakened
```

## Constraints

- [ ] The Constitution's hard constraints hold: rerun-safe convergence and one source of truth per environment fact.
- [ ] Installed applications, installed configuration, installed versions and conformance report output do not change.
- [ ] The domain models, capability boundaries and typed contracts from #225 / ADR 0032 are not redesigned; the vocabulary authority stays `docs/domain/`.
- [ ] Go drives install and post-install orchestration, capability implementations and report generation; no Bash phase script remains at the end of the migration.
- [ ] The report generator is ported first, before capability implementations. Until a capability is migrated, a temporary check bridge calls its legacy Bash version/guard checker; the bridge loses one capability per stage and is deleted with the last legacy checker. Report output stays identical at every stage.
- [ ] The migration is staged as repositories → packages → tasks → simple applications → parser-backed applications, one follow-up issue and change per stage under this umbrella issue.
- [ ] The six staged follow-up issues are filed during planning, before implementation starts.
- [ ] Legacy Bash/Python code for a stage is deleted only after its old behavior tests and parity checks pass; no dual implementation is retained as a fallback.
- [ ] New and touched Go code follows idiomatic Go conventions: standard `cmd/`/`internal/` layout, short lowercase package names, name-first doc comments, wrapped sentinel errors, context-first cancellation, table-driven tests with `testdata/` fixtures, and passing `gofmt -l` and `go vet ./...`. Parity is observable behavior, not a copied Bash structure; stringly typed dispatch and Bash-style annotations are not carried into domain code.
- [ ] A prerequisite Go baseline change lands before any migration stage, so existing Go code already follows the doc-comment convention and the gate checks `gofmt` and `go vet`. Migration stages do not carry unrelated style cleanup.
- [ ] No new Python code is written. Temporary changes to the grandfathered parsers stay standard-library-only and follow PEP 8 conventions; no dependency or type-checker configuration is added. Python fixtures are ported to Go table-driven tests before the parsers are deleted.
- [ ] The development toolchain never becomes a workstation dependency; the CLI is delivered and verified through the existing release path.
- [ ] Go uses the standard library only; no new module dependency is added.
- [ ] Verification is hermetic on the static path; system-mutating behavior is exercised only in Docker or a fresh VM.
- [ ] Documentation invalidated by the migration, including the development-direction language choice, is updated in the same staged change.
- [ ] Parallel installation execution is out of scope and is tracked in #247, which is blocked by this issue.
- [ ] Out of scope: changing installed applications or configuration, redesigning domain models or capability boundaries, and the helpers rename or boundary reorganisation.

## Assumptions

None.
