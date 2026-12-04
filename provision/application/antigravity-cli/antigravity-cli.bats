#!/usr/bin/env bats
# antigravity-cli.bats — hermetic behavior tests for the Antigravity CLI installer.

ROOT="$(cd "$BATS_TEST_DIRNAME/../../.." && pwd)"
SRC="${ANTIGRAVITY_CLI_SRC:-$ROOT/provision/application/antigravity-cli/antigravity-cli.sh}"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

setup() {
	T="$(mktemp -d)"
	mkdir -p "$T/bin" "$T/stubs" "$T/payload" "$T/home" "$T/tmp"
	export STUB_DIR="$T/stubs"

	cat > "$T/bin/curl" <<'EOF'
#!/usr/bin/env bash
url="" dest="" prev=""
printf '%s\n' "$*" >> "$STUB_DIR/curl-args"
for arg in "$@"; do
	[[ $prev == -o || $prev == --output ]] && dest=$arg
	case $arg in
		*://*) url=$arg ;;
	esac
	prev=$arg
done
printf '%s\n' "$url" >> "$STUB_DIR/curl-calls"
case $url in
	*/manifests/linux_amd64.json)
		[[ -e $STUB_DIR/fail-manifest ]] && exit 22
		cp "$STUB_DIR/manifest.json" "$dest" ;;
		*/manifests/linux_arm64.json) cp "$STUB_DIR/manifest-arm64.json" "$dest" ;;
	*/cli_linux_x64.tar.gz)
		[[ -e $STUB_DIR/fail-google-asset ]] && exit 22
		cp "$STUB_DIR/cli_linux_x64.tar.gz" "$dest" ;;
		*/cli_linux_arm64.tar.gz) cp "$STUB_DIR/cli_linux_arm64.tar.gz" "$dest" ;;
	*/releases/tags/1.5.13)
		[[ -e $STUB_DIR/fail-github-api ]] && exit 22
		cp "$STUB_DIR/github-release.json" "$dest" ;;
		*/releases/download/1.5.13/agy_cli_linux_x64.tar.gz)
		[[ -e $STUB_DIR/fail-github-asset ]] && exit 22
			cp "$STUB_DIR/agy_cli_linux_x64.tar.gz" "$dest" ;;
		*/releases/download/1.5.13/agy_cli_linux_arm64.tar.gz)
			cp "$STUB_DIR/agy_cli_linux_arm64.tar.gz" "$dest" ;;
	*) exit 22 ;;
esac
EOF
	cat > "$T/bin/sudo" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$STUB_DIR/sudo-calls"
exit 0
EOF
	cat > "$T/bin/agy" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF
	chmod +x "$T/bin/curl" "$T/bin/sudo" "$T/bin/agy"

	cat > "$T/payload/antigravity" <<'EOF'
#!/usr/bin/env bash
printf 'Antigravity CLI 1.5.13\n'
EOF
	chmod +x "$T/payload/antigravity"
	tar -czf "$T/stubs/cli_linux_x64.tar.gz" -C "$T/payload" antigravity
	cp "$T/stubs/cli_linux_x64.tar.gz" "$T/stubs/cli_linux_arm64.tar.gz"
	cp "$T/stubs/cli_linux_x64.tar.gz" "$T/stubs/agy_cli_linux_x64.tar.gz"
	cp "$T/stubs/cli_linux_x64.tar.gz" "$T/stubs/agy_cli_linux_arm64.tar.gz"
	sha512="$(sha512sum "$T/stubs/cli_linux_x64.tar.gz" | cut -d' ' -f1)"
	printf '{"version":"1.5.13","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/1.5.13/linux-x64/cli_linux_x64.tar.gz","sha512":"%s"}\n' \
		"$sha512" > "$T/stubs/manifest.json"
	printf '{"version":"1.5.13","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/1.5.13/linux-arm/cli_linux_arm64.tar.gz","sha512":"%s"}\n' \
		"$sha512" > "$T/stubs/manifest-arm64.json"
	sha256="$(sha256sum "$T/stubs/agy_cli_linux_x64.tar.gz" | cut -d' ' -f1)"
	printf '{"tag_name":"1.5.13","assets":[{"name":"agy_cli_linux_x64.tar.gz","digest":"sha256:%s","browser_download_url":"https://github.com/google-antigravity/antigravity-cli/releases/download/1.5.13/agy_cli_linux_x64.tar.gz"},{"name":"agy_cli_linux_arm64.tar.gz","digest":"sha256:%s","browser_download_url":"https://github.com/google-antigravity/antigravity-cli/releases/download/1.5.13/agy_cli_linux_arm64.tar.gz"}]}\n' \
		"$sha256" "$sha256" > "$T/stubs/github-release.json"
}

