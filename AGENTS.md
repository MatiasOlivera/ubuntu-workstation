# Ubuntu Workstation

A versioned definition of the owner's workstation, applied to a fresh or
already-installed Ubuntu machine.

Two technical definitions live here: what the setup converges on an Ubuntu
machine (install-time) and how this repository itself is authored, verified and released
(development-time). Install-time choices are documented in live policies and
decision records; development-time choices are documented in
[development direction](docs/development-direction.md).

## Architecture

> [Architecture] Uses Template Method

## Shared conventions

Follow the shared
[workflow](https://github.com/MatiasOlivera/standards/blob/main/docs/workflows/README.md)
alongside these local rules. Repo conventions defer to `MatiasOlivera/standards`;
file cross-project issues there and project issues here. Read the standards from
the local checkout at `~/Documents/Projects/standards`; use the GitHub remote only
for filing and verification.

## Migration

New general-purpose tooling is written in Go. Install and post-install phases,
capability implementations and conformance reports are owned by Go under
`workstation/`; Bash remains only as shared test instrumentation for
observability, and no Python parser is kept
([development direction](docs/development-direction.md)).

## Constitution

[The Constitution](specs/constitution.md) is the authority for scope and
constraints in this repository. It outranks this file and `.agents/skills/`;
everything else here is operational detail that implements it, and the charter
wins on conflict.

## Safety and execution

- Declarative configuration belongs in chezmoi (`dotfiles/`); imperative install
  steps and capabilities live in Go under `workstation/`, with Bash only as shared
  test instrumentation. See [Infrastructure as code](docs/infrastructure-as-code.md).
- Never commit secrets. Keep the root `.gitignore` (commit deny-list) and
  `dotfiles/.chezmoiignore` (deploy deny-list) in sync when adding dotfiles.
- Setup phases and capabilities are rerun-safe. Run checks only
  on trusted checkouts; use Docker for untrusted changes.
- Never run system-mutating `uw` commands on the host while developing: use
  Docker or Multipass.

## Verification

- Run focused checks on changed files while implementing.
- Run the full gate before the first local review, stopping at the first failing
  tier; rerun it before the pull request only when review feedback changed code.
- When a change invalidates documentation, update it in the same PR.

## Version control

- **Commits:** follow the shared `mo-creating-commits` skill.
- **Branches:** Git flow off `develop`; releases only `develop` → `main`. Name
  branches `<type>/<[issue-]slug>` (kebab-case slug, ~5 words / 60 chars); branch
  and PR types follow Conventional Branch, not the commit type.

## Documentation

- `README.md` is for people using or installing the workstation, not for
  contributors. Do not modify it without explicit authorization.
- Docs state why; code is the source of truth for what. Do not restate a fact
  (version, path, command) that the code already declares.
