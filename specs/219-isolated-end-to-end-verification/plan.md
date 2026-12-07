# plan.md - `219-isolated-end-to-end-verification`

## Architecture

The decision record (`docs/decisions/0033-end-to-end-verification-tier.md`) settles the e2e VM manager. No `provision/`, `dotfiles/`, Dockerfile, compose or test gate behavior changes are required by this issue — it is a decision-and-documentation issue only. The existing `--vm` path in `tests/test.sh` (Multipass launch → transfer → `uw install` → `uw post-install` → report → smoke → cleanup) remains the implementation.

| Component | Responsibility | Change |
|---|---|---|
| `tests/test.sh` | Thin facade: run static gate, then e2e VM phase if `--vm` and static passed | Split (extracted body into static-test.sh and e2e-test.sh) |
| `tests/static-test.sh` | Static/functional checks body (was `run_static_checks()` in test.sh) | New (extracted from test.sh) |
| `tests/e2e-test.sh` | Multipass e2e VM phase body (lines 235–412 of old test.sh) | New (extracted from test.sh) |
| `tests/e2e-observability.sh` | Record collection and summary generation | None |
| `tests/compose.yml` | Container static gate | None |
| `Dockerfile` | Declared test image | None |
| `docs/decisions/0033-*.md` | Records the Multipass decision and constraints | New ADR |
| `specs/219-*/spec.md`, `plan.md`, `tasks.md` | This issue's spec/plan/tasks | New |

The `test.sh` split applies single responsibility: static checks and e2e verification are separate files. `compose.yml` and `scripts/dev.sh` keep pointing at `test.sh`; no caller changes. The static-before-VM gate is preserved: e2e never boots on a broken tree.

No data models, API contracts or code changes are introduced beyond the `test.sh` split. The ADR is the artifact.

## Data models

None. No persisted state, migration or new version fact.

## API contracts

None. No interfaces change.

## Decisions

`docs/decisions/0033-end-to-end-verification-tier.md` records the isolated e2e verification decision: keep host Multipass, hardware virtualization is an acceptable host capability, container tier unchanged, fail-closed on missing virtualization.

## Risks

- **Multipass remains a host dependency.** It is a snap-installed development tool (ADR 0024 permits development tools outside the installed workstation). If Multipass is ever removed from the host, QEMU+KVM is the documented fallback direction (spike demonstrated KVM boot in 16 s).
- **Ubuntu 26.04 package gaps.** `fonts-firacode`, `gnome-software-plugin-flatpak`, `flatpak` (in main), `zoxide`, `pipx`, `python3-pip`, `minisign`, `ydotool`, `synaptic`, `pulseaudio-utils` are absent from main; universe enables most of them. Multipass enables universe by default, so this is mitigated. Any remaining gap needs a guest-side skip, not a provision change.
- **Install-time is unchanged.** Median 13.6 min (48 runs) stays the baseline; no optimization is in scope for this issue.
- **Decision may be revisited.** If a follow-up PoC shows QEMU TCG inside a declared e2e Compose service is viable and faster for the dev loop, this ADR can be superseded.

## Assumptions

- Multipass 1.17.2 is installed on the host; source: `multipass version`; verification: `multipass launch 26.04` succeeds.
- CPU virtualization (/dev/kvm) is present on the host; source: host environment; verification: `ls -la /dev/kvm` succeeds.
- Ubuntu 26.04 (resolute) with universe enabled has all provision packages available or skippable; source: `apt-cache policy` on a running Multipass VM; verification: e2e run completes with all packages installing or skipping.
- The existing `--vm` path and record collection are the reference implementation; source: `tests/test.sh:235-412`; verification: full gate passes.
