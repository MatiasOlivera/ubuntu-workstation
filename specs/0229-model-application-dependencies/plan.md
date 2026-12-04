# plan.md — `0229-model-application-dependencies`

## Architecture

The dependency graph moves from implicit Bash ordering into the Go CLI. One
direction of control throughout: the CLI resolves and satisfies dependencies,
then runs the existing install phase. No script calls back into Go.

1. **Graph owner (Go)** — a new internal package models `Package` and
   dependency relationships, loads declarations from all three capability trees, resolves
   targets, deduplicates nodes, detects cycles and validates unknown targets.
   It executes one installer leaf per resolved node.
2. **CLI boundary** — a new `dependency install` command performs resolution and
   execution; `install` calls it before the existing phase wrapper. `post-install`
   is unchanged. The wrapper marks the phase as dependency-satisfied; a direct
   invocation of the phase script fails with an instruction to use the CLI (this
   also covers an outdated binary that lacks the new command).
3. **Leaves (Bash)** — a new `provision/package/` tree holds one installer per
   shared package. Application dependency targets invoke the existing
   capability's install command through its dispatcher
   (`provision/shared/dispatcher.sh:6-58`); repository and task capabilities stay
   owners of their own product installs but no longer install support packages.
4. **Declarations** — each capability keeps a colocated JSON declaration of the
   dependencies it needs. Zero dependencies means no declaration; one and many
   use the same array.
5. **Model docs** — `docs/domain/package.md` names the node; `docs/domain/README.md`
   carries the `Application →(depends on)→ Package/Application` relationship and
   cardinality. Concepts only, per `docs/domain/AGENTS.md`.
6. **Contract and gate** — the setup skill replaces its imperative dependency
   function rule; a text-only check forbids package installs outside the package
   tree and validates every declaration. The Go unit tier
   (`tests/test.sh:167-172`) and the fresh-VM tier cover the new path.

Sequencing: ADRs → domain vocabulary → Go model and failing tests → CLI command
and phase wiring → declarations and leaves → removal of old dependency installs
→ checks and skill update → full gate. The release workflow publishes a binary
with the new command on the develop-to-main promotion
(`.github/workflows/release.yml:4-24`).

## Data models

- `provision/package/<name>/<name>.sh` — one package leaf. Defines
  `install_<name>()` with an installed-state guard so reruns do no work; the
  dispatcher exposes `install` and `version`. The leaf is the single definition
  of how that package is installed.
- `provision/<tree>/<capability>/dependencies.json` — declaration owned by a
  capability in `application`, `repository` or `task`:

  ```json
  {
    "dependsOn": {
      "package": ["unzip", "fontconfig"],
      "application": ["obs"]
    }
  }
  ```

  Each key is a dependency kind and each value is a list of names. A package
  name is the package leaf name; an application name is the capability directory
  name. Keeping the kind as the key avoids guessing from names such as `curl`
  and `git`, which are both capabilities and apt packages. The capability's own
  identity comes from its directory, so no application key is repeated. An
  absent file, an absent key or an empty list means zero dependencies. No
  version, source or integrity fields: versions are out of scope and integrity
  stays with the Artifact/Integrity models.
- Go types mirror the declaration: `Kind`, `Targets`, `Declaration`, `Graph`,
  with `Resolve` producing an ordered, deduplicated node list. Go stdlib only;
  no new module dependency.

Initial inventory of support packages to lift into leaves (from the current
scripts): `unzip`, `fontconfig`, `fonts-firacode`, `build-essential`, `procps`,
`file`, `minisign`, `flatpak`, `gnome-software-plugin-flatpak`, `ydotool`,
`libglib2.0-bin`, `ca-certificates`, `util-linux-extra`. Application edges
already present as phase order: OBS plugins → OBS, homebrew → curl/git, Docker
apt source → curl, credential-sync → bitwarden-cli. Each is confirmed against
the owning script before its declaration is written.

## API contracts

- `uw dependency install` — no arguments. Reads all three capability trees,
  fails closed on an unknown target, duplicate package definition or cycle,
  executes each unique node once, and exits nonzero on any leaf failure.
  Mapped to spec scenarios: unknown dependency, cycle, shared dependency,
  repository and task declarations.
- `uw install` — same external command and phase behavior, but the dependency
  closure is satisfied first and the phase receives a dependency-satisfied
  marker. Mapped to zero/one/many dependency and rerun scenarios.
- `bash provision/install.sh` without the marker — fails immediately with the
  CLI refresh instruction; no silent partial install.
- Capability leaf `bash <path>/<name>.sh install` — installs the product only.
  Application-target edges use this contract (for example OBS before OBS
  plugins). Mapped to the application-dependency scenario.
- Package leaf `bash provision/package/<name>/<name>.sh install` — installs the
  package if absent, otherwise exits 0 without changes.

## Decisions

- `0028-dependency-graph-ownership.md` — Go owns one graph with uniform package
  and application targets; supersedes ADR 0027 on the capability-to-capability
  point while keeping the one-way source rule.
- `0029-dependency-installation-boundary.md` — the CLI satisfies the dependency
  closure before the existing phase; stale binaries fail closed; whole-phase
  migration stays separate.

## Risks

- **Release coupling.** A stale `./uw` cannot resolve dependencies. Mitigation:
  the phase guard reports the refresh instruction; release automation publishes
  the new binary on the promotion merge; the VM tier builds from source.
- **Timing shift.** Dependencies are installed before the phase instead of
  just-in-time. Installed state is unchanged but output order differs; the
  fresh-install and rerun tiers are the guard.
- **Incomplete removal.** An inline package install left behind would duplicate
  a leaf. Mitigation: the text-only check rejects package installs outside the
  package tree, and the full gate runs on every change.
- **Application edge mismatch.** A capability may be renamed or split so a
  graph target no longer resolves. Mitigation: validation names the owner and
  target; the declaration check fails closed.
- **Leaf idempotency.** A leaf that installs unconditionally would break rerun
  convergence. Mitigation: each leaf carries an installed-state guard and the
  rerun scenario checks it.

## Assumptions

- An application target can be invoked through its existing dispatcher install
  command; source: `provision/shared/dispatcher.sh:6-58`; verification: the
  functional tier executes one application leaf from the CLI.
- The release workflow publishes a binary from the promotion merge; source:
  `.github/workflows/release.yml:4-24`; verification: the VM tier uses the
  locally built CLI, and a manual post-release check confirms the published one.
- Capability install scripts currently carry the support-package calls listed
  above; source: the grep inventory over `provision/` at planning time;
  verification: the declaration check after removal.
