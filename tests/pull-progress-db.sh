#!/usr/bin/env bash
# Copy the SQLite progress database from this worktree's kept Multipass VM to
# the host for local inspection (e.g., Beekeeper Studio).
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$ROOT/state.db}"
VM_NAME="$(bash "$ROOT/tests/vm-name.sh" "$ROOT")"

db_path="$(multipass exec "$VM_NAME" -- /home/ubuntu/ubuntu-workstation/uw progress --path)"
mkdir -p "$(dirname "$OUT")"
multipass transfer "$VM_NAME:$db_path" "$OUT"
printf 'copied %s:%s -> %s\n' "$VM_NAME" "$db_path" "$OUT"
