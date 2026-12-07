#!/usr/bin/env bash
# start-apt-cache.sh — start the apt-cacher-ng cache container and report the host IP.
#
# Starts the apt-cacher-ng container (port 3142) if it is not already running,
# waits for readiness via /acng-report.html, then prints the host IP the VM
# should use to reach the cache. Safe to run multiple times (idempotent).
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"
COMPOSE_FILE="$REPO_ROOT/tests/observability/apt-cache/compose.apt-cache.yml"
CACHE_DIR="$REPO_ROOT/tests/observability/apt-cache/apt-cache-data"
PORT=3142

mkdir -p "$CACHE_DIR"

# Start (or leave running) the cache container. `up -d` is idempotent.
docker compose -f "$COMPOSE_FILE" up -d

# Wait for readiness: /acng-report.html must respond.
for _ in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:$PORT/acng-report.html" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

if ! curl -fsS "http://127.0.0.1:$PORT/acng-report.html" >/dev/null 2>&1; then
  echo "error: apt-cacher-ng did not become ready on port $PORT" >&2
  exit 1
fi

# Report the host IP reachable from the VM (source IP used for outbound traffic,
# i.e. the NAT gateway the VM routes through).
HOST_IP=$(ip -4 route get 1.1.1.1 | awk '{for (i=1;i<=NF;i++) if ($i=="src") {print $(i+1); exit}}')
if [ -z "${HOST_IP:-}" ]; then
  echo "error: could not determine host IP" >&2
  exit 1
fi

echo "$HOST_IP"
