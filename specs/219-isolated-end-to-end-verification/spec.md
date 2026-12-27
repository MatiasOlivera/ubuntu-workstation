# spec.md - `219-isolated-end-to-end-verification`

## Context

Issue #219: the end-to-end verification tier (`tests/test.sh --vm`) currently depends on host tooling — Multipass, `git`, `curl`, `tar` and the Go toolchain — to launch a fresh Ubuntu VM, transfer the checkout, run the install phase and collect records. ADR 0024 already left this gap open (`docs/decisions/0024-development-environment-declaration.md:52-53`, `:69-70`). #219 is the follow-up: decide how e2e verification runs, without changing what the workstation installs and without adding new toolchain-version choices.

## User stories

- As the owner, I want a fresh-Ubuntu e2e run that exercises the real setup phases (apt, snap, flatpak, systemd) inside a VM, so the verification matches what a fresh machine actually sees.
- As the owner, I want host prerequisites limited to hardware capabilities (CPU virtualization / KVM) rather than installable tools, so the declared environment covers everything else.
- As the owner, I want the e2e check to fail loudly when virtualization is unavailable, rather than silently falling back to something that is not a real fresh install.
- As the owner, I want every package in `provision/` to either install or explicitly skip on Ubuntu 26.04, so missing upstream packages never silently break the run.
- As the maintainer, I want the container tier (static/functional checks) untouched; e2e is a separate phase that runs after the container gate passes.

## Acceptance criteria (BDD)

```gherkin
Scenario: e2e uses a real fresh Ubuntu 26.04 VM
  Given the container static gate is green
  When I run the e2e phase
  Then it boots a real Ubuntu 26.04 VM with systemd and apt
  And it runs `uw install` and `uw post-install` inside that VM
  And the VM is deleted afterward unless --keep is requested

Scenario: host prerequisites are hardware capabilities only
  Given a host with CPU virtualization support (/dev/kvm)
  When I run the e2e phase
  Then no installable host tool (Multipass, git, curl, tar, Go) is required beyond what the declared container already provides for static checks

Scenario: virtualization unavailable fails closed
  Given a host without CPU virtualization support
  When I run the e2e phase
  Then it fails with a clear error before booting anything
  And no fallback to container-only or partial verification runs

Scenario: every provision package installs or skips on Ubuntu 26.04
  Given a fresh Ubuntu 26.04 VM
  When the install phase runs all provision scripts
  Then each package either installs successfully or explicitly skips with a recorded reason
  And no `Unable to locate package` error is silently ignored

Scenario: records survive VM teardown
  Given an e2e run that produced observability records
  When the VM is deleted
  Then the records directory and summary remain on the host for later comparison

Scenario: container tier is unchanged
  Given the full change
  When the container static gate runs
  Then every existing check passes with no skipped or weakened assertion
```

## Constraints

- [ ] No change to what the workstation installs (`provision/`, `dotfiles/`, install behavior unchanged)
- [ ] No new toolchain-version choice; environment facts have one source of truth (`specs/constitution.md:25`)
- [ ] Hermetic, fail-closed checks: a missing virtualization capability fails loudly, never falls back
- [ ] Real fresh-install e2e: the VM must boot a real Ubuntu 26.04 kernel with systemd, apt, snap and flatpak
- [ ] Ubuntu version matches the current e2e test: 26.04 (resolute)
- [ ] All packages in `provision/` must install or explicitly skip; none may fail silently
- [ ] Container tier (static/functional checks) is unchanged; not used for e2e
- [ ] Hardware virtualization (KVM) is acceptable as a host capability; software tooling must be declared in the repo
- [ ] No README.md edit without explicit authorization
- [ ] The full test gate stays green; no existing check is skipped or weakened

## Assumptions

- Multipass 1.17.2 is available on the host and launches Ubuntu 26.04 with universe enabled by default; source: `multipass version` output and `apt-cache policy` on a running VM; verification: `multipass launch 26.04` succeeds and `flatpak`, `zoxide`, `pipx`, `python3-pip`, `minisign`, `ydotool`, `synaptic` are all installable.
- CPU virtualization (/dev/kvm) is present on the host; source: host check; verification: `ls -la /dev/kvm` succeeds.
- The recorded Multipass baseline is 48 unique runs: install phase median 13.6 min, range 9.0–38.0 min; source: Grafana/Loki replayed records; verification: future runs compare against this.
- e2e records are stored on the host and survive VM deletion; source: `tests/e2e-observability.sh` copies records out before cleanup; verification: records directory exists after a run.
- QEMU/KVM is available as a fallback direction if Multipass is ever removed; source: host check confirms `qemu-system-x86_64` 10.2.1 and `/dev/kvm` present; verification: spike demonstrated KVM boot in 16 s vs TCG 96 s.

## Considered options (outcome compressed)

| Option | Outcome | Cost |
|---|---|---|
| Container-only fresh Ubuntu image | Lost: shares host kernel; not a real fresh install (snap/flatpak/systemd unfaithful) | None |
| Docker-in-Docker / host socket mount | Lost: requires privileged; still a container boundary | Privileged container, Docker socket exposure |
| Multipass inside the declared container | Lost: Linux Multipass is snap-only; needs snapd + nested KVM | Host prerequisites reappear |
| Nested KVM VM via `/dev/kvm` in the container | Lost: host device/kernel modules; privileged container; not portable | Fails hermeticity |
| QEMU TCG inside declared e2e service | Conditional fit: real VM, no host tooling, but ~5–10× slower than KVM | Unverified full-install runtime under TCG |
| QEMU + KVM passthrough in declared e2e service | Conditional fit: real VM, ~Multipass speed; needs `/dev/kvm` device mount | Host device dependency, but acceptable capability |
| Firecracker / Cloud Hypervisor / Kata microVMs | Lost: need `/dev/kvm`, kernel modules, host config; not in apt | New host tooling, little gain over KVM QEMU |
| Vagrant / Lima | Lost: not installed, not in apt; adds host tooling without removing QEMU/KVM dependency | New host tooling |
| **Keep host Multipass** | **Won: already installed, universe by default, built-in exec/transfer, cloud-init handled** | Host has Multipass snap (acceptable capability) |

## Decision

**Keep host Multipass** for e2e verification. Hardware virtualization (KVM) is an acceptable host capability; QEMU/KVM remains the documented fallback direction if Multipass is ever removed. No code, setup, gate or README changes belong in this issue beyond the decision record.
