# Ubuntu Workstation

A versioned definition of the owner's workstation, rebuilt from a fresh Ubuntu
install. The [Constitution](specs/constitution.md) is the authority for what is
in scope and which constraints apply.

## Architecture

> [Architecture] Uses Plugin (partial)

## Shared conventions

Follow the shared
[workflow](https://github.com/MatiasOlivera/standards/blob/main/docs/workflows/README.md)
alongside these local rules. Repo conventions defer to `MatiasOlivera/standards`;
file cross-project issues there and project issues here. Read the standards from
the local checkout at `~/Documents/Projects/standards`; use the GitHub remote only
for filing and verification.

## Constitution

[The Constitution](specs/constitution.md) is the binding authority for this
repository. It outranks this file and `.agents/skills/`; everything else in this
file is operational detail that implements it, and the charter wins on conflict.

The shared workflow above governs cross-repo process. The Constitution governs
decisions inside this repository.

## Decisions

Non-trivial choices (stack, protocol, workflow) MUST be recorded as MADR records
in `docs/decisions/` (`NNNN-slug.md`); overturns note "supersedes `NNNN-…`" in
prose. Policy-type decisions that must stay current — notably language
package-manager picks — live in `docs/language-package-managers.md`, which is
authoritative; update it when a pick changes.

## Safety and execution

- Declarative configuration belongs in chezmoi (`dotfiles/`); imperative actions
  (`chsh`, `gsettings`, clones) stay in bash. See
  [Infrastructure as code](docs/infrastructure-as-code.md).
- Never commit secrets. Keep the root `.gitignore` (commit deny-list) and
  `dotfiles/.chezmoiignore` (deploy deny-list) in sync when adding dotfiles.
- Setup scripts stay rerun-safe and source-only. `tests/test.sh` and
  `reports/versions.sh` source library scripts: run them only on trusted
  checkouts; for untrusted changes use
  `docker compose -f tests/compose.yml run --rm test`. The Multipass loop runs
  host-side checks first, so it is trusted-checkout-only too. `bash -n`,
  shellcheck, the grep-based contract checks and `reports/gaps.sh` are host-safe.
- Never run system-mutating `setup/` scripts (`install.sh`, `post-install.sh`, app
  install/config scripts) on the host: use Docker or Multipass. Denials in root
  `opencode.json` (`sudo`, `apt`, `apt-get`, `snap`, `chsh`, setup scripts) are a
  command filter, not an OS sandbox.

## Verification

- Run focused checks on changed files while implementing.
- Run the full gate before the first local review, stopping at the first failure;
  rerun it before the pull request only when review feedback changed code.
- When a change invalidates agent-facing docs (`AGENTS.md`, `.agents/skills/`),
  update them in the same PR.

## Version control

- Use atomic Conventional Commits, split by semantic concern so each is
  independently revertable; group only what cannot land separately.
- Explain the why in the body when a commit needs justification (bug fixes:
  symptom + root cause + why this fix; refactors, renames, sequencing changes):
  2–4 sentences, omitting the how.
- Branch off `develop` using Git flow: `<type>/<[issue-]slug>`; release only
  `develop` → `main`. `slug` is a kebab-case title (lowercase, non-alphanumerics
  → `-`, ~5 words / 60 chars); branch `<type>` and pull-request title `<type>`
  follow Conventional Branch, not the commit type.
- Never commit without explicit approval.
- Releases are automated; never cut tags or releases by hand. See
  `docs/runbooks/release-runbook.md`.
