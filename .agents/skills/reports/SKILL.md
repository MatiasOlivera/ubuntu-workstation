---
name: reports
description: Use when working with the report scripts reports/report.sh, versions.sh, config.sh, summary.sh and gaps.sh — reading version and configuration tables, adding a <stem>_version()/src/chk or <stem>_config_guard row, refreshing the apt manifest baseline after an Ubuntu bump, or adding a new report script.
---

# Reports

> [Architecture] Uses Template Method

All `reports/*.sh` scripts are report-only: always exit 0, install nothing. Never gate installs on them, never let them fail a run.

```sh
./reports/report.sh     # full defined-state report: apps, config, verdict
./reports/versions.sh   # app/tool version table alone
./reports/gaps.sh       # unmanaged-app inventory alone
multipass exec <vm-name> -- bash ubuntu-workstation/reports/report.sh  # same, inside the e2e VM
```

## report.sh

Entry point called at the end of both setup phases. It runs `versions.sh`,
`config.sh` and `summary.sh` in order and gives them a temporary results file.
It does not call `gaps.sh`. Add a new conformance report here only when the
summary should count it.

## config.sh

Shows the applied configuration as PRESENT, MISSING or NOT VERIFIABLE. A
setup step's Guard is a read-only `<stem>_config_guard()` function placed
beside the `config_*` step that applies it; add a `chk_config "<label>" <stem>_config_guard` row here with it. NOT VERIFIABLE is used only when the check's prerequisite command is absent, never for a wrong value. Dotfiles are checked against chezmoi source state; `tests/reports/coverage.bats` fails when a step or check goes missing.

## summary.sh

Turns the results lines into `Defined state: PRESENT` or `INCOMPLETE`. It reads
the results file only; it never re-runs a check and can be run alone, where it
prints NOT REPORTED.

## versions.sh

Sources every library script and calls its `<stem>_version()` (the single source of truth also used by install guards). A missing `src <path>` or `chk "<label>" <pkg>_version` row shows up as a MISSING row in the table. When adding a package, add both rows — see the `install-package` skill for the full workflow.

Excludes manually installed apps (see `provision/manual-steps.md`).

## gaps.sh

Flags host apps (apt/snap/flatpak/AppImage) not tracked by the repo. It decides which applications to add to the repository, so it stays a standalone tool and is not part of install-time reporting. The apt baseline comes from the vendored names-only manifest `reports/baselines/ubuntu-<release>-desktop-manifest.txt` — no network at audit time. Expect ~10 residual lines on a real host (hardware/locale drift); near-empty on a fresh VM.

## Ubuntu version bump

1. Bump the real version pins: `UBUNTU_IMAGE` in `tests/test.sh`, the base image in the root `Dockerfile`, and the tested-release note in the README (`Installation`). The Dockerfile change triggers the `test-image` workflow to rebuild and publish the CI cache image. `tests/compose.yml` references that image by floating `latest` — it is a build cache with no version to bump.
2. Refresh the baseline from the exact point-release desktop manifest and update the filename referenced in `gaps.sh`:

   ```sh
   curl -sL https://releases.ubuntu.com/<release>/ubuntu-<release>-desktop-amd64.manifest \
     | awk '{print $1}' | sort -u > reports/baselines/ubuntu-<release>-desktop-manifest.txt
   ```

3. Re-run `./tests/test.sh` and `./reports/gaps.sh` (expect near-empty on a fresh VM).

## New report scripts

New top-level report scripts belong in `reports/` (`report.sh`, `versions.sh`, `config.sh`, `summary.sh`, `gaps.sh`); `tests/` holds `test.sh` and e2e assets only.
