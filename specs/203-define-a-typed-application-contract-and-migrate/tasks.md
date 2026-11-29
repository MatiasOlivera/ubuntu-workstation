# tasks.md - `203-define-a-typed-application-contract-and-migrate`

| ID  | Done | Task | Depends on | Type | Verification |
| --- | ---- | ---- | ---------- | ---- | ------------ |
| 1   | [x]  | Record ADR 0023 amending the CLI command-surface decision | - | Manual | `docs/decisions/0023-cli-command-surface.md` exists and names supersession in prose. |
| 2   | [x]  | Add failing Go tests from the existing parser fixtures for domain types, resolution behavior, parity and fail-closed cases | - | Automated | `go test ./...` fails with named unmet behaviors before implementation. |
| 3   | [x]  | Implement `Application` with the six properties, `Install` guard, `Version` sentinel and staged replacement | 2 | Automated | `go test ./internal/app` passes and covers skip, missing version and stage-before-replace. |
| 4   | [x]  | Implement the `Setup step` sibling model with `Name`, `Target`, `Guard` and `Apply` | 2 | Automated | `go test ./internal/setup` passes. |
| 5   | [x]  | Implement `Artifact`, `Integrity`, `Checksums file`, digest resolution and verification | 2 | Automated | `go test ./internal/artifact ./internal/integrity` passes with tampered-input cases. |
| 6   | [x]  | Implement `Metadata` with GitHub release, Homebrew formula and publisher-manifest forms | 5 | Automated | `go test ./internal/metadata` passes on the existing fixtures. |
| 7   | [x]  | Implement `workstation/internal/resolve` from scratch to select an artifact and integrity material or fail closed | 6 | Automated | `go test ./internal/resolve` proves behavior parity with fixture outcomes. |
| 8   | [x]  | Add `tests/go-test.sh` and wire Go checks into the local gate and CI | 7 | Automated | `bash tests/go-test.sh` and the static CI job pass after the full gate. |
| 9   | [x]  | Add `workstation/internal/command` handlers and the `artifact resolve` command; `workstation/cmd/` imports no domain package | 3, 4, 7 | Automated | Extended `cmd/ubuntu-workstation/main_test.go` passes and a grep check finds no domain import in `workstation/cmd/`. |
| 10  | [x]  | Add the parallel `v2-install` path with guard, parallel fetch, verification, staging and setup steps | 9 | Automated | Hermetic CLI tests pass and legacy phase tests remain unchanged. |
| 11  | [x]  | Remove the delivered typed-contract item from `docs/development-direction.md` | 10 | Manual | Read the deferred-work section: the item is gone and the remaining items are untouched. |
| 12  | [x]  | Self-review against the acceptance scenarios and run the full gate | 11 | Manual | Each scenario is marked satisfied; the Docker-isolated full gate passes; CI jobs are checked after push. |
