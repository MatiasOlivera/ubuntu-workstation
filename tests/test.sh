#!/usr/bin/env bash
# [Architecture] Uses Facade
#
# test.sh — Docker static gate by default, plus Multipass e2e with --vm.
# Fail-closed: any failure exits 1.

UBUNTU_IMAGE="26.04"
SNAPSHOT="base"

RUN_VM=0
KEEP=0
REUSE=0

usage() {
	printf 'Usage: %s [--vm [--keep] [--reuse]]\n' "$0" >&2
}

while [[ $# -gt 0 ]]; do
	case $1 in
	--vm) RUN_VM=1 ;;
	--keep) KEEP=1 ;;
	--reuse) REUSE=1 ;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		usage
		exit 1
		;;
	esac
	shift
done

if [[ $KEEP -eq 1 || $REUSE -eq 1 ]] && [[ $RUN_VM -eq 0 ]]; then
	usage
	exit 1
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PROVISION_DIR="$ROOT/provision"
FAILURES=0

# shellcheck source=tests/vm-lock.sh
source "$ROOT/tests/vm-lock.sh"

VM_NAME=
if [[ $RUN_VM -eq 1 ]]; then
	VM_NAME="$(bash "$ROOT/tests/vm-name.sh" "$ROOT")"
	# Reject a contender before any VM work or static check runs.
	if ! vm_lock_acquire "$VM_NAME"; then
		exit 1
	fi
	printf 'e2e VM for this worktree: %s\n' "$VM_NAME"
fi

fail() {
	printf 'FAIL: %s\n' "$1" >&2
	FAILURES=$((FAILURES + 1))
}

pass() {
	printf 'ok: %s\n' "$1"
}

# ponytail: SECONDS wall-clock only, no per-command profiling; use
# `systemd-analyze` in-VM if finer data is ever needed.
phase_start=0
phase_begin() {
	phase_start=$SECONDS
}
phase_end() {
	printf '[+%ds] %s\n' "$((SECONDS - phase_start))" "$1"
}

snap_supported() {
	multipass snapshot --help >/dev/null 2>&1
}

ensure_snapshot() {
	# Best-effort clean-base snapshot right after launch so a dirty
	# --reuse VM can reset without paying launch cost:
	# multipass restore "$VM_NAME.$SNAPSHOT"
	snap_supported || return 0
	if multipass info "$VM_NAME" 2>/dev/null | grep -qw "$SNAPSHOT"; then
		return 0
	fi
	multipass snapshot "$VM_NAME" --name "$SNAPSHOT" >/dev/null 2>&1 || true
}

