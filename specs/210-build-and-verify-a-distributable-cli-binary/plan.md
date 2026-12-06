# plan.md - `210-build-and-verify-a-distributable-cli-binary`

## Architecture

One release-time build, one bootstrap entry point, and hermetic checks around
both. Nothing in `provision/`, `dotfiles/` or the Go CLI source changes.

| Component | Responsibility | Change |
| --- | --- | --- |
| `.github/workflows/release.yml` | Build the CLI in the declared container from the checkout; hand the built file to publication | Add a build step after checkout; set `CLI_BINARY` for publish. No host Go, no second version declaration |
| `scripts/release.sh` | Own publish/resume; generate integrity material from the exact binary bytes and publish both assets | Validate `CLI_BINARY`, stage the asset and its checksum, attach on creation, upload missing assets on resume, fail closed on bad material |
| `uw.sh` (new, root) | One-time bootstrap: fetch latest release, verify, install `./uw`, no-op when already installed | New source-only script; installs beside the checkout so phase lookup resolves |
| `tests/uw.bats` (new) | Hermetic bootstrap contract: happy path, tampered bytes, missing checksum, rerun no-op | Stub `curl`; never touch the network or a real release |
| `tests/release.bats` | Hermetic release contract | Extend the gh/git-cliff stubs and cases for assets, checksum bytes and the workflow build step |
| `tests/test.sh` | Facade and e2e | Add VM checks for bootstrap no-op and `uw help`; auto-discovers the new bats file; no gate weakening |
| `README.md` | Owner-facing fresh-clone path | Show `bash uw.sh` then one CLI command per phase (explicitly authorized) |
| `docs/`, ADR, `specs/210-*` | Records | New ADR 0025; remove the deferred-verification wording from the development direction; this spec, plan and task list |

Sequence: record the decision → write the failing bootstrap tests → add the
bootstrap → write the failing release/workflow tests → extend publish → extend
the workflow → update owner docs → extend e2e → full gate and self-review. Each
task is one atomic commit with its checkbox marked, per the owner's instruction.
Branch renaming to the repo rule happens before the pull request, not during
implementation.

## Data models

No persisted state, migration or new version fact. Two release assets:
`uw-linux-amd64` and `uw-linux-amd64.sha256`, the latter containing the SHA-256
of the exact published bytes in `sha256sum -c` format. The bootstrap installs
the binary as `./uw` and ignores it on later runs. `go.mod`, `go.sum` and
`.gitignore` are the only files carrying names the build produces.

## API contracts

| Contract | Behavior | Scenario |
| --- | --- | --- |
| `bash uw.sh` with no installed `./uw` | Fetch both assets from the latest release, verify with the recorded digest, install executable `./uw`; on any failure install nothing and report the cause | released binary without Go; integrity check; missing material fails closed |
| `bash uw.sh` with an executable `./uw` | No download, no change to the installed binary | rerun-safe bootstrap |
| `uw install` / `uw post-install` / `uw help` | Unchanged; the installed binary is the same CLI the gate already tests | one command per phase |
| `scripts/release.sh publish` with `CLI_BINARY` | Refuse a missing or unreadable binary; generate a checksum from those bytes; publish both assets with the release, and upload any missing ones when resuming | release assets published together; full gate |
| Workflow build step | Build `linux/amd64` with the container's pinned Go and offline module settings; publish the resulting file | published binary matches the tested toolchain |
| README installation section | One bootstrap line and exactly one CLI command per phase; CLI help stays the command-list source | instructions show the fresh-clone path |

## Decisions

`docs/decisions/0025-cli-binary-delivery-and-verification.md` records the
delivery and verification choice. It supersedes ADR 0021 and ADR 0023 on the
point that packaging and verified delivery are deferred. No other decision
record is opened by this change.

## Risks

- **Release cost.** Building the declared image on each publication adds time;
  the workflow keeps the registry layer cache and the 15-minute timeout. The
  build reads the pinned toolchain from the checkout, so a stale cache cannot
  change the compiler (ADR 0017).
- **Latest-release bootstrap.** A fresh clone needs a published release to
  exist. The checksum travels with that release, so a channel compromise is the
  residual risk accepted in ADR 0007; version pinning was considered and
  rejected.
- **Platform coverage.** Only `linux/amd64` ships, matching the platform the
  container declaration and e2e already exercise; other architectures need a
  separate decision and assets.
- **Untracked binary at repo root.** The installed `./uw` is a build artifact;
  `.gitignore` must exclude it so a bootstrap does not dirty the tree.
- **Published assets are not easily withdrawn.** Rollback reverts the workflow,
  publish script, bootstrap and docs; a release already published with bad
  assets needs a separate corrective release, so asset generation is guarded and
  tested before publication.
- **No live download in the gate.** Static checks stub the fetch; e2e exercises
  the no-op path and the installed CLI on a Go-free VM. A real download from a
  published release stays a manual verification step.

## Assumptions

- `gh release create [<tag>] [<files>...]` uploads positional assets and
  `gh release upload <tag> <files>...` uploads to an existing release; source:
  Context7 `/websites/cli_github_manual`, queried 2026-12-02; verification:
  `tests/release.bats` asserts the publishing arguments without a live release.
- `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off` keeps the build on the container's
  pinned compiler without network; source: Context7 `/golang/website`
  (`doc/toolchain.md`), queried 2026-12-02, and `tests/go-test.sh`; verification:
  the workflow contract test and the full gate.
- The root `Dockerfile` installs Go from `go.mod` through
  `tests/docker/install-go.sh` with a recorded digest; source: `Dockerfile` and
  the script, read 2026-12-02; verification: the release build uses the same
  image definition the gate uses.
- `releases/latest/download/<asset>` is a valid GitHub download path on a fresh
  machine; source: GitHub's documented release download path and the recorded
  `browser_download_url` pattern in `workstation/internal/metadata`; verification:
  the bootstrap test asserts the URLs and a manual check after the next release.
- `bash`, `curl`, `sha256sum` and `install` exist on Ubuntu 26.04; source: the
  base image used by `Dockerfile`; verification: the bootstrap bats file runs
  the script with only `curl` stubbed.
