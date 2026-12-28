# Development direction

This document records the technical direction for developing this repository:
how it is authored, verified and released.

## Stack choices

Each choice names the source it was checked against.

| Concern | Choice | Trade-off | Rejected options | Source |
| --- | --- | --- | --- | --- |
| New development tooling | **Go** | A first-party compiler produces a standalone binary with no runtime to install on the target; dependencies are declared explicitly with checksums. Cost: a toolchain on developer machines, CI and Docker, plus a release-time build and verification path; the toolchain never lands on the installed workstation. | **TypeScript** — stronger type system, but needs a runtime bundler and embeds a JS engine. **Python** — a standalone binary needs third-party packaging and static checks stay optional. **Rust** — meets the same criteria, but JSON parsing and SHA-256 come from third-party crates where Go's standard library supplies both; its ownership model solves nothing for tooling that mostly orchestrates scripts. | [Go](https://go.dev/doc/effective_go), [Go modules](https://go.dev/ref/mod), [TypeScript](https://www.typescriptlang.org/docs/), [Python typing](https://typing.python.org/en/latest/spec/), [Rust JSON crate](https://docs.rs/serde_json), [Rust hash crate](https://docs.rs/sha2) |
| Install-time authoring | **Go for phases and capabilities** | The CLI owns ordered steps, capability verbs and reports behind typed contracts; the installed workstation gains no toolchain. Cost: the toolchain is a development concern built and verified through the release path. | Bash phase orchestration — left a second implementation and stringly typed dispatch. | `workstation/internal/phase`, `workstation/internal/capability`, `tests/test.sh` |
| Release-metadata parsers | **Go, standard library only** | The resolver validates GitHub release, Homebrew formula and publisher manifest metadata at the trust boundary with injected fetches. | Python parsers — retired once their fixtures were ported to Go table-driven tests. | `workstation/internal/metadata`, `workstation/internal/resolve` |
| Declarative configuration | **chezmoi source state** | Desired config is stated once and rendered from templates. Its apply step is install-time; its source state is developed here. | — | `AGENTS.md`, `docs/dotfiles.md` |
| Verification | **Layered**: shell syntax checks, shellcheck, `bats` functional tests, hermetic Go tests, Docker isolation, Multipass e2e, file-first observability | Fail-closed and hermetic by default; no host mutation on the static path. Cost: several tiers to keep coherent and one declared runner toolchain. | A new test framework, formal schema linter or task runner without a demonstrated problem — the functional-test exception is recorded in ADR 0022. | `tests/test.sh`, `tests/AGENTS.md`, ADR 0001, ADR 0006, ADR 0009, ADR 0018, ADR 0022 |
| Data store | **Flat files** for versioned manifests and observability records (`TSV`/`JSONL`); **embedded SQLite** for local resumable progress state (ADR 0039) | Git-diffable manifests and append-friendly observability records without a service process; SQLite gives atomic per-step progress and run attribution under `$XDG_STATE_HOME`. | **SQLite, DuckDB, LMDB and bbolt** for manifests/observability; flat files for multi-run progress state (superseded by ADR 0039). | `workstation/internal/manifest/data/`, `observability/`, `docs/decisions/0039-install-progress-persistence.md` |
| Delivery | **Unchanged**: GitHub Actions on `ubuntu-26.04`, Docker isolation on `ubuntu:26.04`, local Multipass e2e, pinned release tooling | Already recorded, verified and green. Cost: e2e remains a local check. | Changing CI provider or dropping the VM tier — no brief justification and conflicts with ADR 0006. | `.github/workflows/`, ADR 0001, ADR 0006, ADR 0010, ADR 0016, ADR 0017 |

## Component boundaries

These are system-shape boundaries. Each component owns one responsibility;
implementation detail and per-feature architecture belong to the issues that
implement changes.

| Component | Responsibility |
| --- | --- |
| `specs/` | The Constitution and per-issue artifacts; governs scope and decisions. |
| `docs/` | Live policies, decision archive, runbooks and this direction. |
| `dotfiles/` | Declarative desired configuration as chezmoi source state. |
| `tests/` and CI | Verification facade: static checks, isolated checks and e2e. |
| `observability/` | Run observability: shell instrumentation, PATH shims, collector stack, durable records and dashboards. |
| `workstation/` | Go-owned phases, capabilities, conformance reports, gaps inventory and embedded manifests. |
| `scripts/` | Release orchestration entry points. |

The boundary that matters most: a development toolchain — Go, CI runners,
Docker and Multipass — never becomes a dependency of the installed workstation.
Install-time definitions stay in `workstation/`, `dotfiles/` and their own policies.
Why the development toolchain is pinned is recorded in
[ADR 0020](decisions/0020-go-development-toolchain-pin.md). Local work and CI
use one declared container environment rather than host-installed tools; the
choice is recorded in [ADR 0024](decisions/0024-development-environment-declaration.md).

## Deferred work

- Durable, resumable install steps — implemented in `workstation/internal/phase` (ADR 0039).