run_static_checks() {
	printf 'versions: bash=%s bats=%s shellcheck=%s\n' \
		"$BASH_VERSION" \
		"$(command -v bats >/dev/null 2>&1 && bats --version 2>/dev/null | head -n 1 || echo missing)" \
		"$(command -v shellcheck >/dev/null 2>&1 && shellcheck --version 2>/dev/null | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -n 1 || echo missing)"

	mapfile -t ALL_SCRIPTS < <(find "$PROVISION_DIR" -name '*.sh' -not -path "$ROOT/.git/*" | sort)

	# 1. syntax: bash -n over every script
	for f in "${ALL_SCRIPTS[@]}"; do
		if bash -n "$f"; then
			pass "bash -n $f"
		else
			fail "bash -n $f"
		fi
	done

	# 2. every library script is sourced by install.sh or post-install.sh.
	for f in "${ALL_SCRIPTS[@]}"; do
		case "$f" in
		"$PROVISION_DIR/install.sh" | "$PROVISION_DIR/post-install.sh") continue ;;
		"$PROVISION_DIR/shared/"* | "$PROVISION_DIR/package/"*) continue ;;
		esac
		if reason="$(bash "$ROOT/tests/contract-check.sh" sourced "$PROVISION_DIR/install.sh" "$PROVISION_DIR/post-install.sh" "$f" 2>&1)"; then
			pass "sourced $f"
		else
			fail "${reason:-not sourced: $f}"
		fi
	done

	# 3. source-only: each library script defines >=1 install_*/config_* function
	# at top level and has no top-level commands. Parsed as text — scripts are
	# never sourced here, so the check cannot execute untrusted repo code.
	for f in "${ALL_SCRIPTS[@]}"; do
		case "$f" in
		"$PROVISION_DIR/install.sh" | "$PROVISION_DIR/post-install.sh") continue ;;
		"$PROVISION_DIR/shared/"* | "$PROVISION_DIR/package/"*) continue ;;
		esac
		if reason="$(bash "$ROOT/tests/source-only-check.sh" "$f" 2>&1)"; then
			pass "source-only $f"
		else
			fail "source-only $f: ${reason:-check failed}"
		fi
	done

	# 3b. capability sources point only down the allowed dependency direction.
	if bash "$ROOT/tests/dependency-check.sh"; then
		pass "dependency direction"
	else
		fail "dependency direction"
	fi

	# 3c. report manifests are well-formed and owned by their capability.
	if bash "$ROOT/tests/reports/manifest-check.sh"; then
		pass "report manifests"
	else
		fail "report manifests"
	fi

	# 3d. support packages are installed only by their package leaf.
	if bash "$ROOT/tests/dependency-declaration-check.sh"; then
		pass "dependency declarations"
	else
		fail "dependency declarations"
	fi

	# 4. every *config*.sh works standalone (BASH_SOURCE guard via tests/contract-check.sh)
	while IFS= read -r f; do
		if reason="$(bash "$ROOT/tests/contract-check.sh" guard "$f" 2>&1)"; then
			pass "standalone guard $f"
		else
			fail "${reason:-standalone guard missing in $f}"
		fi
	done < <(find "$PROVISION_DIR" -name '*config*.sh' -not -path "$ROOT/.git/*" | sort)

	# 5. shellcheck is declared: a missing tool must fail, never turn into a skip.
	# SC1091 (can't follow $VAR sources) excluded: check 2 verifies targets exist.
	if command -v shellcheck >/dev/null 2>&1 && shellcheck -e SC1091 "${ALL_SCRIPTS[@]}"; then
		pass "shellcheck"
	else
		fail "shellcheck (shellcheck required)"
	fi

	# 6. Go unit tests: pinned toolchain, offline, no host mutation.
	if bash "$ROOT/tests/go-test.sh"; then
		pass "go test ./..."
	else
		fail "go test ./..."
	fi

	# 7. Python metadata parser unit tests: hermetic, no network, no host mutation.
	mapfile -t PYTHON_TEST_DIRS < <(
		find "$ROOT/provision" -type f -name 'test_*.py' -printf '%h\n' | sort -u
	)
	if [[ ${#PYTHON_TEST_DIRS[@]} -eq 0 ]]; then
		fail "python3 -m unittest"
	else
		for dir in "${PYTHON_TEST_DIRS[@]}"; do
			if (cd "$ROOT" && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s "$dir" -p 'test_*.py' -v); then
				pass "python3 -m unittest $dir"
			else
				fail "python3 -m unittest $dir"
			fi
		done
	fi

	# 8. functional tests: every *.bats under tests/ and setup capabilities must pass.
	# Stubs included: tests must mock secrets/network (never touch the real thing).
	if ! command -v bats >/dev/null 2>&1; then
		fail "bats not installed (install bats or run: docker compose -f tests/compose.yml run --rm test)"
	else
		mapfile -t FUNCTIONAL_TESTS < <(
			find "$ROOT/tests" "$ROOT/provision" -name '*.bats' -not -path "$ROOT/.git/*" | sort
		)
		if [[ ${#FUNCTIONAL_TESTS[@]} -eq 0 ]]; then
			fail "no functional tests found under $ROOT/tests"
		else
			for f in "${FUNCTIONAL_TESTS[@]}"; do
				if bats "$f"; then
					pass "functional $f"
				else
					fail "functional $f"
				fi
			done
		fi
	fi
}

if [[ ${TESTS_IN_CONTAINER:-0} != 1 ]]; then
	if [[ $RUN_VM -eq 1 ]]; then
		if docker compose -f "$ROOT/tests/compose.yml" run --rm test; then
			pass "Docker test gate"
		else
			fail "Docker test gate"
		fi
	else
		exec docker compose -f "$ROOT/tests/compose.yml" run --rm test
	fi
elif [[ $RUN_VM -eq 1 ]]; then
	fail "Multipass e2e must be started outside the test container"
else
	run_static_checks
fi

# Phase 2 — Multipass e2e on a fresh Ubuntu VM (only with --vm).
# Skipped when Phase 1 failed: never boot a VM on a broken tree.
if [[ $RUN_VM -eq 1 && $FAILURES -eq 0 ]]; then
	if ! command -v multipass >/dev/null 2>&1; then
		fail "multipass not installed"
	else
		trap '[[ $KEEP -eq 0 ]] && multipass delete -p "$VM_NAME" >/dev/null 2>&1 || true' EXIT
		vm_start=$SECONDS

		# Observability records are written inside the VM, then copied to the
		# host by the phase wrapper before the cleanup trap can delete the VM.
		OBSERVABILITY_VM_NAME=$VM_NAME
		OBSERVABILITY_VM_RECORD_DIR=/home/ubuntu/.ubuntu-workstation-observability
		OBSERVABILITY_RUN_ID="$(date -u +%Y%m%dT%H%M%SZ)-$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
		OBSERVABILITY_GIT_SHA="$(git -C "$ROOT" rev-parse HEAD 2>/dev/null || true)"
		OBSERVABILITY_GIT_BRANCH="$(git -C "$ROOT" rev-parse --abbrev-ref HEAD 2>/dev/null || true)"
		OBSERVABILITY_IMAGE=$UBUNTU_IMAGE
		export OBSERVABILITY_VM_NAME OBSERVABILITY_VM_RECORD_DIR OBSERVABILITY_RUN_ID OBSERVABILITY_GIT_SHA OBSERVABILITY_GIT_BRANCH OBSERVABILITY_IMAGE

		if [[ $REUSE -eq 1 ]] && multipass list 2>/dev/null | grep -qw "$VM_NAME"; then
			phase_begin
			multipass start "$VM_NAME" >/dev/null 2>&1 || true
			phase_end "reuse VM $VM_NAME (skip launch, keep apt caches for fast re-run)"
			pass "reuse VM $VM_NAME (skip launch)"
		else
			if multipass list 2>/dev/null | grep -qw "$VM_NAME"; then
				multipass delete -p "$VM_NAME" || fail "delete stale VM $VM_NAME"
			fi

			phase_begin
			if multipass launch "$UBUNTU_IMAGE" --name "$VM_NAME" --cpus 2 --memory 4G --disk 50G; then
				pass "multipass launch $UBUNTU_IMAGE"
			else
				fail "multipass launch $UBUNTU_IMAGE"
			fi
			multipass exec "$VM_NAME" -- cloud-init status --wait >/dev/null 2>&1 || true
			phase_end "launch + cloud-init"
			phase_begin
			ensure_snapshot
			phase_end "base snapshot"
		fi

		# A Multipass VM reaches the host through its NAT gateway, not the
		# host's own default route. Ask the VM once it exists.
		OBSERVABILITY_COLLECTOR=
		vm_host_ip="$(multipass exec "$VM_NAME" -- ip -4 route show default 2>/dev/null | awk '{ print $3; exit }')"
		if [[ -n $vm_host_ip ]] && command -v curl >/dev/null 2>&1; then
			if curl -sS --max-time 2 -o /dev/null -X POST \
				-H 'Content-Type: application/json' -d '{"resourceSpans":[]}' \
				http://localhost:4318/v1/traces 2>/dev/null; then
				OBSERVABILITY_COLLECTOR="http://$vm_host_ip:4318"
			else
				printf 'warning: live observability collector unreachable; continuing with durable records only\n' >&2
			fi
		fi
		export OBSERVABILITY_COLLECTOR

		# Multipass is snap-confined: staging must be a plain home path, not /tmp.
		cli_dir="$(mktemp -d "$HOME/ubuntu-workstation-cli.XXXXXX")"
		phase_begin
		if (cd "$ROOT" && GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off \
			go build -o "$cli_dir/uw" ./workstation/cmd/uw); then
			pass "build CLI for VM"
		else
			fail "build CLI for VM"
		fi
		phase_end "build CLI for VM"

		phase_begin
		tarball="$(mktemp "$HOME/ubuntu-workstation-test.XXXXXX.tar.gz")"
		if tar -czf "$tarball" --exclude=.git -C "$ROOT" . &&
			multipass transfer "$tarball" "$VM_NAME:/home/ubuntu/ubuntu-workstation.tar.gz" &&
			multipass exec "$VM_NAME" -- mkdir -p /home/ubuntu/ubuntu-workstation &&
			multipass exec "$VM_NAME" -- tar -xzf /home/ubuntu/ubuntu-workstation.tar.gz -C /home/ubuntu/ubuntu-workstation; then
			pass "transfer repo to VM"
		else
			fail "transfer repo to VM"
		fi
		rm -f "$tarball"
		phase_end "transfer repo to VM"

		phase_begin
		if multipass transfer "$cli_dir/uw" \
			"$VM_NAME:/home/ubuntu/ubuntu-workstation/uw" &&
			multipass exec "$VM_NAME" -- chmod +x /home/ubuntu/ubuntu-workstation/uw; then
			pass "transfer CLI to VM"
		else
			fail "transfer CLI to VM"
		fi
		rm -rf "$cli_dir"
		phase_end "transfer CLI to VM"

		phase_begin
		bootstrap_out="$(mktemp)"
		if multipass exec "$VM_NAME" -- bash -c \
			'cd /home/ubuntu/ubuntu-workstation && bash uw.sh && ./uw help' >"$bootstrap_out" &&
			grep -q 'already installed' "$bootstrap_out" &&
			grep -q 'Usage: uw' "$bootstrap_out"; then
			pass "bootstrap no-op and CLI help in VM"
		else
			fail "bootstrap no-op and CLI help in VM"
			cat "$bootstrap_out" >&2 || true
		fi
		rm -f "$bootstrap_out"
		phase_end "bootstrap no-op and CLI help in VM"

		phase_begin
		if multipass exec "$VM_NAME" -- bash -c 'command -v go >/dev/null 2>&1'; then
			fail "no Go toolchain in VM"
		else
			pass "no Go toolchain in VM"
		fi
		phase_end "no Go toolchain in VM"

		phase_begin
		if bash "$ROOT/tests/e2e-observability.sh" install \
			multipass exec "$VM_NAME" -- env \
			CHEZMOI_NAME="Test" CHEZMOI_EMAIL="test@example.com" \
			OBSERVABILITY_RECORD_DIR="$OBSERVABILITY_VM_RECORD_DIR/install" \
			OBSERVABILITY_E2E_APP_PATHS=/home/ubuntu/ubuntu-workstation/tests/observability/app-paths.tsv \
			OBSERVABILITY_RUN_ID="$OBSERVABILITY_RUN_ID" OBSERVABILITY_PHASE=install \
			OBSERVABILITY_COLLECTOR="$OBSERVABILITY_COLLECTOR" OBSERVABILITY_GIT_SHA="$OBSERVABILITY_GIT_SHA" \
			OBSERVABILITY_GIT_BRANCH="$OBSERVABILITY_GIT_BRANCH" OBSERVABILITY_VM_NAME="$VM_NAME" OBSERVABILITY_IMAGE="$OBSERVABILITY_IMAGE" \
			/home/ubuntu/ubuntu-workstation/uw install; then
			pass "install phase via CLI in VM"
		else
			fail "install phase via CLI in VM"
		fi
		phase_end "install phase via CLI in VM"

		phase_begin
		if bash "$ROOT/tests/e2e-observability.sh" post-install \
			multipass exec "$VM_NAME" -- env \
			SKIP_UPGRADE=1 \
			OBSERVABILITY_RECORD_DIR="$OBSERVABILITY_VM_RECORD_DIR/post-install" \
			OBSERVABILITY_E2E_APP_PATHS=/home/ubuntu/ubuntu-workstation/tests/observability/app-paths.tsv \
			OBSERVABILITY_RUN_ID="$OBSERVABILITY_RUN_ID" OBSERVABILITY_PHASE=post-install \
			OBSERVABILITY_COLLECTOR="$OBSERVABILITY_COLLECTOR" OBSERVABILITY_GIT_SHA="$OBSERVABILITY_GIT_SHA" \
			OBSERVABILITY_GIT_BRANCH="$OBSERVABILITY_GIT_BRANCH" OBSERVABILITY_VM_NAME="$VM_NAME" OBSERVABILITY_IMAGE="$OBSERVABILITY_IMAGE" \
			/home/ubuntu/ubuntu-workstation/uw post-install; then
			pass "post-install phase via CLI in VM"
		else
			fail "post-install phase via CLI in VM"
		fi
		phase_end "post-install phase via CLI in VM"

		phase_begin
		report_out="$(mktemp)"
		if multipass exec "$VM_NAME" -- \
			bash /home/ubuntu/ubuntu-workstation/reports/report.sh >"$report_out" &&
			{ grep -q '^Defined state: PRESENT (' "$report_out" ||
			{ grep -q '^Defined state: INCOMPLETE: ' "$report_out" &&
				grep -qE '^\| [^|]+ \| MISSING \|$' "$report_out"; }; }; then
			pass "report: verdict matches the fresh VM state"
		else
			fail "report: defined state present in fresh VM"
			cat "$report_out" >&2 || true
		fi
		rm -f "$report_out"
		phase_end "fresh-VM report"

		phase_begin
		if multipass exec "$VM_NAME" -- which git docker zsh curl; then
			pass "smoke: git docker zsh curl in VM"
		else
			fail "smoke: git docker zsh curl in VM"
		fi
		phase_end "smoke"

		printf '[+%ds] Multipass e2e total (tip: --reuse skips launch, restore %s.%s resets dirty VM to clean base)\n' "$((SECONDS - vm_start))" "$VM_NAME" "$SNAPSHOT"

		if [[ $KEEP -eq 1 ]]; then
			printf 'keeping VM %s running for inspection\n' "$VM_NAME"
		fi
	fi
elif [[ $RUN_VM -eq 1 ]]; then
	printf 'skip: Multipass e2e (Phase 1 failed)\n'
fi

if [[ $FAILURES -gt 0 ]]; then
	printf '%d check(s) failed\n' "$FAILURES" >&2
	exit 1
fi
printf 'all checks passed\n'
