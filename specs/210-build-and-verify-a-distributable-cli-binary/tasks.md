# tasks.md - `210-build-and-verify-a-distributable-cli-binary`

| ID  | Done | Task | Depends on | Type      | Verification |
| --- | ---- | ---- | ---------- | --------- | ------------ |
| 1   | [x]  | Add this spec, plan, task checklist and ADR 0025 for the delivery and verification decision | - | Manual | Files follow the repo templates; acceptance scenarios were approved by the owner before planning |
| 2   | [x]  | Write `tests/uw.bats` with hermetic cases for the bootstrap happy path, tampered bytes, missing checksum and rerun no-op | 1 | Automated | `bats tests/uw.bats` fails red because `uw.sh` is absent, not because of a harness error |
| 3   | [x]  | Add `uw.sh` at the repo root to fetch the latest release, verify with `sha256sum -c`, install `./uw` and no-op when installed; ignore the installed binary in `.gitignore` | 2 | Automated | `bats tests/uw.bats` passes green; `bash -n uw.sh` passes; no download happens in the rerun case |
| 4   | [x]  | Extend `tests/release.bats` with failing cases for published binary/checksum assets, checksum bytes, a missing binary and the workflow build step | 1 | Automated | `bats tests/release.bats` fails red on the missing asset publication and build declaration |
| 5   | [x]  | Extend `scripts/release.sh publish` to validate `CLI_BINARY`, generate the checksum from those bytes, attach both assets at creation and upload missing ones on resume | 4 | Automated | `bats tests/release.bats` passes green; stubs record the asset arguments; no live release is touched |
| 6   | [x]  | Build `linux/amd64` in `.github/workflows/release.yml` from the declared container with the pinned toolchain and pass the file to publish | 5 | Automated | Workflow contract assertions in `tests/release.bats` pass; YAML read-back confirms the build and `CLI_BINARY` wiring |
| 7   | [x]  | Update `README.md` with one bootstrap step and one CLI command per phase | 3, 6 | Manual | Read the installation section: `bash uw.sh`, `./uw install`, `./uw post-install`; CLI help is not duplicated |
| 8   | [x]  | Remove the deferred binary-verification wording from `docs/development-direction.md` | 6 | Manual | Live trade-off states the verification path without restating a command, path or version the code declares |
| 9   | [x]  | Extend the Multipass e2e with a bootstrap no-op check and `uw help` on the Go-free VM | 3 | Automated | `bash scripts/dev.sh e2e` passes with `--reuse` where available; no Go is installed in the VM |
| 10  | [x]  | Run the full gate and self-review every acceptance scenario | 7, 8, 9 | Manual | Compose static gate and Multipass e2e pass; no check skipped or weakened; all nine scenarios hold |