teardown() {
	rm -rf "$T"
}

call() {
	local path_prefix=$1 home=$2
	if OUT="$(env PATH="${path_prefix}$T/bin:/usr/bin:/bin" HOME="$home" \
		TMPDIR="$T/tmp" STUB_DIR="$STUB_DIR" \
		bash "$SRC" install 2>"$T/stderr")"; then
		RC=0
	else
		RC=$?
	fi
	ERR="$(cat "$T/stderr")"
}

fresh_x64() {
	call "" "$T/home"
}

tampered_publisher() {
	cp "$T/stubs/cli_linux_x64.tar.gz" "$T/stubs/cli_linux_x64.good"
	printf 'tampered archive\n' > "$T/stubs/cli_linux_x64.tar.gz"
	rm -f "$T/stubs/sudo-calls"
	call "" "$T/tampered-home"
	mv "$T/stubs/cli_linux_x64.good" "$T/stubs/cli_linux_x64.tar.gz"
}

interrupted_publisher() {
	touch "$T/stubs/fail-google-asset"
	rm -f "$T/stubs/curl-calls" "$T/stubs/sudo-calls"
	call "" "$T/failed-download-home"
	rm -f "$T/stubs/fail-google-asset"
}

malformed_sha512() {
	cp "$T/stubs/manifest.json" "$T/stubs/manifest-good.json"
	printf '{"version":"1.5.13","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/1.5.13/linux-x64/cli_linux_x64.tar.gz","sha512":"bad"}\n' \
		> "$T/stubs/manifest.json"
	rm -f "$T/stubs/curl-calls"
	call "" "$T/bad-sha512-home"
	mv "$T/stubs/manifest-good.json" "$T/stubs/manifest.json"
}

arm64_publisher() {
	mkdir -p "$T/arm-bin"
	cat > "$T/arm-bin/uname" <<'EOF'
#!/usr/bin/env bash
if [[ $1 == -m ]]; then
	printf 'aarch64\n'
else
	exec /usr/bin/uname "$@"
fi
EOF
	chmod +x "$T/arm-bin/uname"
	rm -f "$T/stubs/curl-calls"
	call "$T/arm-bin:" "$T/arm-home"
}

network_free_skip() {
	mkdir -p "$T/skip-bin"
	cat > "$T/skip-bin/agy" <<'EOF'
#!/usr/bin/env bash
printf 'Antigravity CLI 1.5.13\n'
EOF
	chmod +x "$T/skip-bin/agy"
	rm -f "$T/stubs/curl-calls" "$T/stubs/sudo-calls"
	call "$T/skip-bin:" "$T/skip-home"
}

github_fallback_x64() {
	cp "$T/stubs/manifest.json" "$T/stubs/manifest-with-sha512.json"
	printf '{"version":"1.5.13","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/1.5.13/linux-x64/cli_linux_x64.tar.gz"}\n' \
		> "$T/stubs/manifest.json"
	rm -f "$T/stubs/curl-calls" "$T/stubs/sudo-calls"
	call "" "$T/github-fallback-home"
	mv "$T/stubs/manifest-with-sha512.json" "$T/stubs/manifest.json"
}

github_fallback_arm64() {
	cp "$T/stubs/manifest-arm64.json" "$T/stubs/manifest-arm64-with-sha512.json"
	printf '{"version":"1.5.13","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/1.5.13/linux-arm/cli_linux_arm64.tar.gz"}\n' \
		> "$T/stubs/manifest-arm64.json"
	rm -f "$T/stubs/curl-calls"
	call "$T/arm-bin:" "$T/github-arm64-home"
	mv "$T/stubs/manifest-arm64-with-sha512.json" "$T/stubs/manifest-arm64.json"
}

missing_github_digest() {
	cp "$T/stubs/manifest.json" "$T/stubs/manifest-with-sha512.json"
	cp "$T/stubs/github-release.json" "$T/stubs/github-release-with-digest.json"
	printf '{"version":"1.5.13","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/1.5.13/linux-x64/cli_linux_x64.tar.gz"}\n' \
		> "$T/stubs/manifest.json"
	printf '{"tag_name":"1.5.13","assets":[{"name":"agy_cli_linux_x64.tar.gz","digest":null,"browser_download_url":"https://github.com/google-antigravity/antigravity-cli/releases/download/1.5.13/agy_cli_linux_x64.tar.gz"}]}\n' \
		> "$T/stubs/github-release.json"
	rm -f "$T/stubs/curl-calls" "$T/stubs/sudo-calls"
	call "" "$T/no-digest-home"
	mv "$T/stubs/manifest-with-sha512.json" "$T/stubs/manifest.json"
	mv "$T/stubs/github-release-with-digest.json" "$T/stubs/github-release.json"
}

