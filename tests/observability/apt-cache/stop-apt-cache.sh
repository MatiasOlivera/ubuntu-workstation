#!/usr/bin/env bash
# stop-apt-cache.sh — stop and remove the apt-cacher-ng cache container.
#
# Stops the cache container started by start-apt-cache.sh. The host-mounted
# cache dir is preserved so cached .deb files survive across restarts.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"
COMPOSE_FILE="$REPO_ROOT/tests/observability/apt-cache/compose.apt-cache.yml"

docker compose -f "$COMPOSE_FILE" down --remove-orphans
