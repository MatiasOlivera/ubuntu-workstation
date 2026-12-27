# spec.md - `240-apt-cache-cold-install-speedup`

## Context

Issue: [#240](https://github.com/MatiasOlivera/ubuntu-workstation/issues/240),
milestone `v0.12.0 - toolchain: isolated verification and Go capabilities`.

Cold installs take roughly 9 minutes; repeat/warm installs take roughly 1.2
minutes. The gap is large enough to slow the development loop. Issue #240 asks
to investigate and reduce cold-install duration using the observability stack to
identify the dominant contributors, while keeping cold runs trustworthy proof of
a fresh install.

**Measurement (this spec's baseline).** A cold e2e install was instrumented with
the #77 observability stack and ran in a Multipass Ubuntu 26.04 VM:

| Metric | Value |
|---|---|
| `install.sh` total | 681s |
| package-manager spans (apt/apt-get/snap/flatpak) | 490s |
| download child spans | 143s |
| `apt_update` alone | 41s |

Package-manager time dominates at ~72% of the install phase. Within each apt
call, apt pays: repository metadata refresh (`apt-get update`), package list
download, dependency resolution, `.deb` download, then dpkg unpack/configure.

**Why revisit caching.** ADR 0014 rejected caching downloaded apt packages based
on Phase 1 measurements from spec 078, which claimed apt transfers were fast
(295 MB in 8 s, etc.) and that long apt steps were dpkg unpack/configure, not
wire time. The fresh measurement above contradicts that: package-manager spans
total 490s, and `apt_update` alone is 41s. Caching `.deb` files and package
metadata locally would avoid both the per-package apt overhead and the upstream
network round-trips on every cold run.

**Constraints from #240:**
- Repeat-run wall-clock improves measurably.
- Cold-run trustworthiness and upstream freshness detection are preserved.
- Out of scope: changes that mask broken repositories or upstream package
  changes.

**Decision (adopted):** `apt-cacher-ng` in Docker on port 3142, per plan.md.
Caches `.deb` files and package metadata from Debian/Ubuntu repos (incl. vendor
repos). Revisit snap/flatpak as a follow-up only.

**Other package managers — out of scope for this change:**
- `flatpak` (discord, postman, obsidian, obs, obs-plugins): apt-cacher-ng does
  not cache Flatpak refs/ostree objects. Would need a separate Flatpak
  proxy/cache effort; not addressed here.
- `snap` (gitkraken): apt-cacher-ng does not cache Snap packages. Would need a
  separate Snap proxy (e.g., snap-proxy) effort; not addressed here.
- `apt`/`apt-get` (~40 installers): covered by apt-cacher-ng via source-URI
  rewriting; installer scripts are untouched.

## User stories

- As the maintainer, I want cold-install wall-clock to drop measurably, so the
  development loop is faster.
- As the maintainer, I want apt `.deb` files and package metadata cached
  locally, so repeated cold runs do not re-download from upstream.
- As the maintainer, I want the cache to be invalidated when package versions
  change, so upstream freshness is still detected and broken repositories are
  not masked.
- As the maintainer, I want before/after timings captured with the observability
  stack, so the improvement is proven from records, not assumed.
- As the maintainer, I want normal (non-e2e) setup runs to be unaffected when no
  cache is configured.

## Acceptance criteria (BDD)

```gherkin
Scenario: cold install wall-clock improves measurably
  Given an instrumented cold e2e install without the cache
  When the same cold install runs with the apt cache warm
  Then the install phase wall-clock is measurably lower
  And the per-app spans show reduced package-manager time

Scenario: cache hit avoids upstream download
  Given the apt cache holds a previously downloaded .deb
  When a cold install requests that package
  Then the .deb is served from the local cache, not the upstream mirror
  And no network call to archive.ubuntu.com is made for that package

Scenario: upstream freshness is still detected
  Given a package version changes upstream
  When the cache is consulted for that package
  Then the cache misses or refreshes and the new version is installed
  And the run does not silently install a stale package

Scenario: cold-run trustworthiness preserved
  Given an instrumented cold install with the cache enabled
  When the run completes
  Then every step still emits a span with status and duration
  And the report still lists missing/present state accurately
  And no step is skipped solely because it was cached

Scenario: normal setup unaffected without cache
  Given install.sh runs with no apt cache configured
  When the script runs
  Then no cache-related behavior is triggered
  And output and exit status are unchanged
```

## Constraints

- [ ] Scope: install-time package installation only (apt .deb files and
  package metadata); direct-download apps (GitHub releases, flatpak, snap) are
  out of scope for this change.
- [ ] Cold runs must remain trustworthy proof of a fresh install: no step is
  skipped, no failure is masked, upstream freshness detection is preserved.
- [ ] The cache must not hide broken repositories or upstream package changes.
- [ ] Static gate (`./tests/test.sh` without `--vm`) stays green; no host
  mutation, no new runtime dependency on the installed workstation.
- [ ] The cache lives in Docker (the repo's declared toolchain), not on the
  host or the installed workstation.
- [ ] A before/after timing for cold `--vm` runs must be recorded.
- [ ] The chosen approach and rejected alternatives are recorded in an MADR
  decision record under `docs/decisions/`.

## Assumptions

- `apt-cacher-ng` runs in a Docker container on the host and the VM reaches it
  through the VM's NAT gateway (the host's default route, as measured in #77).
- `multipass launch` accepts cloud-init user-data to rewrite apt sources to
  route through the cache; this is not currently passed, so it must be added.
- apt-cacher-ng caches both package lists (for `apt-get update`) and `.deb`
  files (for `apt install`), so cache hits avoid both metadata and package
  downloads.
- dpkg unpack/configure time is still paid locally on cache hits; caching
  saves network and apt overhead, not installation work.
- The observability stack from #77 is available to record before/after spans.
