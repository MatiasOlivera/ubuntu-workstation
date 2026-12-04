# plan.md - `202-pin-the-go-development-toolchain`

## Architecture

One version fact, three consumers. `go.mod` at the repository root owns the
exact pin; nothing else records a Go version.

| Consumer | How it obtains the pin | Current state |
| --- | --- | --- |
| Developer machines | `GOTOOLCHAIN=auto` (Go default) reads `toolchain` from `go.mod` and fetches it; rationale in ADR 0020 | No Go reference in `README.md` or `AGENTS.md` |
| CI static job | `actions/setup-go` with `go-version-file: go.mod` reads the `toolchain` directive | `.github/workflows/test.yml:17-22` has no Go step |
| Isolated image | `COPY go.mod` at build time; container-only helpers in `tests/docker/` extract the `toolchain` line, download that tarball and verify a recorded SHA-256 before installing | `tests/Dockerfile:1-15` has no Go; chezmoi is the analogue at lines 2-13 |

Sequence:

1. Add root `go.mod` with `go 1.27.0`, `toolchain go1.27.4`, module path
   `github.com/MatiasOlivera/ubuntu-workstation` (repository identity per
   `docs/decisions/0019-repository-identity-naming.md:35-39` and `gh repo view`).
   Add an empty root `go.sum`: the checksum file is declared now, with no
   entries until a dependency exists. Go permits an empty `go.sum` when a
   module has no dependencies (spec Assumptions).
2. Add `tests/go-toolchain-test.sh`. It reads the pin from `go.mod`, then runs
   `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go version` and compares the
   reported version to the pin. Missing or mismatched Go prints a `FAIL:` line
   naming the pin and the install location and exits 1. No network request and
   no host mutation. `tests/test.sh:156-164` discovers every `*-test.sh`, so no
   change to the facade is needed.
3. Extend `tests/Dockerfile` with `ARG GO_SHA256`, `COPY go.mod` and calls to
   container-only helpers. `tests/docker/install-go.sh` extracts the version
   with `sed -n 's/^toolchain //p'`, downloads
   `https://go.dev/dl/${GO_VERSION}.linux-amd64.tar.gz`, checks `sha256sum -c -`,
   extracts into `/usr/local` and verifies `go version`. The existing inline
   chezmoi steps move to `tests/docker/install-chezmoi.sh` unchanged in behavior.
   The shared download/verify and extract steps live in functions in
   `tests/docker/install-tool.sh`; each helper defines its own named function
   (`install_go`, `install_chezmoi`) behind a standalone guard. Env overrides
   for install dirs let `tests/docker/image-tools-test.sh` source those
   functions, stub download/digest/extraction and run them in temp dirs.
   `ENV` puts `/usr/local/go/bin` on `PATH`; the amd64 `shortcut:` comment lives
   in the Go helper.
4. Add a `setup-go` step to the `static` job in `.github/workflows/test.yml`
   before `./tests/test.sh`, using major-tag pinning like the other actions:
   `actions/setup-go@v7`, `go-version-file: go.mod`, `cache: false` (no module
   dependencies yet, so no module cache to reuse).
5. Add `go.mod` and `go.sum` to the `push.paths` filter in
   `.github/workflows/test-image.yml:8-10`, so a pin bump on `develop` triggers
   the cached publication path too. The nightly `no-cache` build at lines 49-58
   already rebuilds from the checkout and remains the authority (ADR 0010, ADR
   0017); no workflow logic changes there.
6. Docs in the same change: remove the pinning item from
   `docs/development-direction.md:42-43` and point to ADR 0020, which records
   why the pin exists without restating the version (the code owns that fact).
   Add rules to `AGENTS.md`: `README.md`
   requires explicit authorization before modification, and docs state why
   while code is the source of truth for what. No `provision/` file changes; no
   workstation dependency.

## Data models

- `go.mod`: module identity, minimum language version (`go 1.27.0`), exact
  toolchain (`toolchain go1.27.4`).
- `go.sum`: empty file; no schema or format change.
- `tests/Dockerfile`: one new `ARG GO_SHA256` (integrity metadata, not a second
  version) and build-time temporary copies of `go.mod` and the tarball.
- No persisted runtime state, no migrations.

## API contracts

None. This change adds no endpoint, CLI, or program interface; the test script
reads a text declaration and invokes the local `go` command. Acceptance
scenarios in `specs/202-pin-the-go-development-toolchain/spec.md` map to: the
local `*-test.sh` assertion (scenarios 2-3), the workflow and Dockerfile wiring
(scenarios 1, 5-7), and the unchanged setup scripts (scenario 9).

## Decisions

- `docs/decisions/0020-go-development-toolchain-pin.md`: authoritative version
  declaration, fail-closed local check, documented developer install. Rejected:
  mirrored versions, separate version file, dev container / version manager.

## Risks

- **Host has no Go today** (`go version` returned "command not found" on
  2026-11-29). The full gate cannot pass on this host by design; run it in the
  Docker-isolated image, where the new Dockerfile installs the pin, and rely on
  CI's `setup-go` for the static job. A developer without Go sees the fail-closed
  message from the new test.
- **Version bump without digest bump** fails the image build at `sha256sum -c`.
  This is intentional; the nightly cache-free rebuild is where it surfaces.
- **Cold image build hits go.dev** on pin changes; same approved cost as apt
  mirror hits under ADR 0010/0017.
- **`setup-go` action version drift**: major-tag pin `@v7` matches the action's
  current release line; verify the first CI run rather than adding a SHA pin,
  consistent with the repo's existing action pinning style.
- **Rollback**: revert the six touched areas together; no persistent data or
  published artifact is mutated by this change.

## Assumptions

- `go1.27.4` is latest stable with linux-amd64 SHA-256
  `7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840`. Source:
  `curl https://go.dev/dl/?mode=json` on 2026-11-29. Verification: Dockerfile
  `sha256sum -c` during the image build.
- `actions/setup-go` reads the `toolchain` directive via `go-version-file` and
  currently ships on the `v7` major tag. Source: Context7 `/actions/setup-go`
  docs queried 2026-11-29; `gh api repos/actions/setup-go/releases/latest`
  returned `v7.1.0`. Verification: first CI static run.
- Go 1.21+ selects a newer `toolchain` directive by default and downloaded
  toolchains are checksum-verified through the checksum database, not `go.sum`.
  Source: `https://go.dev/doc/toolchain` fetched 2026-11-29. Verification:
  documented developer install and the Docker-installed `go version` check.
- An empty `go.sum` is accepted for a module with no dependencies. Source:
  Context7 `/golang/website` module reference queried 2026-11-29. Verification:
  `go mod tidy` inside the built image leaves it unchanged.
- All load-bearing repository facts above were checked against `origin/develop`
  at `83c8c9d33661dc2b55b1bde5bdedfd2d13a7f17f17f` on 2026-11-29; no open PR
  or branch referenced issue #202 at that time (`gh pr list --search 202`).
