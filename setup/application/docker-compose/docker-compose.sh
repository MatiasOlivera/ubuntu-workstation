#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_docker_compose() {
    local installed_ver
    if installed_ver="$(docker_compose_version 2>/dev/null)"; then
        printf 'skip: docker compose already installed (%s)\n' "$installed_ver"
        return 0
    fi
    sudo apt install -y docker-compose-plugin
}

docker_compose_version() {
    docker compose version 2>/dev/null | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
