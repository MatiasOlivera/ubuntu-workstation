# spec.md - `210-build-and-verify-a-distributable-cli-binary`

## Context

Issue #210: #204 delivered the CLI (`install`, `post-install`, `help`) as Go
source only, so a fresh machine cannot run it without a Go toolchain. The owner
needs one verified CLI command for each phase from a fresh clone. The binary must
be built and published by the release path, carry a recorded digest that is
checked before use, and must not put Go on the installed workstation (ADR 0020).
The setup phases themselves keep their behavior. The cost of binary verification
was deferred in `docs/development-direction.md`; this issue pays it.

The approach was settled with the owner before specification: build inside the
declared container from the root `Dockerfile` so the release binary uses the
exact toolchain pin the gate enforces; publish a `linux/amd64` binary with its
SHA-256 checksum as release assets; give the owner a one-time bootstrap script
at the repository root (`bash uw.sh`) that downloads the latest published
release, verifies it and installs `./uw`, after which each phase is one CLI
command. A self-verifying wrapper was considered and rejected to keep
download/verify separate from CLI use. Pinning a release version in the repo was
considered and rejected: the digest travels with the release, so "latest" is
both shorter to maintain and still verified. README edits are explicitly
authorized for this issue.

## User stories

- As the owner, I want a released CLI binary for my machine so I can run the setup phases on a fresh install without installing Go.
- As the owner, I want the binary's digest recorded with the release and checked before it is installed, so I never execute bytes that failed verification.
- As the owner, I want a one-time bootstrap step followed by one CLI command per phase, so the fresh-clone path is short and the phase commands stay simple.
- As the owner, I want a clear failure when the digest is missing or wrong, so a broken download stops before anything runs.
- As the owner, I want a second bootstrap run to leave an already-installed CLI alone, so rerunning is safe.
- As the owner, I want the installation instructions to show the bootstrap step and one CLI command per phase, so I do not have to derive them from the source.
- As a maintainer, I want the release binary built with the same pinned toolchain the gate uses, so the published artifact matches what was tested.
- As a maintainer, I want the release and bootstrap contracts covered by hermetic checks, so a missing asset, a missing checksum or a changed command fails the gate.
- As a maintainer, I want no Go toolchain installed on the target workstation and no change to the setup phases, so the development boundary and install behavior stay intact.

## Acceptance criteria (BDD)

```gherkin
Scenario: a released CLI binary is available without Go
  Given a fresh Ubuntu machine with no Go toolchain
  When I bootstrap a clone of a released version and ask the CLI for help
  Then the CLI runs and lists its commands
  And no Go toolchain was installed

Scenario: one CLI command for each phase from a fresh clone
  Given a fresh clone after the one-time bootstrap
  When I run the install command and the post-install command
  Then each phase produces the same output and exit status as its script today
  And each phase is invoked with a single CLI command

Scenario: integrity is checked before use
  Given a download whose bytes do not match the digest recorded with the release
  When I run the bootstrap
  Then no binary is installed and no CLI command is run
  And the failure names the checksum problem

Scenario: missing integrity material fails closed
  Given a release without a usable recorded digest
  When I run the bootstrap
  Then it fails with a clear error before installing anything

Scenario: bootstrap is rerun-safe
  Given a checkout where the CLI has already been installed
  When I run the bootstrap again
  Then the installed binary is left unchanged
  And nothing is downloaded

Scenario: instructions show the fresh-clone path
  Given a fresh clone
  When I read the installation instructions
  Then they show the one-time bootstrap step
  And they show exactly one CLI command for each phase

Scenario: release assets are published together
  Given a promotion that passed the full gate
  When the release is published
  Then the CLI binary for the target platform is available on the release
  And its digest is available as a separate asset

Scenario: the published binary matches the tested toolchain
  Given the full gate has passed on a commit
  When that commit is released
  Then the published binary is built with the toolchain pinned for the gate

Scenario: the full gate stays green
  Given the complete change
  When the full test gate runs
  Then every tier passes
  And no existing check is skipped or weakened
```

## Constraints

- [ ] Build the binary in the release path from the declared container; derive the Go version from the `toolchain` pin in `go.mod`. No new version declaration and no Go installed on the release host beyond that container.
- [ ] Publish one `linux/amd64` CLI binary and its SHA-256 checksum as release assets; the checksum is generated from the exact published bytes.
- [ ] The bootstrap lives at the repository root as `uw.sh`, is invoked as `bash uw.sh`, and fetches the latest published release.
- [ ] Bootstrap verifies with the recorded checksum before installing or executing anything and fails closed on missing or mismatching material.
- [ ] Bootstrap is rerun-safe: an already-installed CLI is left unchanged.
- [ ] Keep Go off the installed workstation (ADR 0020); leave `provision/`, `dotfiles/` and install behavior unchanged.
- [ ] No compiled binary is committed to the repository and no credential or token is stored in it.
- [ ] `README.md` may be edited: installation instructions show the bootstrap step and one CLI command per phase. The CLI's help remains the source of truth for its command list.
- [ ] Gate additions are hermetic: static checks read files or use stubs; no live release, network or credentials.
- [ ] Documentation invalidated by the change lands in the same PR; live records only, not historical specs or decisions.
- [ ] The full test gate stays green.

## Assumptions

- `releases/latest/download/<asset>` serves the newest published release asset over HTTPS on a fresh Ubuntu machine; source: the repository's existing `browser_download_url` release-asset pattern in `workstation/internal/metadata` and GitHub's documented release download path; verification: exercise the download in the e2e VM and assert the bootstrap target in a hermetic check. Provisional until verified.
- The target platform is `linux/amd64`; source: `tests/docker/install-go.sh` names only `linux/amd64` and the #204 plan records the gate host as `linux/amd64`; verification: the release build produces that artifact and the asset name records it.
- `sha256sum -c` is available on a fresh Ubuntu 26.04 machine (coreutils); source: Ubuntu base image behavior; verification: the bootstrap is exercised in the e2e VM.
- `gh release create` accepts release assets as positional arguments; source: the existing release script's invocation; verification: a hermetic `tests/release.bats` assertion checks the published arguments.
