#!/usr/bin/env bash
# e2e-test.sh — Multipass e2e VM phase (extracted from test.sh).
# Defines run_e2e_phase(), snap_supported(), ensure_snapshot(); called by test.sh.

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

run_e2e_phase() {
	if ! command -v multipass >/dev/null 2>&1; then
		fail "multipass not installed"
		return
	fi

	apt_cache_started=0
	trap '[[ $KEEP -eq 0 ]] && multipass delete -p "$VM_NAME" >/dev/null 2>&1 || true; [[ $KEEP -eq 0 && ${apt_cache_started:-0} -eq 1 ]] && bash "$ROOT/tests/apt-cache/e2e-apt-cache.sh" stop >/dev/null 2>&1 || true' EXIT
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

	# Apt cache via apt-cacher-ng on the host (port 3142). Disabled with
	# E2E_APT_CACHE=0 for baseline reconfirmation runs; falls back to direct
	# upstream if the cache container cannot start.
	apt_cache_host_ip=""
	if [[ ${E2E_APT_CACHE:-1} -eq 1 ]]; then
		if apt_cache_host_ip="$(bash "$ROOT/tests/apt-cache/e2e-apt-cache.sh" start 2>/dev/null)"; then
			apt_cache_started=1
		fi
	fi
	OBSERVABILITY_E2E_APT_CACHE="${apt_cache_host_ip:+1}"
	export OBSERVABILITY_E2E_APT_CACHE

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
		cloud_init=""
		launch_args=(--name "$VM_NAME" --cpus 4 --memory 8G --disk 50G)
		if [[ ${apt_cache_started:-0} -eq 1 ]]; then
			cloud_init="$(bash "$ROOT/tests/apt-cache/e2e-apt-cache.sh" cloud-init "$apt_cache_host_ip" 2>/dev/null)"
		fi
		if [[ -n $cloud_init ]]; then
			launch_args+=(--cloud-init "$cloud_init")
		fi
		if multipass launch "$UBUNTU_IMAGE" "${launch_args[@]}"; then
			pass "multipass launch $UBUNTU_IMAGE"
		else
			fail "multipass launch $UBUNTU_IMAGE"
		fi
		multipass exec "$VM_NAME" -- cloud-init status --wait >/dev/null 2>&1 || true
		phase_end "launch + cloud-init"
		rm -f "$cloud_init"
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
	if bash "$ROOT/observability/e2e-observability.sh" install \
		multipass exec "$VM_NAME" -- env \
		CHEZMOI_NAME="Test" CHEZMOI_EMAIL="test@example.com" \
		OBSERVABILITY_RECORD_DIR="$OBSERVABILITY_VM_RECORD_DIR/install" \
		OBSERVABILITY_E2E_APP_PATHS=/home/ubuntu/ubuntu-workstation/observability/app-paths.tsv \
		OBSERVABILITY_RUN_ID="$OBSERVABILITY_RUN_ID" OBSERVABILITY_PHASE=install \
		OBSERVABILITY_COLLECTOR="$OBSERVABILITY_COLLECTOR" OBSERVABILITY_GIT_SHA="$OBSERVABILITY_GIT_SHA" \
		OBSERVABILITY_GIT_BRANCH="$OBSERVABILITY_GIT_BRANCH" OBSERVABILITY_VM_NAME="$VM_NAME" OBSERVABILITY_IMAGE="$OBSERVABILITY_IMAGE" \
		OBSERVABILITY_E2E_APT_CACHE="$OBSERVABILITY_E2E_APT_CACHE" \
		/home/ubuntu/ubuntu-workstation/uw install; then
		pass "install phase via CLI in VM"
	else
		fail "install phase via CLI in VM"
	fi
	phase_end "install phase via CLI in VM"

	phase_begin
	if bash "$ROOT/observability/e2e-observability.sh" post-install \
		multipass exec "$VM_NAME" -- env \
		SKIP_UPGRADE=1 \
		OBSERVABILITY_RECORD_DIR="$OBSERVABILITY_VM_RECORD_DIR/post-install" \
		OBSERVABILITY_E2E_APP_PATHS=/home/ubuntu/ubuntu-workstation/observability/app-paths.tsv \
		OBSERVABILITY_RUN_ID="$OBSERVABILITY_RUN_ID" OBSERVABILITY_PHASE=post-install \
		OBSERVABILITY_COLLECTOR="$OBSERVABILITY_COLLECTOR" OBSERVABILITY_GIT_SHA="$OBSERVABILITY_GIT_SHA" \
		OBSERVABILITY_GIT_BRANCH="$OBSERVABILITY_GIT_BRANCH" OBSERVABILITY_VM_NAME="$VM_NAME" OBSERVABILITY_IMAGE="$OBSERVABILITY_IMAGE" \
		OBSERVABILITY_E2E_APT_CACHE="$OBSERVABILITY_E2E_APT_CACHE" \
		/home/ubuntu/ubuntu-workstation/uw post-install; then
		pass "post-install phase via CLI in VM"
	else
		fail "post-install phase via CLI in VM"
	fi
	phase_end "post-install phase via CLI in VM"

	phase_begin
	report_out="$(mktemp)"
	if multipass exec "$VM_NAME" -- \
		/home/ubuntu/ubuntu-workstation/uw report >"$report_out" &&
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

	if db_path="$(multipass exec "$VM_NAME" -- /home/ubuntu/ubuntu-workstation/uw progress --path 2>/dev/null)" && [[ -n $db_path ]]; then
		obs_dir="${E2E_OBSERVABILITY_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/ubuntu-workstation/observability}/$OBSERVABILITY_RUN_ID"
		mkdir -p "$obs_dir"
		if multipass exec "$VM_NAME" -- base64 "$db_path" 2>/dev/null | base64 -d >"$obs_dir/state.db" 2>/dev/null && [[ -s $obs_dir/state.db ]]; then
			printf 'progress db: %s\n' "$obs_dir/state.db"
		else
			rm -f "$obs_dir/state.db"
		fi
	fi

	printf '[+%ds] Multipass e2e total (tip: --reuse skips launch, restore %s.%s resets dirty VM to clean base)\n' "$((SECONDS - vm_start))" "$VM_NAME" "$SNAPSHOT"

	if [[ $KEEP -eq 1 ]]; then
		printf 'keeping VM %s running for inspection\n' "$VM_NAME"
	fi
}