manifest_transport_failure() {
	touch "$T/stubs/fail-manifest"
	rm -f "$T/stubs/curl-calls"
	call "" "$T/manifest-network-home"
	rm -f "$T/stubs/fail-manifest"
}

malformed_manifest() {
	printf 'not-json\n' > "$T/stubs/manifest.json"
	rm -f "$T/stubs/curl-calls"
	call "" "$T/malformed-manifest-home"
	cp "$T/stubs/manifest-arm64.json" "$T/stubs/manifest.json"
}

tampered_fallback() {
	printf '{"version":"1.5.13","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/1.5.13/linux-x64/cli_linux_x64.tar.gz"}\n' \
		> "$T/stubs/manifest.json"
	cp "$T/stubs/agy_cli_linux_x64.tar.gz" "$T/stubs/agy_cli_linux_x64.good"
	printf 'tampered fallback archive\n' > "$T/stubs/agy_cli_linux_x64.tar.gz"
	rm -f "$T/stubs/curl-calls"
	call "" "$T/tampered-fallback-home"
	mv "$T/stubs/agy_cli_linux_x64.good" "$T/stubs/agy_cli_linux_x64.tar.gz"
	cp "$T/stubs/manifest-arm64.json" "$T/stubs/manifest.json"
}

unsupported_arch() {
	mkdir -p "$T/unsupported-bin"
	cat > "$T/unsupported-bin/uname" <<'EOF'
#!/usr/bin/env bash
if [[ $1 == -m ]]; then
	printf 'riscv64\n'
else
	exec /usr/bin/uname "$@"
fi
EOF
	chmod +x "$T/unsupported-bin/uname"
	rm -f "$T/stubs/curl-calls"
	call "$T/unsupported-bin:" "$T/unsupported-home"
}

@test 'a publisher-verified x64 artifact is installed as agy' {
	fresh_x64
	[[ $RC -eq 0 && -x "$T/home/.local/bin/agy" &&
		"$("$T/home/.local/bin/agy" --version)" == "Antigravity CLI 1.5.13" &&
		$OUT == *"installed: antigravity-cli Antigravity CLI 1.5.13"* ]] ||
		diagnose "publisher-verified x64 install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'the Google manifest and artifact are the only downloads' {
	fresh_x64
	[[ "$(wc -l < "$T/stubs/curl-calls")" -eq 2 ]] &&
		! grep -q 'install.sh' "$T/stubs/curl-calls" &&
		! grep -q 'api.github.com' "$T/stubs/curl-calls" &&
		[[ $(grep -cF -- '--retry 3 --retry-all-errors' "$T/stubs/curl-args") -eq 2 ]] ||
		diagnose "download source order (calls=[$(cat "$T/stubs/curl-calls")])"
}

@test 'an existing public agy symlink is preserved' {
	fresh_x64
	grep -qF "$T/home/.local/bin/agy /usr/local/bin/agy" "$T/stubs/sudo-calls" ||
		diagnose "public agy symlink invocation (calls=[$(cat "$T/stubs/sudo-calls" 2>/dev/null)])"
}

@test 'a tampered publisher artifact is rejected before installation' {
	tampered_publisher
	[[ $RC -ne 0 && $ERR == *"sha512 mismatch"* &&
		! -e "$T/tampered-home/.local/bin/agy" && ! -e "$T/stubs/sudo-calls" ]] ||
		diagnose "tampered publisher artifact (rc=$RC err=[$ERR])"
}

@test 'an interrupted publisher artifact download installs nothing' {
	interrupted_publisher
	[[ $RC -ne 0 && $ERR == *"cannot download cli_linux_x64.tar.gz"* &&
		! -e "$T/failed-download-home/.local/bin/agy" && ! -e "$T/stubs/sudo-calls" ]] ||
		diagnose "interrupted publisher artifact download (rc=$RC err=[$ERR])"
}

@test 'a malformed publisher digest does not trigger the GitHub fallback' {
	malformed_sha512
	[[ $RC -ne 0 && $ERR == *"malformed publisher manifest"* &&
		! -e "$T/bad-sha512-home/.local/bin/agy" &&
		$(wc -l < "$T/stubs/curl-calls") -eq 1 ]] &&
		! grep -q 'api.github.com' "$T/stubs/curl-calls" ||
		diagnose "malformed publisher digest (rc=$RC err=[$ERR])"
}

