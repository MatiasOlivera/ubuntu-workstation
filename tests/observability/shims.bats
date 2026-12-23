#!/usr/bin/env bats
#
# shims.bats — hermetic tests for download/package-manager child spans.
# Real binaries are stubbed through OBSERVABILITY_E2E_REAL_*; no network or sudo is used.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
OBSERVABILITY_SRC="$ROOT/tests/observability/observability.sh"
SHIM_DIR="$ROOT/tests/observability/observability-shims"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/stubs" "$T/records" "$T/helper"
	export STUB_DIR="$T/stubs" OBSERVABILITY_RECORD_DIR="$T/records"
	SPANS="$T/records/spans.jsonl"

	# Each stub records its invocation. The curl stub also bumps the network
	# counter fixture so the shim observes a byte delta after the call.
	cat > "$T/netdev" <<'EOF'
  Inter-|   Receive                                                |  Transmit
   face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
   eth0: 1000    0    0    0    0    0    0    0     500    0    0    0    0    0    0    0
EOF
	export OBSERVABILITY_E2E_NET_DEV="$T/netdev"
	cat > "$STUB_DIR/real-curl" <<'EOF'
#!/usr/bin/env bash
: > "$STUB_DIR/curl-called"
printf '%s\n' "$*" > "$STUB_DIR/curl-args"
awk '{ if ($1 ~ /eth0:/) { $2 = $2 + 4096; $10 = $10 + 1024 } print }' \
	"$OBSERVABILITY_E2E_NET_DEV" > "$OBSERVABILITY_E2E_NET_DEV.next"
mv "$OBSERVABILITY_E2E_NET_DEV.next" "$OBSERVABILITY_E2E_NET_DEV"
exit 0
EOF
	cat > "$STUB_DIR/real-sudo" <<EOF
#!/usr/bin/env bash
: > "$STUB_DIR/sudo-called"
printf '%s\n' "\$*" > "$STUB_DIR/sudo-args"
exit 0
EOF
	chmod +x "$STUB_DIR/real-curl" "$STUB_DIR/real-sudo"

	export OBSERVABILITY_E2E_REAL_CURL="$STUB_DIR/real-curl"
	export OBSERVABILITY_E2E_REAL_WGET="$STUB_DIR/real-curl"
	export OBSERVABILITY_E2E_REAL_GIT="$STUB_DIR/real-curl"
	export OBSERVABILITY_E2E_REAL_SUDO="$STUB_DIR/real-sudo"
	export OBSERVABILITY_E2E_HELPER="$OBSERVABILITY_SRC"
	export OBSERVABILITY_PHASE=install

	cat > "$T/run.sh" <<EOF
#!/usr/bin/env bash
source "$OBSERVABILITY_SRC"
source "$ROOT/tests/observability/steps.sh"
observability_init shims-run http://127.0.0.1:1
# keepalive must not produce a child span
sudo -n true
fake_app() {
	curl -fsSL https://example.invalid/app.deb -o /tmp/app.deb
	sudo apt install -y example
}
step fake_app
report_failed_steps || exit 1
EOF
}

teardown() {
	rm -rf "$T"
}

run_shims() {
	run bash "$T/run.sh"
}

check_has() {
	local name=$1 pattern=$2
	grep -Eq -- "$pattern" "$SPANS" || diagnose "$name"
}

@test 'the wrapped step completes and calls the real curl and sudo' {
	run_shims
	[[ $status -eq 0 ]] || diagnose "run: status $status"
	[[ -f $STUB_DIR/curl-called ]] || diagnose 'curl: real binary never called'
	[[ -f $STUB_DIR/sudo-called ]] || diagnose 'sudo: real binary never called'
}

@test 'the span record contains download and package-manager spans' {
	run_shims
	[[ -f $SPANS ]] || diagnose 'spans: record missing'
	check_has 'download span' '"kind":"download"'
	check_has 'download name is the command' '"name":"curl"'
	check_has 'download host attribute' '"key":"url_host","value":{"stringValue":"example.invalid"}'
	check_has 'download host is queryable' '"url_host":"example.invalid"'
	check_has 'package-manager span' '"kind":"package-manager"'
	check_has 'package-manager name is apt' '"name":"apt"'
	check_has 'network byte delta' '"key":"bytes_net_approx","value":{"intValue":[1-9][0-9]*}'
	check_has 'bundled label' '"key":"download_and_install","value":{"stringValue":"bundled"}'
}

@test 'child spans point at the step span' {
	run_shims
	step_id=$(grep '"kind":"step"' "$SPANS" |
		sed -n 's/.*"trace_id":"[^"]*","span_id":"\([0-9a-f]*\)".*/\1/p' | head -n 1)
	[[ -n $step_id ]] && grep -q "\"parent_span_id\":\"$step_id\"" "$SPANS" ||
		diagnose 'child spans do not point at the step span'
}

@test 'the keepalive call produces no child span' {
	run_shims
	if grep -q '"name":"true"' "$SPANS" || grep -q '"name":"sudo"' "$SPANS"; then
		diagnose 'keepalive produced a child span'
	fi
}

@test 'exactly one download span is recorded per curl call' {
	run_shims
	[[ $(grep -c '"kind":"download"' "$SPANS") -eq 1 ]] ||
		diagnose 'expected exactly one download span'
}

@test 'shims are installed and executable' {
	[[ -d $SHIM_DIR ]] || diagnose "$SHIM_DIR missing (red state: no shims)"
	grep -q '^observability_install_shims()' "$OBSERVABILITY_SRC" ||
		diagnose 'observability_install_shims missing (red state)'
	run_shims
	[[ -f $T/records/shims/curl && -x $T/records/shims/curl ]] ||
		diagnose 'shims not installed'
}
