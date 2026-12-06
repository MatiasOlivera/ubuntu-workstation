# plan.md - `204-add-a-cli-for-install-and-post-install-commands`

## Architecture

One thin entry point and no new component layer. The CLI owns only command
dispatch and process forwarding; the phases keep all install behavior.

| Component | Responsibility | Change |
| --- | --- | --- |
| `cmd/ubuntu-workstation/` | Parse subcommands, locate the phase script, forward argv/environment/streams, propagate exit status | New `main.go` and `main_test.go`; standard library only |
| `provision/` | Unchanged Template Method phases | No files changed; existing contract checks keep guarding them (`tests/test.sh:96-142`) |
| Go tier in `tests/test.sh` | Run Go unit tests inside the existing gate | New explicit tier beside the other tiers; no auto-discovered shim |
| `tests/test.sh` | Build the CLI on the host, transfer it into the VM, invoke the phases through it | Extend the e2e section (`tests/test.sh:223-266`); no facade change |
| `docs/`, ADR | Record why the surface is source-only and where delivery went | New ADR 0021; remove the CLI item from `docs/development-direction.md`; no second doc restates the CLI's help; `README.md` untouched |

Sequence:

1. Rename the working branch to `feat/204-add-a-cli-for-install-and-post-install-commands`
   per `AGENTS.md:54-56`. No commit without explicit approval (`AGENTS.md:49-53`).
2. **Red:** add table-driven tests in `cmd/ubuntu-workstation/main_test.go` before
   `main.go`, plus the explicit Go tier in `tests/test.sh`. Confirm both fail
   because the command surface is absent, not because of a broken harness.
3. **Green:** add the smallest `main.go` that makes those tests pass.
4. Wire the Go tier into `tests/test.sh` and verify it fails red in the static suite.
5. Extend the Multipass e2e to build and transfer the host-built binary and run
   both phases through it, leaving environment and observability untouched.
6. Update docs in the same change: ADR 0021 and the deferred-work item in the
   development direction. Leave `README.md` and `DIAGRAMS.md` alone: a fresh
   clone still runs the documented phase scripts, so both remain accurate. The
   CLI's help and ADR 0021 already carry its commands and delivery status.
7. Run the full gate before the first local review: `./tests/test.sh`,
   `docker compose -f tests/compose.yml run --rm test`, then `./tests/test.sh --vm`
   (or `--vm --reuse` after a kept seed VM), per the `run-tests` skill.

## Data models

None. No persisted state, no migration, no new checksum entries. `go.mod` and
the empty `go.sum` stay as they are; no external Go dependency is introduced.

## API contracts

The command surface is the public interface; its text and status codes are the
contract the tests protect.

| Invocation | Behavior | Exit |
| --- | --- | --- |
| `ubuntu-workstation help` | Print usage listing `install`, `post-install`, `help` to stdout | 0 |
| `ubuntu-workstation install [args...]` | Run `<executable dir>/provision/install.sh` with the same args, inherited environment, stdin, stdout and stderr | phase status |
| `ubuntu-workstation post-install [args...]` | Same, for `provision/post-install.sh` | phase status |
| no command or unknown command | Print usage to stderr; run nothing | 2 |
| phase script missing or unstartable | Print an error naming the expected path to stderr; run nothing | 1 |

Implementation shape: `main` resolves its own path with `os.Executable()` and
calls a testable `run(args, exePath, stdin, stdout, stderr) int`; `run` joins the
executable's directory with `provision/<phase>.sh`, sets `Cmd.Stdin/Stdout/Stderr`
to the provided streams, leaves the environment inherited, and uses
`errors.As(..., *exec.ExitError)` with `ExitCode()` to forward a phase's status;
a signal death has no exit code and maps to status 1. Phases are invoked through
`/bin/bash`, so a checkout that carries them without the executable bit still
works, matching how the scripts were called before, and PATH cannot swap the
shell. A missing script is reported before
`Run`. No flags, config or path overrides.

`cmd/<name>/main.go` is the Go layout for one executable (Context7
`/websites/go_dev_doc`, `go.dev/doc/modules/layout`). `os/exec` stream fields and
`ExitError` are documented in Context7 `/golang/go` (`src/os/exec/exec.go`) and
`/golang/website` (`doc/go1.12.md`), both queried 2026-11-29.

