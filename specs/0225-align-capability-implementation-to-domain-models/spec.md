# 0225 — Align capability implementation to the domain models

## Context

[Issue #225](https://github.com/MatiasOlivera/ubuntu-workstation/issues/225) follows
#190, which established domain-named capability boundaries. The vocabulary is
authoritative in `docs/domain/README.md`: Application, Package, Repository, Task,
Artifact, Checksums file, Integrity, and Metadata. The implementation still follows
older responsibility splits, so a reader cannot reliably map a capability to the
model it implements:

- The verified-artifact pipeline (Metadata → Artifact → Checksums file → Integrity,
  plus artifact staging and replacement) is reimplemented inline in twelve
  `provision/application/*` capabilities; `provision/shared/` has no such helpers.
- Standalone Tasks live outside `provision/task/`: dotfiles and git-identity are
  inline in `provision/install.sh:169-183` with guards hardcoded in
  `reports/config.sh:44-72`; credential-sync lives in `provision/task/` but bypasses
  the dispatcher and has no report manifest.
- The flathub Repository is registered inline inside the flatpak Application
  (`provision/application/flatpak/flatpak.sh`), and one repository script is still
  sourced from an application.
- Several folders map to more than one Application or hide a second one (oh-my-zsh
  bundles three installs; fnm hides `node` installation and owns `node_version`;
  handy owns a ydotool "version" that is actually a path from `command -v`).
- Function names do not use the domain verbs (`install_*_repository`, `config_*`,
  `*_config_guard`), and the Go domain types in `workstation/internal/` diverge:
  `Task.Guard` is a bool, `ChecksumsFile` is nested inside `integrity`, and there is
  no `Repository` model.

This work blocks the legacy-to-Go migration (#227). Replacing the implementation
language is out of scope; installing/configuring a different machine is out of
scope. Installed behaviour and the test gate must stay unchanged, with one
explicitly approved report exception recorded below.

## User stories

- As the workstation owner, I want each capability to map to one domain model so
  I can review the definition without reading implementation detail.
- As a contributor, I want the verification lifecycle implemented once in a shared
  layer so adding a verified artifact does not copy a parser and checksum routine.
- As the owner, I want a fresh machine to end in the same state and the conformance
  reports to stay equivalent, so this alignment changes structure and not outcome.
- As a contributor preparing #227, I want the Go domain types to already match the
  domain vocabulary so the migration can move one model at a time.

## Resolved design decisions

These were settled with the owner before specification. Rejected alternatives are
recorded here so the rationale survives review.

| ID | Decision | Chosen | Rejected |
| -- | -------- | ------ | -------- |
| D1 | Where the duplicated Metadata/Artifact/Checksums file/Integrity logic lives | Shared helpers in `provision/shared/`: Bash lifecycle helpers plus the grandfathered Python stdlib parsers reading metadata from stdin, preserving one-way control (ADR 0029) | Delegate to the `uw` CLI: reintroduces the rejected bidirectional control (`uw → install.sh → app.sh → uw`), adds release/bootstrap coupling to #225, and crosses into #227 |
| D2 | How strictly to split blurred capabilities | Strict 1:1: split oh-my-zsh, fnm/node, extract flathub, move standalone tasks to `provision/task/`, and drop the ydotool version row from `handy/report.tsv` | Minimal split (leaves multi-model folders) and aligned-boundaries-with-report-parity (keeps the ydotool misclassification) |
| D3 | Capability naming | Add `apply`/`guard`/`register` verbs to `dispatcher.sh` and normalize every capability name to the domain verb 1:1; no legacy aliases remain because every caller is normalized in the same change | Keep `config_*`, `*_config_guard`, and `install_*_repository` names with aliases |
| D4 | Scope of Go type alignment | Also align `workstation/internal/`: `Task.Guard` as a tri-state capability returning PRESENT/MISSING/NOT VERIFIABLE, `ChecksumsFile` as its own model, and a `Repository` model, in this issue | Scope strictly to `provision/`, `reports/`, and `tests/` and leave Go divergence for #227 |

## Acceptance criteria (BDD)

```gherkin
Scenario: Every capability maps to one domain model
  Given the domain vocabulary in docs/domain/README.md
  When a reader maps each capability folder under provision/ to the model it implements
  Then each folder corresponds to exactly one model and no folder mixes two models

Scenario: Shared verification lifecycle has one implementation
  Given multiple applications fetch a verified artifact from a GitHub release, formula, or manifest
  When a new verified-artifact application is added
  Then it declares its metadata and artifact properties and calls the shared helpers in provision/shared/
  And no application reimplements digest parsing, checksum invocation, staging, or replacement

Scenario: One-way install control is preserved
  Given an application script sources shared helpers
  When install.sh drives install and post-install phases
  Then control flows only from the entry point toward the capability scripts
  And no Bash capability calls back into the uw CLI

Scenario: Standalone tasks live in the Task capability layer
  Given dotfiles, git-identity, and credential-sync are imperative work
  When the owner lists provision/task/
  Then each is its own capability with an apply action, a guard, and a report.tsv manifest
  And no task logic or guard remains inline in install.sh or reports/config.sh

Scenario: Repository registration is a separate capability
  Given flathub is a package source shared by applications
  When the owner inspects provision/repository/
  Then flathub has its own register capability
  And the flatpak application no longer registers the remote itself

Scenario: Application folders are one-to-one
  Given oh-my-zsh bundles a plugin set and a theme, and fnm installs node
  When the owner inspects provision/application/
  Then plugins and theme are separate capabilities depending on oh-my-zsh
  And node is a separate capability depending on fnm
  And handy no longer declares a version checker for ydotool

Scenario: Conformance reports stay equivalent except the approved row
  Given a fresh install whose report is captured before this change
  When versions.sh and config.sh run after this change
  Then the set of reported rows is identical except for the removal of the ydotool version row
  And the config row for the ydotool unit is still reported PRESENT or MISSING as before

Scenario: Dispatcher uses domain verbs
  Given a capability that implements an Application, Task, or Repository
  When it is invoked through dispatcher.sh
  Then the canonical verb is install/version, apply/guard, or register respectively
  And no config_* or *_config_guard or install_*_repository name remains

Scenario: Go domain types match the vocabulary
  Given a contributor reading workstation/internal/
  When they inspect the Task, Checksums file, and Repository models
  Then Task.Guard is a tri-state capability returning PRESENT, MISSING, or NOT VERIFIABLE
  And ChecksumsFile is a model independent of Integrity
  And a Repository model exists
  And the Go test suite passes

Scenario: Full gate and rerun convergence are preserved
  Given the change is complete
  When the full test gate runs and install is rerun on an already-set-up machine
  Then every tier is green
  And no already-present step is reapplied or reported differently
```

## Constraints

- [ ] Installed behaviour and configuration on a fresh machine are unchanged.
- [ ] Conformance reports are unchanged except one approved exception: the
      `version ydotool handy_config_version` row in `provision/application/handy/report.tsv`
      is removed under decision D2 (strict 1:1). This is an explicit, owner-approved
      deviation from issue #225's "reports stay unchanged" verification line.
- [ ] The "only applications, not packages, on reports" rule applies to the
      apps/tools version table. The `config ydotool handy_config_guard` configuration
      row and its `tests/reports/config.bats` checks stay unchanged.
- [ ] One-way control from ADR 0029 is preserved; no Bash → Go/uw callbacks.
- [ ] Product configuration stays inside the product's Application folder (ADR 0027).
- [ ] Install-time authoring stays Bash; Python remains only the grandfathered stdlib
      metadata parsers; no new implementation language (#225 out of scope).
- [ ] Domain documentation changes only if a settled concept is missing, and describes
      concepts rather than implementation (`docs/domain/AGENTS.md`).
- [ ] Sourced scripts have no top-level side effects; source-only gates stay green.
- [ ] Secrets are never committed; root `.gitignore` and `dotfiles/.chezmoiignore`
      stay in sync for any dotfile move.
- [ ] No system-mutating `provision/` script is run on the host.
- [ ] The full test gate stays green and each task names its own behavior test.

## Assumptions

- D1's duplication claim is based on the current `provision/application/*` scripts
  (for example the inline parsers and `sha256sum`/`sha512sum` invocations in `bun.sh`,
  `chezmoi_metadata.py`, `copilot.sh`, and `uv.sh`). Verify with a grep over
  `provision/application/` before the plan finalizes the helper boundaries.
- D4's divergence claim is based on `workstation/internal/task/task.go`,
  `workstation/internal/integrity/integrity.go`, and the absence of a repository
  package. Verify by reading those files before finalizing the Go interface contract.
- Preconditions re-validated on 2026-12-04: issue #225 is open, no branch or pull
  request targets it, no `specs/0225-*` folder existed before scaffolding, and HEAD is
  `9f8479f791c486be5ade68819012126d78ca936b`.
