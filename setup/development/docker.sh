#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../helpers/dispatcher.sh"
source "$(dirname "${BASH_SOURCE[0]}")/../../repository/docker/docker.sh"

install_docker() {
    local installed_ver
    if installed_ver="$(docker_version 2>/dev/null)" && docker_compose_version >/dev/null 2>&1; then
        printf 'skip: docker already installed (%s)\n' "$installed_ver"
    else
        # Install the Docker packages.
        sudo apt install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
        docker_dependencies
    fi

    # Post installation
    # https://docs.docker.com/engine/install/linux-postinstall/

    # Manage Docker as a non-root user
    sudo groupadd -f docker
    sudo usermod -aG docker "$USER"
}

docker_version() {
    docker --version 2>/dev/null | head -n 1 | grep .
}

docker_compose_version() {
    docker compose version 2>/dev/null | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
