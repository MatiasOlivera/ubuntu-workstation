# tasks.md - `0190-reorganize-files-into-domain-capabilities`

| ID  | Done | Task | Depends on | Type      | Verification |
| --- | ---- | ---- | ---------- | --------- | ------------ |
| 1   | [x]  | File the three follow-ups: #225 domain alignment and #226 helpers rename in the structure milestone (parallel after this issue), #227 Go migration in the backlog (blocked by both) | - | Manual | Issues #225, #226 and #227 exist with the agreed titles, labels and milestones |
| 2   | [x]  | Red: write hermetic fixtures for a text-only dependency checker covering allowed and rejected source directions | - | Automated | `tests/dependency-check.bats` fails before the checker exists |
| 3   | [x]  | Implement `tests/dependency-check.sh` so the fixtures pass; keep it fail-closed and text-only | 2 | Automated | `tests/dependency-check.bats` |
| 4   | [x]  | Wire the checker into the static tier of `tests/test.sh` | 3 | Automated | `tests/test.sh` reports and runs the new tier |
| 5   | [x]  | Red: write a text-only manifest validator fixture for malformed rows, duplicate labels and checkers owned by another capability | - | Automated | `tests/reports/manifests.bats` fails before the validator exists |
| 6   | [x]  | Implement the manifest validator and pass its fixtures | 5 | Automated | `tests/reports/manifests.bats` |
| 7   | [x]  | Add the Repository domain model and its index entry | - | Manual | `docs/domain/AGENTS.md` review: concept only, no implementation detail |
| 8   | [x]  | Move the eight repository definitions to `setup/repository/<repo>/` and update phase sources and relative helper sources | 4 | Automated | `tests/setup/helpers/apt-source.bats`; `tests/test.sh` sourced and source-only tiers |
| 9   | [x]  | Move single-product scripts to `setup/application/<product>/`, preserving function names and step labels | 8 | Automated | `tests/test.sh` sourced, source-only and guard tiers; per-product bats |
| 10  | [x]  | Split `cursor.sh` into `cursor-cli` and `cursor-ide`, leaving the repository function with the IDE | 8 | Automated | `cursor.bats`; `tests/reports/versions.bats` |
| 11  | [x]  | Red: add a stubbed Flatpak test for the plugins product, then split `obs.sh` into `obs` and `obs-plugins` | 8 | Automated | new `obs.bats`; `tests/reports/versions.bats` |
| 12  | [x]  | Split `docker.sh` into `docker` and `docker-compose`, keeping the shared repository in `setup/repository/docker/` | 8 | Automated | `tests/setup/development/docker.bats`; `tests/reports/versions.bats` |
| 13  | [x]  | Move each config script into its product's application capability | 9 | Automated | `tests/reports/config.bats`; `tests/test.sh` guard tier |
| 14  | [x]  | Move `credential-sync.sh` to `setup/setup-step/`, keeping its advisory invocation | 9 | Automated | `tests/setup/security/credential-sync.bats` |
| 15  | [x]  | Move capability bats tests beside their scripts and extend `tests/test.sh` functional discovery to the capability trees | 9, 10, 11, 12, 13, 14 | Automated | `tests/test.sh` functional tier; `tests/reports/coverage.bats` |
| 16  | [x]  | Move metadata parsers and their tests into their capabilities and extend unittest discovery to the capability trees | 15 | Automated | `python3 -m unittest discover` tier in `tests/test.sh` |
| 17  | [x]  | Replace the central `src`/`chk` lists in `reports/versions.sh` and `reports/config.sh` with manifest discovery | 6, 15, 16 | Automated | `tests/reports/versions.bats`, `tests/reports/config.bats`, `tests/reports/summary.bats` |
| 18  | [x]  | Update the setup, report and test skills, runbooks and other docs that name the old buckets | 7, 17 | Manual | grep of tracked docs and skills finds no path that no longer exists |
| 19  | [x]  | Run the full static and functional gate | 4, 15, 16, 17, 18 | Automated | `tests/test.sh` exits 0 |
| 20  | [x]  | Run the Multipass e2e and compare the fresh-VM report with the pre-move baseline | 19 | Manual | `tests/test.sh --vm` exits 0; report labels and values unchanged |
| 21  | [x]  | Open the pull request referencing issue #190 and the follow-up issues #225-#229 | 20 | Manual | PR #230 links the decision, the spec and follow-up issues #225-#229 |
