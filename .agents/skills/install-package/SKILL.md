---
name: install-package
description: Use when installing a new package/tool in this repo (adding a Go capability under workstation/internal/capability/) or extending an existing capability — an apt repository source, a version guard, or a task step. Triggers on "add <app>", "install <tool>", "wire an apt repo for X", "version guard", "new setup script".
---

# Install a package

> [Architecture] Uses Template Method

End-to-end workflow for adding a package/tool to this repo so `tests/test.sh` stays green. The contract below is enforced fail-closed by `tests/test.sh`; this skill has the steps.

## 1. Pick capability and location

| Capability | Contents | File location |
|---|---|---|
| application | install/version logic and tests for one product | `workstation/internal/capability/` and `workstation/internal/manifest/data/application/<product>/` |
| repository | apt source/key definition shared by applications | `workstation/internal/capability/repository.go` |
| task | standalone advisory or imperative step | `workstation/internal/capability/task.go` |

Keep each capability's implementation, tests and `report.tsv` manifest aligned
under `workstation/`.

## 2. Pick the install method

Use the highest rung that actually exists for the tool, in this order:

1. **Ubuntu apt** — plain `apt install`, no extra source.
2. **Vendor apt repository** — GPG key + `.sources`, overwrite, never append;
   the repo function does not run `apt update`.
3. **Checksum-verified release artifact** — publisher checksum or signature
   covering the exact artifact.
4. **Homebrew** — CLI tools only when the vendor ships no higher rung.
5. **flatpak / flathub** — desktop apps only.
6. **snap** — only when the vendor ships nothing else.
7. **Raw vendor `.deb` via curl** — last resort; explain in the PR why no
   higher rung exists.

Integrity is a constraint on every rung, not a rung of its own: never execute
unverifiable remote code. `curl … | sh` is not an option; a tool that only has
such an installer needs an entry in the exception register
(`docs/integrity-exceptions.md`) first.

Install verified release artifacts, never execute a remote install script. If
no usable integrity material exists, fail closed and record an exception first.
A tool kept below the preferred rung for a documented reason belongs in the
same register.

Break ties by, in order: idempotent and non-interactive installs; a verifiable
source; updates through a path this repo actually runs; least privilege.
State the chosen rung in the PR Verification section when adding an
application.

## 3. Follow the capability contract

- **Artifact integrity**: before adding or updating a setup artifact, inspect
  the maintainer's official distribution channels for checksums or signatures
  covering that exact artifact. Use usable maintainer-published material when
  available. If none is available, use the GitHub release asset SHA-256 digest
  when available. If neither source has usable material, fail closed and
  record an explicit exception decision; never accept unverified bytes or use
  a self-authored hash pin. Record the artifact/version, sources checked,
  material found, and the reason for any GitHub fallback in the issue or PR.
  See `0007-artifact-integrity-source-priority.md` in `docs/decisions/`.

- Implement the capability in `workstation/internal/capability/` behind its
  domain verb: `install` and `version` for applications, `register` for
  repositories, `apply`/`guard` for tasks.
- **Adding an apt source**: add a repository entry to the catalog in
  `workstation/internal/capability/repository.go` and a `repoRegister` step in
  `workstation/internal/phase/phase.go` — sources/keys only, **no** dedicated
  `apt update`; the single `apt_update` step covers all sources and overwrites
  (never appends) the source file for rerun-safety.
- **Heavy install**: the `version` function is the single source of truth.
  Gate the install on it and print `skip: <name> already installed (<version>)`
  when it succeeds; never gate cheap state (group membership, gsettings, chsh,
  remote-add, chezmoi apply) — those run every time.
- **Dependencies**: declare support packages and application prerequisites in
  the capability's colocated `dependencies.json`:
  ```json
  {
    "dependsOn": {
      "package": ["unzip"],
      "application": ["obs"]
    }
  }
  ```
  Package targets are entries in the catalog in
  `workstation/internal/capability/package.go`; the Go registry installs them.
- **Rerun-safe**: make the version guard authoritative and overwrite apt sources.
- Follow `workstation/AGENTS.md` for naming, errors, injection and tests.

## 4. Wire it up — both places

1. **`workstation/internal/phase/phase.go`**: add the step to `InstallSteps` or
   `PostInstallSteps` in the correct order. Repository steps go before the
   single `apt_update` step.
2. **`workstation/internal/manifest/data/application/<pkg>/report.tsv`**: add `version<TAB><label><TAB><pkg>_version`; add `config<TAB><label><TAB><pkg>_config_guard` for configuration. Report discovery reads these embedded manifests automatically.

## 5. Verify

- `./tests/test.sh` — static, Go and functional checks in the declared container (see `run-tests`).
- For install-path changes, iterate with the VM loop: seed once `./tests/test.sh --vm --keep`, then `./tests/test.sh --vm --reuse` (idempotency guards skip installed packages).

## 6. Commit

Single atomic commit, conventional type (`feat:`, `docs:`, `refactor:`, …). Never commit secrets; keep `.gitignore` ⇄ `dotfiles/.chezmoiignore` in sync if dotfiles are involved.