## Verification design

`cmd/ubuntu-workstation/main_test.go` uses `t.TempDir()`, fake phase scripts and
buffers, so it never runs a real setup phase:

- `help` prints the expected usage and returns 0.
- no argument and an unknown argument print usage to stderr and return 2.
- both phase names resolve to their own script under the fake executable's
  directory; a fake script echoes its args, a known environment variable and
  stdin, and the test asserts the exact bytes reach the caller.
- a fake script exiting 7 makes `run` return 7.
- a missing script produces an error naming the expected path and returns 1.

`tests/test.sh` runs `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go test ./...` as
an explicit tier from the repository root, failing closed. `go test ./...`
covers every package (Context7 `/golang/website`, `doc/articles/go_command.html`,
queried 2026-11-29). This keeps the gate as the single place that knows about
test types; a shim under `tests/` would make a test runner look like a functional
test and add a second indirection. `tests/test.sh` auto-discovers `*-test.sh`
only as functional tests. The isolated image already carries the
pinned toolchain (`tests/Dockerfile:5,9,13-16`), and CI provisions it via
`actions/setup-go` (`.github/workflows/test.yml:17-22`), so no workflow change is
needed for the unit tests.

For e2e, extend `tests/test.sh` after the checkout tarball is built: run
`GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go build -o <tempdir>/ubuntu-workstation ./cmd/ubuntu-workstation`,
transfer that file to `/home/ubuntu/ubuntu-workstation/ubuntu-workstation` in the
VM, and make it executable. Replace the two trailing
`bash /home/ubuntu/ubuntu-workstation/provision/install.sh` and `.../post-install.sh`
commands passed to `tests/e2e-observability.sh` (`tests/test.sh:237-261`) with
the CLI and the same subcommand. All `OBSERVABILITY_*`, `CHEZMOI_*` and
`SKIP_UPGRADE` variables stay as they are; the phase scripts still emit the
existing span names (`provision/install.sh:30`, `provision/post-install.sh:23`), so
observability checks need no change. Clean up the temp directory with the
existing tarball cleanup. No Go is installed in the VM, so the ADR 0020 boundary
holds.

## Risks

- **No runnable binary on a fresh clone until #210.** Mitigation: `README.md`
  keeps the working commands and ADR 0021 records the delivery status. Accepted
  by the owner as a staged migration.
- **Forwarding drift.** A missed stream, environment or status would change
  observable phase behavior. Mitigation: fake-script unit tests assert bytes and
  status; e2e exercises the real phases through the CLI.
- **Phase lookup depends on binary placement.** The e2e harness places the binary
  beside the checkout; a missing phase fails with a named error instead of
  running another checkout's scripts. The eventual installer in #210 must
  preserve or deliberately replace that placement.
- **Host build in e2e.** The gate already fails closed when Go is absent or the
  pin is wrong (`tests/go-toolchain-test.sh:21-33`), so the build cannot silently
  use a different toolchain.
- **Target platform.** The gate host reports `linux/amd64` (`go version`,
  2026-11-29) and the VM uses the default image launched in `tests/test.sh:196`;
  the build runs on the gate host, so no cross-compilation flag is introduced
  here. A non-amd64 gate would need one, verified by the e2e phase.
- **Rollback.** Revert the source, tests, e2e wiring, ADR and docs together; no
  persistent state or published artifact is mutated by this change.

## Evidence and assumptions

Load-bearing claims are grounded as follows; the same sources are recorded with
verification steps in `spec.md` under **Assumptions**.

- Repository facts about phase scripts, gate discovery, Docker toolchain, CI
  setup and e2e transfer paths are cited above by file and line from the checkout
  at `a6936d0` (2026-11-29).
- Go API and layout claims are cited to Context7 queries performed 2026-11-29
  against Go 1.27.4, the version reported by `go version` and pinned in `go.mod`.
- The decision to deliver source only and defer packaging is the owner's answer
  during this session, recorded in ADR 0021 and tracked as issue #210.
- Estimates and preferences in this plan (thin CLI, no flags, no new directory)
  are design choices, not factual claims; they were confirmed by the owner.
