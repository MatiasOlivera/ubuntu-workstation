# ubuntu-workstation

## Description

This is a versioned definition of my Ubuntu workstation. When I reinstall Ubuntu,
a clone and the setup commands put my apps, tools and configuration back.

It is for my own Ubuntu computers—both fresh installs and converging an
already-installed machine—not for other people's environments or OS release
upgrades. Everything is in git, so a change can be reviewed and reverted before
it reaches a computer.

The [Constitution](specs/constitution.md) records the goal, boundaries and
constraints; [Infrastructure as code](docs/infrastructure-as-code.md) explains
the principles behind the setup.

## Installation

Designed for Ubuntu 26.04 LTS. The first run asks for your Git name and email once.
Restart the shell after the install phase so the new login shell and group
memberships take effect.

```sh
git clone https://github.com/MatiasOlivera/ubuntu-workstation ubuntu-workstation
cd ubuntu-workstation
bash uw.sh
./uw install
./uw post-install
```

`uw.sh` is a one-time bootstrap: it fetches the latest released CLI, checks it
against the digest published with it, and installs `./uw`. It is safe to rerun.

Some setup steps are manual — one-time MCP sign-in and apps the setup cannot
install; see [manual steps](docs/manual-steps.md).

## Usage

Re-run `./uw install` after pulling changes; it skips work already done.
`./uw report` reports the defined state of everything the setup manages.

## Support

- Bugs and questions: [open an issue](https://github.com/MatiasOlivera/ubuntu-workstation/issues).
- [Contributing](CONTRIBUTING.md) — development environment and checks.
- [Dotfiles](docs/dotfiles.md) — secrets and chezmoi apply.
- [Agent credentials runbook](docs/runbooks/agent-credentials-runbook.md) — vault → keyring bridge and troubleshooting.

## License

MIT — see [LICENSE](LICENSE).
