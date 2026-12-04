#!/usr/bin/env bats
#
# copilot.bats — use-case tests for the Copilot CLI installer (issue #6).
# Black-box: only exit codes, stdout/stderr markers and filesystem state are
# asserted, never helper names. Hermetic: stubbed curl/uname, fixture release
# (tarball + genuine SHA256SUMS.txt) built at test time, sandboxed HOME,
# TMPDIR and PREFIX. No real network, sudo or system directories are ever
# touched. COPILOT_SRC overrides the script under test. Fail-closed: any
# failure exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${COPILOT_SRC:-$ROOT/provision/application/copilot/copilot.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/skip-bin" "$T/arch-bin" "$T/stubs" "$T/release" \
		"$T/payload" "$T/prefix" "$T/home" "$T/tmp"
	export STUB_DIR="$T/stubs"
	export STUB_RELEASE="$T/release"

	# Stub curl: logs every URL, answers only the fixture release endpoints
	# (the /releases/latest HEAD probe with a 302 location, SHA256SUMS.txt and
	# the per-tag asset), exits 22 otherwise — the same curl failure code.
	# Marker files force per-endpoint failures.
	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
dest="" prev="" url="" head=0
printf '%s\n' "$*" >> "$STUB_DIR/curl-args"
for a in "$@"; do
	[[ $prev == "-o" || $prev == "--output" ]] && dest=$a
	[[ $a == -*I* ]] && head=1
	case $a in *://*) url=$a ;; esac
	prev=$a
done
printf '%s\n' "$url" >> "$STUB_DIR/curl-calls"
case $url in
	*/releases/latest)
		[[ $head -eq 1 ]] || exit 22
		[[ -f $STUB_DIR/fail-latest ]] && exit 22
		if [[ -n $dest ]]; then
			printf 'location: https://github.com/github/copilot-cli/releases/tag/v9.9.9\n' > "$dest"
		else
			printf 'location: https://github.com/github/copilot-cli/releases/tag/v9.9.9\n'
		fi ;;
	*/SHA256SUMS.txt)
		[[ -f $STUB_DIR/fail-sums ]] && exit 22
		cp "$STUB_RELEASE/SHA256SUMS.txt" "$dest" ;;
	*/releases/download/*)
		[[ -f $STUB_DIR/fail-asset ]] && exit 22
		asset=${url##*/}
		[[ -f $STUB_RELEASE/$asset ]] || exit 22
		cp "$STUB_RELEASE/$asset" "$dest" ;;
	*) exit 22 ;;
esac
EOF
	chmod +x "$T/bin/curl"

	# Failing `copilot` first on PATH: a copilot that happens to live in
	# /usr/bin or /bin on the runner can never satisfy the skip guard in the
	# fresh-install cases. Only the skip case shadows it via skip-bin.
	cat > "$T/bin/copilot" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF
	chmod +x "$T/bin/copilot"

	# Stub copilot (skip guard) and stub uname (unsupported architecture).
	cat > "$T/skip-bin/copilot" <<'EOF'
#!/usr/bin/env bash
printf 'fake-copilot 9.9.9\n'
EOF
	chmod +x "$T/skip-bin/copilot"
	cat > "$T/arch-bin/uname" <<'EOF'
#!/usr/bin/env bash
case $1 in
	-m) printf 'riscv64\n' ;;
	-s) printf 'Linux\n' ;;
	*) exec /usr/bin/uname "$@" ;;
esac
EOF
	chmod +x "$T/arch-bin/uname"
}

teardown() {
	rm -rf "$T"
}

# Fixture release: tarball with a stub `copilot` binary at its root (real
# upstream layout), published under both linux arch names, checksums
# generated with the real sha256sum so the format is genuine.
fresh_release() {
	rm -rf "$T/release" "$T/payload" "$T/prefix" "$T/tmp"
	mkdir -p "$T/release" "$T/payload" "$T/prefix" "$T/tmp"
	rm -f "$T/stubs/curl-calls" "$T/stubs/fail-sums" "$T/stubs/fail-asset"
	cat > "$T/payload/copilot" <<'EOF'
#!/usr/bin/env bash
printf 'fake-copilot 9.9.9\n'
EOF
	chmod +x "$T/payload/copilot"
	tar -czf "$T/release/copilot-linux-x64.tar.gz" -C "$T/payload" copilot
	tar -czf "$T/release/copilot-linux-arm64.tar.gz" -C "$T/payload" copilot
	(cd "$T/release" &&
		sha256sum copilot-linux-x64.tar.gz copilot-linux-arm64.tar.gz \
		> SHA256SUMS.txt)
}

# Call the installer exactly like provision/install.sh sources+dispatches it,
# with a PATH that exposes only the stubs (plus coreutils).
# Sets OUT, ERR, RC. Extra PATH dirs arrive as $1 (colon list).
call() {
	local extrapath=${1:-}
	if OUT="$(env PATH="$extrapath$T/bin:/usr/bin:/bin" HOME="$T/home" \
		TMPDIR="$T/tmp" PREFIX="$T/prefix" STUB_DIR="$STUB_DIR" \
		STUB_RELEASE="$STUB_RELEASE" \
		bash "$SRC" install 2>"$T/stderr")"; then
		RC=0
	else
		RC=$?
	fi
	ERR="$(cat "$T/stderr")"
}

