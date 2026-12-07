# plan.md - `240-apt-cache-cold-install-speedup`

## Architecture

**Cache service:** `apt-cacher-ng` in a Docker container on the host, listening
on port 3142. It is a Debian-package caching proxy: it caches `.deb` files and
package metadata from any Debian/Ubuntu repository, including vendor repos
(Google Chrome, Docker, Microsoft VS Code).

**VM plumbing:** `multipass launch` passes cloud-init user-data that rewrites
the VM's apt sources (`/etc/apt/sources.list.d/ubuntu.sources` and vendor
sources under `provision/repository/*`) to fetch through
`http://<host-ip>:3142/<original-uri>`. The VM's NAT gateway is the host, so
the VM talks to the host's port 3142.

**Fallback:** if the cache container is unreachable, the VM falls back to
direct upstream (mirrors the observability best-effort delivery pattern: the
run never depends on the cache being up).

**Installers unchanged:** `provision/application/*` and
`provision/repository/*` installers keep calling `apt install` exactly as
before; only the VM's apt source URIs change, so the source code of every
installer is untouched.

## Implementation plan

The work is split into phases.

### Phase 1 — measurement (done)

Baseline cold install captured with the #77 observability stack:
- `install.sh` total: 681s
- package-manager spans: 490s
- `apt_update`: 41s

### Phase 2 — apt-cacher-ng plumbing

1. Add `tests/observability/apt-cache/` directory with:
   - `Dockerfile` or `compose.apt-cache.yml` defining the `apt-cacher-ng`
     service on port 3142, with a host-mounted cache directory for persistence
     across container restarts.
   - A helper script `start-apt-cache.sh` / `stop-apt-cache.sh` that starts
     the container, waits for readiness (`/acng-report.html`), and reports the
     host IP the VM should use.
2. Modify `tests/e2e-test.sh` `run_e2e_phase()`:
   - Before VM launch, start the apt-cache container if not already running.
   - Discover the host IP reachable from the VM (default route via NAT).
   - Pass cloud-init user-data to `multipass launch` that:
     - Rewrites `/etc/apt/sources.list.d/ubuntu.sources` URIs to
       `http://<host-ip>:3142/archive.ubuntu.com/ubuntu`.
     - Rewrites vendor source URIs similarly.
   - Before each phase's `uw install` / `uw post-install`, export
     `OBSERVABILITY_E2E_APT_CACHE` so spans record whether the cache was active.
   - On VM cleanup, stop the cache container only if it was started for this
     run (leave a persistent container for repeated runs).
3. Add a hermetic test (`tests/observability/apt-cache-test.sh`) asserting the
   source-rewrite logic produces correct proxy URIs, without Multipass or
   Docker.

### Phase 3 — verification

1. Run a cold `--vm` install without the cache: record total and per-span
   times (baseline already captured: 681s install).
2. Run a cold `--vm` install with the cache cold (first run): record total;
   this still downloads from upstream but populates the cache.
3. Run a cold `--vm` install with the cache warm: record total; this should
   show reduced package-manager time.
4. Run the static gate: `./tests/test.sh` (no `--vm`) exits 0.
5. Record before/after wall-clock numbers; update ADR if caching is adopted.

## Data models

No new persisted span format. The existing span schema carries `name`, `kind`,
`phase`, `run_id`, `duration_ms`, `status`, `exit_code`, `attributes` (app,
bytes_net_approx, bytes_disk_approx). A new top-level attribute
`apt_cache` (`"hit"`/`"miss"`/`"disabled"`) may be added to package-manager
spans to make cache effectiveness queryable; this is optional and additive.

## API contracts

No Go or Bash API changes. Installers are untouched. The only contract is
between `tests/e2e-test.sh` and the apt-cache container: host IP + port 3142,
and cloud-init user-data that rewrites apt sources.

## Decisions

- `docs/decisions/0014-repeat-run-round-trips.md` previously rejected caching
  based on Phase 1 measurements claiming apt transfers were fast. This spec
  revisits that decision because fresh measurements show 490s of
  package-manager time; the earlier numbers came from a different run shape.
- Chosen option (adopted): `apt-cacher-ng` in Docker, because it caches both
  metadata and `.deb` files, works with vendor repos, uses the repo's declared
  toolchain (Docker), and adds no dependency to the installed workstation.
- Rejected: persistent apt archive volume (Multipass shared folders require a
  stopped VM; complex lifecycle), per-installer batching (smaller win, does not
  avoid upstream network), parallel apt (package manager serializes behind a
  lock).
- Out of scope for this change: `flatpak` (discord, postman, obsidian, obs,
  obs-plugins) and `snap` (gitkraken). apt-cacher-ng only caches Debian/Ubuntu
  `.deb` packages and metadata. These would need a separate proxy/cache effort
  (e.g., snap-proxy for snap) and are tracked as follow-ups only.

## Risks

- Cache poisoning: a corrupt `.deb` in the cache would fail installs.
  Mitigation: apt-cacher-ng validates integrity on proxy; apt still verifies
  checksums/signatures locally.
- Cache staleness: apt-cacher-ng revalidates metadata on `apt-get update` via
  HTTP conditional requests; upstream version changes are detected.
- First cold run is not faster (cache is empty); only subsequent cold runs
  benefit. This is acceptable: the development loop benefits from warm caches.
- Cloud-init user-data must be correct on Ubuntu 26.04; a malformed
  `sources.list.d` breaks all apt. Mitigation: test the user-data template
  hermetically before the e2e run.
- The VM's NAT gateway IP may change between launches; the helper re-discovers
  it each run.

## Assumptions

- `apt-cacher-ng` Docker image is available and can be pulled locally.
- The host has Docker Compose available (already true per #77 assumptions).
- `multipass launch --cloud-init` is supported on this host's Multipass
  version.
- The VM reaches the host through its NAT gateway default route (measured in
  #77: `ip -4 route show default` inside the VM returns the host IP).
