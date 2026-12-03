#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"
source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/apt-source.sh"

install_github_cli_repository() {
	sudo install -m 0755 -d /etc/apt/keyrings
	sudo curl -fsSL \
		https://cli.github.com/packages/githubcli-archive-keyring.gpg \
		-o /etc/apt/keyrings/githubcli-archive-keyring.gpg
	sudo chmod go+r /etc/apt/keyrings/githubcli-archive-keyring.gpg
	apt_source_write github-cli.sources <<EOF
Types: deb
URIs: https://cli.github.com/packages
Suites: stable
Components: main
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/githubcli-archive-keyring.gpg
EOF
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
