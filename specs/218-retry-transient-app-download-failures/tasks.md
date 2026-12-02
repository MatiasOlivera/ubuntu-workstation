# tasks.md - `218-retry-transient-app-download-failures`

| ID  | Done | Task | Depends on | Type      | Verification |
| --- | ---- | ---- | ---------- | --------- | ------------ |
| 1 | [x] | Add and load shared file-download and Git-clone retry helpers with bounded, hermetic behavior tests | - | Automated | `tests/setup/helpers/download.bats`; `tests/setup/desktop-apps/orca.bats` |
| 2 | [x] | Migrate desktop-app artifact downloads to the shared file-download helper and preserve validation failures | 1 | Automated | `tests/setup/desktop-apps/anythingllm.bats`; `tests/setup/desktop-apps/handy.bats`; `tests/setup/desktop-apps/orca.bats`; `tests/setup/desktop-apps/gnome-extensions/deja-vu.bats` |
| 3 | [x] | Migrate development-tool artifact downloads and make font download/extraction failures fail the setup step | 1 | Automated | `tests/setup/development/fonts.bats`; `tests/setup/development/bitwarden-cli.bats`; `tests/setup/development/bun.bats`; `tests/setup/development/copilot.bats`; `tests/setup/development/fnm.bats`; `tests/setup/development/antigravity-cli.bats`; `tests/setup/development/pnpm.bats`; `tests/setup/development/uv.bats`; `tests/setup/development/opencode.bats` |
| 4 | [ ] | Route remote installer script downloads through the shared retry helper | 1 | Automated | `tests/setup/helpers/remote-installer.bats` |
| 5 | [ ] | Retry shell theme/plugin Git clones without exposing partial checkouts | 1 | Automated | `tests/setup/development/oh-my-zsh-downloads.bats` |
