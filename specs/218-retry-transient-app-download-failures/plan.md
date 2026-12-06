# plan.md - `218-retry-transient-app-download-failures`

## Architecture

Add a source-only `provision/shared/download.sh` with file-download and Git-clone
retry functions. Setup modules already load `provision/shared/dispatcher.sh`; have
the dispatcher load the new helper. `provision/shared/remote-installer.sh` also
loads it so its download contract remains self-contained when sourced directly.

The file-download function takes an output path and curl arguments, applies
three retries to all transfer errors, and writes each response to a file. It
removes the output on exhausted failure or an empty response and returns
nonzero. All in-scope metadata, checksum, and application-artifact requests
must use this function. Calls that currently pipe curl output into a parser
must first save the response to a file, avoiding duplicate piped output during
an automatic retry; relevant examples are
`provision/desktop-apps/anythingllm.sh:31-35` and
`provision/development/copilot.sh:41-45`.

The Git function takes a repository URL, destination, and optional clone
options. It stages each attempt outside the final destination, cleans failed
partial checkouts, and publishes only a successful clone. This is required
because `provision/development/oh-my-zsh/plugins.sh:13-17` can mask the first
clone's failure with the second clone's success, and the theme's installed
guard checks only for the destination directory
(`provision/development/oh-my-zsh/theme.sh:5-15`).

Migrate downloaded application files and their required metadata/checksum
requests in `provision/desktop-apps/anythingllm.sh`, `handy/handy.sh`, `orca.sh`,
and `gnome-extensions/deja-vu.sh`. In `provision/development/`, migrate
`fonts.sh`, `bitwarden-cli.sh`, `bun.sh`, `copilot.sh`, `fnm/install-fnm.sh`,
`antigravity-cli.sh`, `pnpm.sh`, `uv.sh`, and `opencode.sh`. The remote
installer downloads used by Cursor, Ollama, Homebrew, and oh-my-zsh route
through the same file helper. Migrate the Powerlevel10k and oh-my-zsh plugin
clones through the Git helper. Repository signing-key fetches and apt- or
Flatpak-managed installs remain unchanged, per the approved scope.

The Orca test uses a copied dispatcher fixture; include the new helper beside
that fixture so its source path remains valid (`tests/setup/desktop-apps/orca.bats`).

Propagate failed font downloads and extraction from
`provision/development/fonts.sh:23-32`; those commands currently have no failure
guards and the later `fc-cache` can make the function return success. Keep the
existing checksum, signature, archive, and extracted-binary checks in the
other installers. Do not change the step runner: `provision/shared/steps.sh:15-33`
already records a nonzero step status and returns it to the phase.

## Data models

None.

## API contracts

`download_with_retry <output-path> <curl-arguments...>` returns success only
when the transfer succeeds with a non-empty output file. Transfer errors get
one initial attempt plus three retries; validation failures after a successful
transfer remain the caller's responsibility and are not retried. File output
is mandatory for this policy.

`git_clone_with_retry <repository-url> <destination> <clone-options...>` returns
success only after a complete clone is published at the destination. It makes
one initial attempt plus three retries and leaves no partial destination after
exhaustion. A pre-existing destination is never replaced.

Callers must propagate either helper's nonzero result so the step runner can
report failure (spec scenarios: transfer exhaustion and invalid artifact;
Git clone recovery and exhaustion). Existing installed-state guards and
artifact validation remain in force.

## Decisions

[ADR 0026](../../docs/decisions/0026-application-download-retry-policy.md)
records the shared bounded retry policy and its scope.

## Risks

- Retrying non-transient HTTP failures can delay a permanent-failure report;
  the four-attempt bound caps request count, though server `Retry-After` values
  can extend the wait.
- Curl warns that retrying all errors with piped output can duplicate partial
  output. The shared helper requires file output, and current piped installer
  fetches are converted to file-backed parsing.
- A partial Git clone must never satisfy an installed-state guard. Staging and
  cleanup keep failed attempts away from the final path.
- The declared Ubuntu 26.04 test image supports the selected retry option:
  `docker run --rm tests-test:latest bash -c 'curl --version | head -n1 &&
  curl --help all | grep -- --retry-all-errors'` reported curl 8.18.0 and the
  option. The installed curl manual also warns against piped output when
  retrying all errors.
