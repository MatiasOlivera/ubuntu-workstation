#!/usr/bin/env bash
# Copy the SQLite progress database from this worktree's kept Multipass VM to
# the host for local inspection (e.g., Beekeeper Studio).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$ROOT/state.db}"
VM_NAME="$(bash "$ROOT/tests/vm-name.sh" "$ROOT")"

db_path="$(multipass exec "$VM_NAME" -- /home/ubuntu/ubuntu-workstation/uw progress --path)"
mkdir -p "$(dirname "$OUT")"
# Stream via base64 so snap-confined multipass works for /tmp and dot-dirs too.
multipass exec "$VM_NAME" -- base64 "$db_path" | base64 -d >"$OUT"
printf 'copied %s:%s -> %s\n' "$VM_NAME" "$db_path" "$OUT"
