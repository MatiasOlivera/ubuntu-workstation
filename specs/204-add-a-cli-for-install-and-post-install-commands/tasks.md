# tasks.md - `204-add-a-cli-for-install-and-post-install-commands`

| ID | Done | Task | Depends on | Type | Verification |
| --- | --- | --- | --- | --- | --- |
| 1 | [x] | Record the source-only CLI delivery decision in `docs/decisions/0021-cli-command-surface-and-delivery.md` | — | Manual | Read the record: status, options, outcome and `docs/decisions/0021-cli-command-surface-and-delivery.md` match ADR 0021 conventions |
| 2 | [x] | Rename the branch to `feat/204-add-a-cli-for-install-and-post-install-commands` | — | Manual | `git branch --show-current` reported the new name (`AGENTS.md:54-56`) |
| 3 | [x] | Add failing table-driven tests in `cmd/ubuntu-workstation/main_test.go` for help, usage on unknown/missing command, phase dispatch and script path, argument/environment/stdin passthrough, exit-status forwarding and a missing phase | 2 | Automated | `go test ./cmd/ubuntu-workstation` failed red with `undefined: run`, confirming the contract was absent |
| 4 | [x] | Add an explicit Go tier to `tests/test.sh` running `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test ./...` from the repository root | 3 | Automated | `./tests/test.sh` fails red on the missing contract with `FAIL: go test ./...`; no shell shim under `tests/` |
| 5 | [x] | Add `cmd/ubuntu-workstation/main.go`: `install`, `post-install`, `help`; binary-relative phase lookup; inherited environment and streams; forwarded exit status; clear errors | 3, 4 | Automated | `go test ./cmd/ubuntu-workstation -v` and `./tests/test.sh` pass green; `go build ./cmd/ubuntu-workstation` succeeds |
| 6 | [x] | Extend the Multipass e2e to build the CLI on the host, transfer it beside the checkout in the VM, and invoke both phases through it with unchanged environment and observability | 5 | Automated | `./tests/test.sh --vm` passed both phase checks via the CLI; no Go was installed in the VM |
| 7 | [x] | Remove the delivered CLI item from the deferred work in `docs/development-direction.md`; keep ADR 0021 as the record of source-only delivery | 5 | Manual | Read the deferred-work list: no CLI item remains; no new doc restates the CLI's help; `README.md` and `DIAGRAMS.md` are unchanged |
| 8 | [x] | Run the full gate before review: static suite, Docker-isolated suite, then e2e | 6, 7 | Automated | `./tests/test.sh` and `docker compose -f tests/compose.yml run --rm test` passed on final code; `./tests/test.sh --vm` passed at task 6 on the same final code (only docs changed since) |
| 9 | [x] | Self-review the change against every acceptance scenario in `specs/204-add-a-cli-for-install-and-post-install-commands/spec.md` | 8 | Manual | Reviewed `a6936d0..HEAD`: all nine scenarios hold; no setup script, README, DIAGRAMS, go.mod or go.sum changed |
| 10 | [x] | Return a normal failure status when a phase dies from a signal | 9 | Automated | `go test ./cmd/ubuntu-workstation` passes with a self-signalling fake phase expecting status 1 |
| 11 | [x] | Invoke `/bin/bash` explicitly so PATH cannot swap the shell | 10 | Automated | `go test ./cmd/ubuntu-workstation` passes with a fake `bash` earlier in PATH that is never used |
| 12 | [x] | Reject extra arguments to `help` with usage and status 2 | 11 | Automated | `go test ./cmd/ubuntu-workstation` passes on `help extra` with usage and status 2 |
| 13 | [x] | Drop the unused return value from the test helper | 12 | Automated | `go test ./cmd/ubuntu-workstation` stays green; no caller used the path |
| 14 | [ ] | Rerun the full gate after review fixes | 13 | Automated | `./tests/test.sh`, Docker-isolated suite and `./tests/test.sh --vm` pass |