@test 'an installed copilot skips before any network' {
	fresh_release
	call "$T/skip-bin:"
	[[ $RC -eq 0 && $OUT == *"skip: copilot already installed"* &&
		! -s "$T/stubs/curl-calls" ]] ||
		diagnose "skip guard (rc=$RC out=[$OUT] calls=[$(cat "$T/stubs/curl-calls" 2>/dev/null)])"
}

@test 'a verified release installs to PREFIX/bin' {
	fresh_release
	call
	[[ $RC -eq 0 && -x "$T/prefix/bin/copilot" &&
		"$("$T/prefix/bin/copilot" --version)" == "fake-copilot 9.9.9" &&
		$OUT == *"installed: copilot fake-copilot 9.9.9"* ]] ||
		diagnose "verified install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'install fetches only the tag probe, checksums and release asset' {
	fresh_release
	call
	[[ "$(wc -l < "$T/stubs/curl-calls" 2>/dev/null)" -eq 3 ]] &&
		! grep -vqE '/(latest|SHA256SUMS\.txt|copilot-(linux-x64|linux-arm64)\.tar\.gz)$' \
			"$T/stubs/curl-calls" &&
		[[ $(grep -cF -- '--retry 3 --retry-all-errors' "$T/stubs/curl-args") -eq 3 ]] ||
		diagnose "download discipline (calls=[$(cat "$T/stubs/curl-calls" 2>/dev/null)])"
}

@test 'a tampered tarball is rejected with nothing installed' {
	fresh_release
	printf 'evil-bytes\n' | tee "$T/release/copilot-linux-x64.tar.gz" \
		"$T/release/copilot-linux-arm64.tar.gz" > /dev/null
	call
	[[ $RC -ne 0 && $ERR == *"checksum mismatch"* &&
		! -e "$T/prefix/bin/copilot" ]] ||
		diagnose "tampered tarball (rc=$RC err=[$ERR])"
}

@test 'an absent checksum line is rejected' {
	fresh_release
	( cd "$T/release" && sha256sum copilot-linux-x64.tar.gz |
		sed 's/ copilot-linux-x64\.tar\.gz/ copilot-win32-x64.zip/' > SHA256SUMS.txt )
	call
	[[ $RC -ne 0 && $ERR == *"no checksum published"* &&
		! -e "$T/prefix/bin/copilot" ]] ||
		diagnose "absent checksum line (rc=$RC err=[$ERR])"
}

@test 'a failed asset download aborts with no install' {
	fresh_release
	touch "$T/stubs/fail-asset"
	call
	[[ $RC -ne 0 && $ERR == *"cannot download"* &&
		! -e "$T/prefix/bin/copilot" ]] ||
		diagnose "failed asset download (rc=$RC err=[$ERR])"
}

@test 'an unsupported architecture is named in the error' {
	fresh_release
	call "$T/arch-bin:"
	[[ $RC -ne 0 && $ERR == *"unsupported architecture"* ]] ||
		diagnose "unsupported architecture (rc=$RC err=[$ERR])"
}

@test 'an un-runnable installed binary reports failure' {
	fresh_release
	printf '#!/usr/bin/env bash\nexit 3\n' > "$T/payload/copilot"
	chmod +x "$T/payload/copilot"
	tar -czf "$T/release/copilot-linux-x64.tar.gz" -C "$T/payload" copilot
	tar -czf "$T/release/copilot-linux-arm64.tar.gz" -C "$T/payload" copilot
	( cd "$T/release" &&
		sha256sum copilot-linux-x64.tar.gz copilot-linux-arm64.tar.gz \
		> SHA256SUMS.txt )
	call
	[[ $RC -ne 0 && $ERR == *"failed to run"* &&
		$OUT != *"installed: copilot"* ]] ||
		diagnose "un-runnable installed binary (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'a failed install returns to the caller with the caller trap intact' {
	fresh_release
	printf 'evil-bytes\n' | tee "$T/release/copilot-linux-x64.tar.gz" \
		"$T/release/copilot-linux-arm64.tar.gz" > /dev/null
	cat > "$T/parent-run.sh" <<'EOF'
#!/usr/bin/env bash
source "$1"
trap 'printf "EXIT_TRAP\n"' EXIT
install_copilot
rc=$?
printf 'SENTINEL rc=%s\n' "$rc"
exit "$rc"
EOF
	if PARENT="$(env PATH="$T/bin:/usr/bin:/bin" HOME="$T/home" TMPDIR="$T/tmp" \
		PREFIX="$T/prefix" STUB_DIR="$STUB_DIR" STUB_RELEASE="$STUB_RELEASE" \
		bash "$T/parent-run.sh" "$SRC" 2>/dev/null)"; then
		PRC=0
	else
		PRC=$?
	fi
	[[ $PRC -eq 1 && $PARENT == *"SENTINEL rc=1"* && $PARENT == *"EXIT_TRAP"* &&
		! -e "$T/prefix/bin/copilot" ]] ||
		diagnose "parent-run containment (rc=$PRC out=[$PARENT])"
}
