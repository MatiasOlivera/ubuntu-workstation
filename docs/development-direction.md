# Development direction

This document records the technical direction for developing this repository:
how it is authored, verified and released.

## Stack choices

Each choice names the source it was checked against.

| Concern | Choice | Trade-off | Rejected options | Source |
| --- | --- | --- | --- | --- |
| New development tooling | **Go** | A first-party compiler produces a standalone binary with no runtime to install on the target; dependencies are declared explicitly with checksums. Cost: a toolchain on developer machines, CI and Docker, and binaries that must be verified like the repository's other tools — both belong to a follow-up issue. | **TypeScript** — stronger type system, but needs a runtime bundler and embeds a JS engine. **Python** — a standalone binary needs third-party packaging and static checks stay optional. **Rust** — meets the same criteria, but JSON parsing and SHA-256 come from third-party crates where Go's standard library supplies both; its ownership model solves nothing for tooling that mostly orchestrates scripts. | [Go](https://go.dev/doc/effective_go), [Go modules](https://go.dev/ref/mod), [TypeScript](https://www.typescriptlang.org/docs/), [Python typing](https://typing.python.org/en/latest/spec/), [Rust JSON crate](https://docs.rs/serde_json), [Rust hash crate](https://docs.rs/sha2) |
| Install-time authoring | **Bash, unchanged** | Source-only scripts are checked as text without executing untrusted checkouts and need no install on the target. Cost: weak diagnostics and no general-purpose type system. Rewriting setup is a behavior change and out of scope. | Rewriting the setup in Go or Python — changes install behavior; belongs to a follow-up issue. | `AGENTS.md`, `tests/test.sh` |
| Existing JSON/digest parsers | **Python stdlib, grandfathered** | A JSON parser and a hash library validate release metadata at the trust boundary; static checking stays optional. | Immediate migration to Go — belongs to a follow-up issue. Adding a separate type checker — keeps checks optional. | `tests/python/`, `.github/workflows/test.yml`, [Python typing](https://typing.python.org/en/latest/spec/) |
| Declarative configuration | **chezmoi source state** | Desired config is stated once and rendered from templates. Its apply step is install-time; its source state is developed here. | — | `AGENTS.md`, `docs/dotfiles.md` |
| Verification | **Layered, unchanged**: syntax, contract and source-only checks, optional shellcheck, Bash functional tests, Python `unittest`, Docker isolation, Multipass e2e, file-first observability | Fail-closed and hermetic by default; no host mutation on the static path. Cost: several tiers to keep coherent. | A new test framework, formal schema linter or task runner — each adds a dependency without a demonstrated problem; existing equivalents cover the need. | `tests/test.sh`, `tests/AGENTS.md`, ADR 0001, ADR 0006, ADR 0009, ADR 0018 |
| Data store | **Flat files**: plain text, TSV and JSONL | Git-diffable, append-friendly, already the record contract for the observability stack; no service process. Cost: no cross-run SQL or multi-file transactions. | **SQLite, DuckDB, LMDB and bbolt** — binary diffs, new dependencies and unused concurrency. An embedded query layer stays an option if analysis outgrows grep. | `reports/`, `tests/observability/`, [SQLite](https://www.sqlite.org/serverless.html), [DuckDB](https://duckdb.org/docs/) |
| Delivery | **Unchanged**: GitHub Actions on `ubuntu-26.04`, Docker isolation on `ubuntu:26.04`, local Multipass e2e, pinned release tooling | Already recorded, verified and green. Cost: e2e remains a local check. | Changing CI provider or dropping the VM tier — no brief justification and conflicts with ADR 0006. | `.github/workflows/`, ADR 0001, ADR 0006, ADR 0010, ADR 0016, ADR 0017 |

## Component boundaries

These are system-shape boundaries. Each component owns one responsibility;
implementation detail and per-feature architecture belong to the issues that
implement changes.

| Component | Responsibility |
| --- | --- |
| `specs/` | The Constitution and per-issue artifacts; governs scope and decisions. |
| `docs/` | Live policies, decision archive, runbooks and this direction. |
| `setup/` | Imperative install steps, source-only by contract; the current partial Plugin boundary. |
| `dotfiles/` | Declarative desired configuration as chezmoi source state. |
| `tests/` and CI | Verification facade: static checks, isolated checks, e2e and run observability. |
| `reports/` | Read-only reporting of installed versions and gaps. |
| `scripts/` | Release orchestration entry points. |

The boundary that matters most: a development toolchain — Go, CI runners,
Docker and Multipass — never becomes a dependency of the installed workstation.
Install-time definitions stay in `setup/`, `dotfiles/` and their own policies.
The exact Go toolchain is pinned in `go.mod` and shared by developer machines,
CI and the isolated image; see
[ADR 0020](decisions/0020-go-development-toolchain-pin.md).

## Deferred work

- A typed application contract, completing the partial Plugin boundary, and
  migration of the existing Python parsers.
- A CLI wrapping the install and post-install entry points.
- Explicit dependency manifests replacing implicit global tools.
- Durable, resumable install steps — in scope as a follow-up issue, not
  implemented here.
- A shell test runner replacing flat Bash test scripts.
