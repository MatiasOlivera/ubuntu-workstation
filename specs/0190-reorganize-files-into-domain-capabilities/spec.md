# spec.md - `0190-reorganize-files-into-domain-capabilities`

## Context

Issue #190: finding everything that belongs to a feature means looking across
`provision/`, `tests/`, `reports/` and Python test folders. The split by file type
(`essentials`, `desktop-apps`, `development`, `security`) hides which scripts,
tests and report entries belong together. This is a navigation and
maintainability problem; installed behaviour must not change.

The approach was settled with the owner before specification. Capability code
moves under four domain-named trees in `provision/`: `application/` (one product per
capability), `repository/` (shared repository definitions, one to many with
applications), `task/` (standalone imperative steps such as credential
sync), and `shared/` (shared source-only libraries, unchanged). A product's
config/default scripts stay inside its application capability; they are still
reported under Configuration. `docs/domain/` gains one `repository.md` model so
the vocabulary matches the tree. Each capability colocates its script, metadata
parser, functional test and a hand-maintained `report.tsv` declaring its report
rows. A text-only check enforces one-way sourcing:
`install.sh`/`post-install.sh` → `application`/`task` → `repository` →
`helpers`, never between application capabilities.

Rejected alternatives: a top-level `capabilities/` tree; keeping the current
file-type buckets; moving scripts without splitting multi-product files;
domain-model folders that split a product's config from its install script;
treating repositories as capabilities with an exception to the rule; generated
report manifests; declaring report rows in code instead of a manifest.

Three follow-ups were agreed: align the implementation to all `docs/domain/`
models (#225), rename the unchanged `shared/` tree to a clearer shared-layer
name (#226), and migrate the legacy Bash/Python implementation to Go (#227).
They were filed after the decision record was accepted; this issue is
implemented first because it establishes the capability boundary they all need.
Alignment and the rename run in parallel; the Go migration waits for both.
#225 and #226 belong to the current structure milestone; #227 is in the
backlog.

## User stories

- As a maintainer, I want every file for a product in one folder, so I can add
  or understand a capability without searching four trees.
- As a maintainer, I want one capability per product, so a product with two
  install mechanisms is not two concerns hidden in one script.
- As the owner, I want repositories modelled once and shared, so several
  applications can be installed from one repository definition.
- As a reviewer, I want the dependency direction checked automatically, so a
  capability cannot silently start depending on another capability.
- As the owner, I want the version and configuration reports unchanged, so I
  can keep trusting them after the move.
- As a developer, I want the domain vocabulary to include Repository, so the
  code layout and the model documentation agree.
- As a maintainer, I want the docs and skills to describe the new layout, so
  the next addition follows it without guessing.

## Acceptance criteria (BDD)

```gherkin
Scenario: locate a capability from one place
  Given a product installed by this repository
  When I open that product's capability folder
  Then I find its install/version script, its parser if it has one
  And its functional test and its report rows

Scenario: multi-product scripts become one capability per product
  Given the Cursor CLI and Cursor IDE are installed by different mechanisms
  When I look under provision/application
  Then each is a separate capability folder
  And OBS with its plugins and Docker with its compose plugin are likewise separated
  And the repository registration each needs lives in provision/repository

Scenario: one repository serves several applications
  Given a repository definition under provision/repository
  When two application capabilities declare use of it
  Then both install from the same definition
  And no application capability contains a second copy of that definition

Scenario: configuration defaults stay with their product
  Given a script that sets a machine default such as the login shell or terminal
  When I look for that capability
  Then its config script is beside the product's install script
  And the configuration report still lists it as a configuration row

Scenario: advisory work is not an application
  Given credential sync has no install or version semantics
  When I look under setup
  Then it is a standalone task capability
  And it is reported as informational, not as an installed application

Scenario: the domain records the repository concept
  Given docs/domain holds one file per settled model
  When I read the domain index
  Then Repository is listed with a file describing it
  And the file describes the concept without implementation detail

Scenario: dependency direction is checked
  Given a capability that sources a script in another application capability
  When the static gate runs
  Then it fails with the offending source
  And sourcing a shared helper or a repository definition passes

Scenario: report rows come from the capabilities
  Given each capability declares its version and configuration rows in report.tsv
  When I run the conformance report
  Then the same labels and values appear as before the reorganization
  And adding a capability requires no edit outside its folder

Scenario: setup behaviour is unchanged
  Given a fresh machine and this checkout
  When install and post-install finish
  Then the same applications and configuration are present as before
  And the version and configuration reports show the same state

Scenario: the full gate stays green
  Given a checkout with the declared test environment
  When I run the full test gate
  Then every existing tier passes
  And the new dependency check and the moved tests are included

Scenario: documentation matches the layout
  Given a maintainer reading the setup, report and test skills
  When they follow the instructions to add a product
  Then every path and command they are told to use exists
```

## Constraints

- [ ] `provision/install.sh`, `provision/post-install.sh` and `provision/shared/` keep
      their paths: the Go CLI resolves `provision/<phase>.sh`, `reports/gaps.sh`
      greps `provision/` recursively, the static gate exempts `shared/` by path,
      and `opencode.json` permission globs assume the `provision/` tree.
- [ ] Source-only contract: capability scripts declare functions with no
      top-level commands; manifests are data files, never sourced.
- [ ] One source of truth per fact: a report row is declared only in the
      owning capability's `report.tsv`, never also in `reports/`.
- [ ] Installed end state and report labels/values stay identical. Existing
      product step labels stay; the strict split may add steps for the newly
      separated products.
- [ ] The full gate stays green locally and in CI, including the Multipass e2e
      path; no development toolchain is installed on the target machine.
- [ ] Domain documentation states the model only, per `docs/domain/AGENTS.md`.
- [ ] Decision: one decision record for the capability taxonomy, dependency
      direction, repository model and report-row ownership, recorded before
      any file is moved.
- [ ] Out of scope: chezmoi dotfiles; the structure of `specs/` and
      `docs/decisions/`; rewriting setup in Go or Python; renaming `shared/`;
      changing what is installed; full domain alignment, the Go migration and
      the helpers rename (follow-ups).

## Assumptions

- Splitting `obs.sh` and `docker.sh` into separate product installs preserves
  the end state: the split uses the existing `*_version` guards and the same
  Flatpak/apt targets. Source: `provision/desktop-apps/obs.sh`,
  `provision/development/docker.sh`; verification: their functional tests plus the
  fresh-VM report in `tests/test.sh`.
- Eight setup scripts are the only ones that write an apt source, so they are
  the complete set of initial repository modules. Source: the `source
  .../shared/apt-source.sh` lines in `provision/`; verification: the dependency
  check enumerates them and no other script calls `apt_source_write`.
- Report row order will follow capability path order instead of the current
  grouped order; row content stays the same. Source: the `src`/`chk` lists in
  `reports/versions.sh` and `reports/config.sh`; verification: compare report
  output before and after the move in a functional test.
- The dispatcher's `declare -F` fallback still resolves each function when
  scripts are sourced from the new paths. Source:
  `provision/shared/dispatcher.sh:31-40`; verification: existing bats cases that
  invoke scripts directly.
