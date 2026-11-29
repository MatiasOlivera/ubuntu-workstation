# ubuntu-workstation

## Description

This is a versioned definition of my Ubuntu workstation. When I reinstall Ubuntu,
a clone and the setup commands put my apps, tools and configuration back.

It is for my own computers and a fresh install, not for other people's
environments or upgrading an existing one. Everything is in git, so a change can
be reviewed and reverted before it reaches a computer.

The [Constitution](specs/constitution.md) records the goal, boundaries and
constraints; [Infrastructure as code](docs/infrastructure-as-code.md) explains
the principles behind the setup.

## Development toolchain

New repository tooling uses Go. The exact version is pinned in `go.mod`
(`toolchain go1.27.4`); from that directory, Go 1.21+ selects it automatically
with the default `GOTOOLCHAIN=auto`. Install the exact version from
[go.dev/dl](https://go.dev/dl/) and add `/usr/local/go/bin` to your `PATH`.
Checks fail until the pinned version is installed; CI and the isolated test
image set it up from the same pin.

## Installation

Designed for Ubuntu 26.04 LTS. The first run asks for your Git name and email once.
Restart the shell after `install.sh` so the new login shell and group memberships
take effect.

```sh
git clone https://github.com/MatiasOlivera/ubuntu-workstation ubuntu-workstation
cd ubuntu-workstation
./setup/install.sh
./setup/post-install.sh
```

Some setup steps are manual — one-time MCP sign-in and apps the scripts cannot
install; see [manual steps](setup/manual-steps.md).

## Usage

Re-run `./setup/install.sh` after pulling changes; it skips work already done.
`./reports/versions.sh` reports the versions of everything the scripts manage.

## Support

- Bugs and questions: [open an issue](https://github.com/MatiasOlivera/ubuntu-workstation/issues).
- [Dotfiles](docs/dotfiles.md) — secrets and chezmoi apply.
- [Agent credentials runbook](docs/runbooks/agent-credentials-runbook.md) — vault → keyring bridge and troubleshooting.

## License

MIT — see [LICENSE](LICENSE).
