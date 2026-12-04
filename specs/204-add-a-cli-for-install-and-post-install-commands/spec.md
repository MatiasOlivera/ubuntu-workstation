# spec.md - `204-add-a-cli-for-install-and-post-install-commands`

## Context

Issue #204: the owner runs the install and post-install phases as two separate
scripts, with no single place to discover the commands or add shared behavior.
The goal is one command interface that can grow further commands and later become
the entry point for resumable installs (#206). The phase scripts themselves are
not part of the requested change: what they install and how they behave must stay
the same.

The approach was settled with the owner before specification: a Go CLI source
tree in `cmd/ubuntu-workstation/`, exposing `install`, `post-install` and `help`,
built and tested with the pinned toolchain from #202 but with no released binary
in this change. Binary build, delivery and verified use are tracked separately in
#210. The Bash phases stay source-only and unchanged; the CLI locates them
relative to its own location and forwards arguments, environment and streams.
Rejected alternatives: a Bash-only entry point (Bash is not the intended
language for new general-purpose tooling here), a released binary in this issue
(pulls deferred verification work into scope), and a CWD-relative script lookup
(breaks when the CLI is invoked from another directory).

## User stories

- As the owner, I want one command with a named subcommand for each setup phase,
  so I do not have to remember two script paths.
- As the owner, I want `help` to list the available commands, so I can discover
  the command surface without reading the source.
- As the owner, I want running a phase through the CLI to produce exactly the
  output and result I get from the script today, so the new entry point changes
  nothing about the setup itself.
- As the owner, I want the CLI to find its phases regardless of my working
  directory, so I can invoke it by its path from anywhere.
- As the owner, I want an unknown or missing command to fail with usage and a
  nonzero status, so a typo never silently does nothing.
- As a developer, I want the CLI covered by the existing test gate, so a broken
  command surface fails before it reaches the owner.
- As a maintainer, I want a fresh install to install no Go toolchain and the
  fresh-clone instructions to keep working, so the development toolchain stays
  a development concern.
- As a maintainer, I want the deferred binary delivery recorded as #210, so this
  change can ship the command surface without losing the follow-up.

## Acceptance criteria (BDD)

```gherkin
Scenario: one command exposes both setup phases
  Given a CLI built from this checkout
  When I ask for the install phase, the post-install phase or help
  Then each is available as a named command
  And help lists the available commands

Scenario: the install phase behaves exactly as before
  Given a machine ready for the install phase
  When I run install through the CLI with the same environment and arguments as the script
  Then the phase output is unchanged
  And the CLI exits with the phase's exit status
  And every prompt and environment variable reaches the phase

Scenario: the post-install phase behaves exactly as before
  Given a machine ready for the post-install phase
  When I run post-install through the CLI with the same environment and arguments as the script
  Then the phase output is unchanged
  And the CLI exits with the phase's exit status
  And every prompt and environment variable reaches the phase

Scenario: the CLI works from any working directory
  Given the CLI built beside the checkout
  When I invoke it by absolute path from a different directory
  Then it runs the phase belonging to that checkout
  And a missing phase reports a clear error instead of running anything else

Scenario: an unknown command fails clearly
  Given the CLI
  When I run an unknown command or no command at all
  Then it prints usage
  And it exits with a failure status

Scenario: the CLI is verified without Go on the target
  Given a checkout and a development machine with the pinned Go toolchain
  When the full test gate runs
  Then the CLI's own tests pass
  And the end-to-end phases run through the CLI on a machine with no Go installed

Scenario: fresh-machine instructions remain truthful
  Given a fresh clone and no released CLI binary
  When I read the installation instructions
  Then they still show the setup commands that work from a fresh clone today
  And the CLI's help lists its own commands without a second doc restating them

Scenario: the installed workstation gains no Go dependency
  Given a fresh install performed through the CLI
  When the phases finish
  Then no Go toolchain was installed on the target machine

Scenario: the full gate stays green
  Given the complete change
  When I run the full test gate
  Then every tier passes
  And no existing check is skipped or weakened
```

## Constraints

- [ ] Go source only: `cmd/ubuntu-workstation/` with unit tests; no compiled
      binary, release asset or release-workflow change (tracked in #210).
- [ ] Subcommands are exactly `install`, `post-install` and `help`.
- [ ] The CLI is built with the pinned toolchain, uses only the standard library,
      and adds no dependency or checksum entry.
- [ ] `provision/install.sh`, `provision/post-install.sh` and their libraries are
      unchanged; phase behavior, output, prompts and environment handling stay
      the same.
- [ ] Phases are located relative to the CLI's own location, not the working
      directory; a missing phase fails with a clear message.
- [ ] No Go toolchain is installed on the target workstation (ADR 0020 and
      `docs/development-direction.md`); the e2e VM receives a host-built binary.
- [ ] `README.md` keeps the script-based fresh-clone commands; the CLI's help is
      the source of truth for its commands and ADR 0021 records why delivery is
      deferred. No new doc restates what the code already declares.
- [ ] Documentation invalidated by the change lands in the same PR.
- [ ] Changes follow the repo's tests-first contract: red check before the code,
      green via the smallest change, full gate before review.
- [ ] The full test gate stays green.

## Assumptions

- `go1.27.4` is installed and pinned in `go.mod`; source: `go version` on
  2026-11-29 and `go.mod:3`; verification: the Go tier in `tests/test.sh` runs it
  with `GOTOOLCHAIN=local GOPROXY=off` and fails when it is absent or wrong.
- `cmd/<name>/main.go` is the Go layout for a single executable; source: Context7
  `/websites/go_dev_doc` (`go.dev/doc/modules/layout`) queried 2026-11-29;
  verification: `go build ./cmd/ubuntu-workstation` succeeds.
- `os/exec.Cmd` forwards streams when `Stdin`, `Stdout` and `Stderr` are set to
  the process streams, and `ExitError` exposes the child's status through
  `ExitCode`; source: Context7 `/golang/go` (`src/os/exec/exec.go`) and
  `/golang/website` (`go1.12.md`) queried 2026-11-29; verification: unit tests
  run a fake phase script and assert its output, environment and exit status
  reach the caller unchanged.
- `go test ./...` runs every package in the module; source: Context7
  `/golang/website` (`doc/articles/go_command.html`) queried 2026-11-29;
  verification: the Go tier in `tests/test.sh` runs it inside the existing gate.
- The isolated test image already has the pinned Go toolchain on `PATH`; source:
  `tests/Dockerfile:5,9,13-16`; verification: the Docker-isolated gate runs the
  Go tier without installing anything at test time.
- `tests/test.sh` declares test tiers explicitly and auto-discovers `*-test.sh`
  only as functional tests; the Go check belongs in the facade rather than in a
  shell shim that only calls `go test`; source: `tests/test.sh`, read 2026-11-29;
  verification: a local gate run reports `ok: go test ./...`.
- The Multipass e2e transfers the checkout to
  `/home/ubuntu/ubuntu-workstation`; source: `tests/test.sh:224-233`;
  verification: the harness transfers a host-built binary next to the checkout
  and invokes the CLI there in the VM.
- Issue #210 was created on 2026-11-29 to track verified binary delivery;
  source: `gh issue view 210 --repo MatiasOlivera/ubuntu-workstation`;
  verification: the spec and docs reference it rather than doing the work here.
