#!/usr/bin/env bash
# report.sh — read-only entry point for the workstation conformance reports.
# Runs the app, configuration and summary reports in order. Never installs
# anything and always exits 0.
# shellcheck disable=SC2317 # the EXIT trap runs after the explicit exit

REPORT_DIR="$(cd "$(dirname "$0")" && pwd)"

tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/uw-report.XXXXXXXX")" || exit 0
export UW_REPORT_RESULTS="$tmpdir/results"
: > "$UW_REPORT_RESULTS"
trap 'rm -rf "$tmpdir"' EXIT

for report in versions config summary; do
	bash "$REPORT_DIR/$report.sh" || true
done

exit 0
