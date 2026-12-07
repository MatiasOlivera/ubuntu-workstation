# Cold-install package cache

- Status: accepted
- Deciders: Matias Olivera
- Date: 2026-12-07

## Context and Problem Statement

Cold installs take roughly 9 minutes while repeat installs take roughly 1.2
minutes. Package-manager calls dominate the cold install (about 72% of install
phase time, with repository metadata refresh alone about 41s). Issue #240 asks
to reduce cold-install duration using measured evidence, while keeping cold runs
trustworthy proof of a fresh install. A prior decision (0014) rejected caching
downloaded apt packages based on Phase 1 measurements claiming apt transfers
were fast; fresh measurements contradict that, so the decision is revisited.

## Decision Drivers

- Repeat-run wall-clock must improve measurably.
- Cold-run trustworthiness and upstream freshness detection are preserved.
- Broken repositories and upstream package changes must not be masked.
- The static gate must stay green with no new runtime dependency on the
  installed workstation.
- The verification gate must stay offline and depend on no running service.

## Considered Options

| Option | Outcome | Cost |
| --- | --- | --- |
| Cache package metadata and downloaded packages via a local package proxy | Won: avoids re-downloading metadata and packages on repeated cold runs; works with vendor repositories | Moderate |
| Persistent package archive volume | Lost: requires a stopped VM to attach shared folders; complex lifecycle | Moderate |
| Per-installer package batching | Lost: smaller win, does not avoid upstream network calls | Small |
| Parallel package installs | Lost: package manager serializes installs behind a lock | Small |
| Cache Flatpak refs and Snap packages | Lost: a package proxy does not cover those formats; separate effort | High |

## Decision Outcome

Chosen option: **cache package metadata and downloaded packages via a local
package proxy**, because it is the only option that avoids re-downloading both
metadata and packages across repeated cold runs while preserving upstream
freshness detection (the proxy revalidates metadata; the package manager still
verifies checksums and signatures locally).

- Cold runs remain trustworthy: no step is skipped, no failure is masked, and
  upstream freshness is still detected.
- Installers are untouched; only the VM's package source configuration changes
  to route through the proxy.
- The proxy is best-effort: if unreachable, installs fall back to direct
  upstream.
- Flatpak and Snap formats are out of scope for this change; they are tracked
  as a follow-up.

### Positive Consequences

- Repeated cold runs avoid re-downloading package metadata and packages from
  upstream mirrors, reducing package-manager time.
- No new dependency is added to the installed workstation; the proxy lives in
  the declared toolchain.
- Existing installers and tests continue to pass unchanged.

### Negative Consequences

- The first cold run is not faster (cache starts empty); subsequent cold runs
  benefit. This is acceptable because the development loop benefits from warm
  caches.
- The VM's package source configuration must be correct; a malformed
  configuration breaks all package installs. Mitigated by testing the
  configuration template before the e2e run.
