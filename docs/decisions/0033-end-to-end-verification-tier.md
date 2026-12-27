# End-to-end verification tier

- Status: accepted
- Deciders: Matias Olivera
- Date: 2026-12-07

## Context and Problem Statement

The end-to-end verification tier boots a fresh Ubuntu VM to exercise the real setup phases (apt, snap, flatpak, systemd). Its VM manager doubles as the host tooling boundary: the tier cannot run without the host supplying virtualization plus the tools to launch, transfer into, and clean up the VM. ADR 0024 left this host boundary open; this record closes it by deciding where e2e runs and what host capabilities it requires.

## Decision Drivers

- No change to what the workstation installs: `provision/`, `dotfiles/`, and install behavior stay unchanged.
- No new toolchain-version choice; environment facts have one source of truth.
- Hermetic, fail-closed checks: a missing virtualization capability fails loudly, never falls back to something that is not a real fresh install.
- Real fresh-install e2e: the VM must boot a real Ubuntu kernel with systemd, apt, snap, and flatpak.
- Container tier (static/functional checks) is unchanged and is not used for e2e.
- Hardware virtualization (KVM) is acceptable as a host capability; software tooling must be declared in the repo.

## Considered Options

| Option | Outcome | Cost |
|---|---|---|
| Container-only fresh Ubuntu image | Lost: shares host kernel; not a real fresh install (snap/flatpak/systemd unfaithful) | None |
| Docker-in-Docker / host socket mount | Lost: requires privileged; still a container boundary | Privileged container, Docker socket exposure |
| VM manager inside the declared container | Lost: needs host device/kernel modules; privileged container; not portable | Fails hermeticity |
| QEMU TCG inside declared e2e service | Conditional fit: real VM, no host tooling, but ~5-10x slower than KVM | Unverified full-install runtime under TCG |
| QEMU + KVM passthrough in declared e2e service | Conditional fit: real VM, similar speed; needs `/dev/kvm` device mount | Host device dependency, but acceptable capability |
| Firecracker / Cloud Hypervisor / Kata microVMs | Lost: need `/dev/kvm`, kernel modules, host config; not in apt | New host tooling, little gain over KVM QEMU |
| Vagrant / Lima | Lost: not installed, not in apt; adds host tooling without removing QEMU/KVM dependency | New host tooling |
| Host VM manager (Multipass) | Won: already installed; universe enabled by default; built-in exec/transfer; cloud-init handled | Host has VM manager already (acceptable capability) |

## Decision Outcome

Chosen option: **host VM manager** (Multipass) for e2e verification. It satisfies all hard constraints as-is with no new host software beyond the hardware capability (CPU virtualization / KVM).

- Hardware virtualization is treated as a host capability, not a tooling prerequisite to install.
- QEMU/KVM is the documented fallback direction if the host VM manager is ever removed.
- The container tier is unchanged; e2e remains a separate phase that runs after the container gate passes.
- The host VM manager enables `universe` by default on Ubuntu, minimizing package gaps and guest-side patching.
- Fail-closed: if virtualization is unavailable, the e2e check fails loudly before booting anything.
- No `provision/`, `dotfiles/`, Dockerfile, compose, test gate, or README changes are required by this decision.

### Positive Consequences

- No new host software to install or pin; the host VM manager is already present.
- Real fresh-install fidelity is preserved: systemd, apt, snap, flatpak all run inside the VM.
- `universe` repository is enabled by default, minimizing package gaps.
- Built-in VM exec and transfer replace custom SSH/SCP orchestration.
- Fail-closed behavior: no silent fallback to non-VM verification.
- Existing observability record collection works unchanged: records are copied out before VM cleanup.

### Negative Consequences

- The host VM manager remains a host-installed development tool, permitted but not removable without revisiting this decision.
- Install time is unchanged; no optimization is in scope for this decision.
- If the host VM manager is ever removed, e2e verification cannot run until the QEMU/KVM fallback is implemented.

This decision does not supersede any existing ADR; ADR 0024's known host boundary for e2e is now closed.