@test 'ARM64 selects the matching publisher manifest and artifact' {
	arm64_publisher
	[[ $RC -eq 0 && -x "$T/arm-home/.local/bin/agy" &&
		$(cat "$T/stubs/curl-calls") == *linux_arm64.json* ]] ||
		diagnose "ARM64 publisher install (rc=$RC out=[$OUT] err=[$ERR])"
}

@test 'an installed CLI skips the network and keeps the public symlink' {
	network_free_skip
	[[ $RC -eq 0 && $OUT == *"skip: antigravity already installed"* &&
		! -e "$T/stubs/curl-calls" && -e "$T/stubs/sudo-calls" ]] ||
		diagnose "network-free skip guard (rc=$RC out=[$OUT] err=[$ERR])"
}

@test "GitHub's digest is used only when the publisher publishes none" {
	github_fallback_x64
	[[ $RC -eq 0 && -x "$T/github-fallback-home/.local/bin/agy" &&
		$OUT == *"installed: antigravity-cli Antigravity CLI 1.5.13"* &&
		$(wc -l < "$T/stubs/curl-calls") -eq 3 ]] &&
		grep -q 'api.github.com/repos/google-antigravity/antigravity-cli/releases/tags/1.5.13' "$T/stubs/curl-calls" &&
		grep -q 'releases/download/1.5.13/agy_cli_linux_x64.tar.gz' "$T/stubs/curl-calls" &&
		! grep -q 'storage.googleapis.com' "$T/stubs/curl-calls" ||
		diagnose "GitHub digest fallback (rc=$RC out=[$OUT] err=[$ERR] calls=[$(cat "$T/stubs/curl-calls" 2>/dev/null)])"
}

@test 'the GitHub fallback selects the matching ARM64 asset' {
	arm64_publisher
	github_fallback_arm64
	[[ $RC -eq 0 && -x "$T/github-arm64-home/.local/bin/agy" &&
		$OUT == *"installed: antigravity-cli Antigravity CLI 1.5.13"* ]] &&
		grep -q 'releases/download/1.5.13/agy_cli_linux_arm64.tar.gz' "$T/stubs/curl-calls" ||
		diagnose "GitHub ARM64 fallback (rc=$RC out=[$OUT] err=[$ERR] calls=[$(cat "$T/stubs/curl-calls" 2>/dev/null)])"
}

@test 'missing integrity material fails closed without downloading an artifact' {
	missing_github_digest
	[[ $RC -ne 0 && $ERR == *"no published GitHub sha256"* &&
		! -e "$T/no-digest-home/.local/bin/agy" &&
		$(wc -l < "$T/stubs/curl-calls") -eq 2 ]] &&
		! grep -q 'releases/download' "$T/stubs/curl-calls" ||
		diagnose "missing integrity material (rc=$RC err=[$ERR] calls=[$(cat "$T/stubs/curl-calls" 2>/dev/null)])"
}

@test 'a publisher manifest transport failure stays fail-closed' {
	manifest_transport_failure
	[[ $RC -ne 0 && $ERR == *"cannot download publisher manifest"* &&
		! -e "$T/manifest-network-home/.local/bin/agy" &&
		$(wc -l < "$T/stubs/curl-calls") -eq 1 ]] &&
		! grep -q 'api.github.com' "$T/stubs/curl-calls" ||
		diagnose "publisher manifest transport failure (rc=$RC err=[$ERR])"
}

@test 'a malformed publisher manifest stays fail-closed' {
	malformed_manifest
	[[ $RC -ne 0 && $ERR == *"malformed publisher manifest"* &&
		! -e "$T/malformed-manifest-home/.local/bin/agy" &&
		$(wc -l < "$T/stubs/curl-calls") -eq 1 ]] &&
		! grep -q 'api.github.com' "$T/stubs/curl-calls" ||
		diagnose "malformed publisher manifest (rc=$RC err=[$ERR])"
}

@test 'a tampered GitHub fallback artifact is rejected' {
	tampered_fallback
	[[ $RC -ne 0 && $ERR == *"sha256 mismatch"* &&
		! -e "$T/tampered-fallback-home/.local/bin/agy" ]] ||
		diagnose "tampered GitHub fallback artifact (rc=$RC err=[$ERR])"
}

@test 'an unsupported architecture fails before network access' {
	unsupported_arch
	[[ $RC -ne 0 && $ERR == *"unsupported architecture: riscv64"* &&
		! -e "$T/stubs/curl-calls" && ! -e "$T/unsupported-home/.local/bin/agy" ]] ||
		diagnose "unsupported architecture (rc=$RC err=[$ERR])"
}
