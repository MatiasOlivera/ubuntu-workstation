# tasks.md — `0229-model-application-dependencies`

| ID  | Done | Task | Depends on | Type      | Verification |
| --- | ---- | ---- | ---------- | --------- | ------------ |
| 1   | [x]  | Record the graph-ownership and install-boundary decisions in `docs/decisions/0028` and `0029` | - | Manual | Both records are accepted, option-neutral, and name the superseded point in ADR 0027 |
| 2   | [x]  | Add the Package model and the dependency relationship with cardinality to `docs/domain/` | 1 | Manual | Read `docs/domain/package.md` and `docs/domain/README.md`; concepts only, no implementation detail |
| 3   | [x]  | Write failing Go tests for declaration parsing, deduplication, cycle detection and unknown targets | 1 | Automated | `cd workstation && go test ./internal/dependency/...` fails red on the missing model |
| 4   | [x]  | Implement the Go graph model and resolver | 3 | Automated | `cd workstation && go test ./internal/dependency/...` passes green |
| 5   | [ ]  | Write failing CLI tests for dependency resolution, install ordering and the stale-binary guard | 4 | Automated | `cd workstation && go test ./internal/command/...` fails red |
| 6   | [ ]  | Add the `dependency install` command, wire it before the install phase, and guard direct phase invocation | 5 | Automated | `cd workstation && go test ./internal/command/...` green; `bats tests/dependency-install.bats` green |
| 7   | [ ]  | Add one guarded Bash leaf per support package under `provision/package/` | 2, 6 | Automated | `bats tests/dependency-install.bats` asserts install-once and skip-on-rerun for a leaf |
| 8   | [ ]  | Write colocated dependency declarations for application, repository and task capabilities | 7 | Automated | `tests/dependency-declaration-check.sh` lists each declaration's owner and target without errors |
| 9   | [ ]  | Add the text-only declaration check to the static gate with malformed-input fixtures | 8 | Automated | `bats tests/dependency-declaration.bats` green; `./tests/test.sh` static tiers pass |
| 10  | [ ]  | Remove imperative dependency functions and inline support-package installs from capabilities | 8, 9 | Automated | `./tests/test.sh` full static and functional gate passes with unchanged reports |
| 11  | [ ]  | Replace the imperative dependency rule in the setup skill contract | 10 | Manual | Read `.agents/skills/install-package/SKILL.md`: declarations and leaves are described, old rule is gone |
| 12  | [ ]  | Run the full gate including Docker and a fresh VM | 11 | Automated | `./tests/test.sh`, `docker compose -f tests/compose.yml run --rm test`, `./tests/test.sh --vm` |
| 13  | [ ]  | Verify the published CLI after the promotion release | 12 | Manual | Remove `./uw`, run `bash uw.sh`, then `./uw help` lists the dependency command and a fresh install succeeds |
