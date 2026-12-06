# CLI command surface and delivery

- Status: accepted
- Deciders: Matias Olivera
- Date: 2026-11-29

## Context and Problem Statement

The two setup phases are separate scripts with no stable command surface and no
place to add shared behavior. A CLI is also the intended entry point for
resumable installs. New general-purpose tooling is written in Go, but the
development direction defers verified binary distribution, and the workstation
must not gain a Go dependency. The decision is how to introduce the command
surface now without pulling deferred delivery work into the same change.

## Decision Drivers

- One discoverable command interface for both phases, able to grow more commands.
- Setup behavior and output stay unchanged.
- The installed workstation gains no development toolchain.
- Verification stays inside the existing gate.
- Deferred distribution work remains explicit rather than silently assumed.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Bash-only entry point | Lost: Bash is not the intended language for new general-purpose tooling here, even though it needs no distribution | No binary work, but no migration step toward Go tooling |
| Go command surface with a packaged, verified binary now | Lost: pulls deferred distribution and integrity work into this change | Release and verification work in the same scope as the command surface |
| Go command surface as source only now, packaging deferred | Won: establishes the stable interface and starts the migration without changing the workstation boundary | Owner cannot use the command from a fresh clone until packaging ships |

## Decision Outcome

Chosen option: **a Go command surface delivered as source only**, because it
establishes the stable interface now while leaving distribution and integrity
work to its own tracked follow-up. The setup phases remain the behavior being
wrapped; they are not rewritten. The command surface is built and tested with
the pinned development toolchain, and packaged, verified delivery is tracked in
#210. The installed workstation remains free of Go.

### Positive Consequences

- The owner sees one command interface with named phase commands and help.
- Later resumable installs and other commands have a stable place to attach.
- No change to what the phases install or to their observable behavior.
- No new dependency on the target machine and no release-automation change here.

### Negative Consequences

- A fresh clone still uses the documented setup commands until #210 ships; the
  new command is available only where the pinned toolchain can build it.
- The build-and-test path must place the built command beside the checkout so
  the phase lookup resolves correctly, which constrains the eventual installer.
- Argument, stream and exit-status forwarding becomes a contract that tests must
  protect, since the CLI adds no behavior of its own.
