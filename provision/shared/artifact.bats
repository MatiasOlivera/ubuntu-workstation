#!/usr/bin/env bats

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"

setup() {
	T="$(mktemp -d)"
	digest_a="$(printf 'a%.0s' {1..64})"
	digest_b="$(printf 'b%.0s' {1..64})"
	source "$ROOT/provision/shared/dispatcher.sh"
}

teardown() {
	rm -rf "$T"
}

@test 'checksums lookup selects the digest for the requested asset' {
	printf '%s\n' "$digest_a  other.bin" "$digest_b  tool.tar.gz" >"$T/SHA256SUMS"
	run checksums_file_digest "$T/SHA256SUMS" tool.tar.gz
	[[ $status -eq 0 && $output == "$digest_b" ]] || {
		printf 'FAIL: digest lookup (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}

@test 'checksums lookup rejects a missing asset' {
	printf '%s\n' "$digest_a  other.bin" >"$T/SHA256SUMS"
	run checksums_file_digest "$T/SHA256SUMS" tool.tar.gz
	[[ $status -ne 0 ]] || {
		printf 'FAIL: missing asset accepted\n' >&2
		return 1
	}
}

@test 'checksums lookup rejects duplicate entries for an asset' {
	printf '%s\n' "$digest_a  tool.tar.gz" "$digest_b  tool.tar.gz" >"$T/SHA256SUMS"
	run checksums_file_digest "$T/SHA256SUMS" tool.tar.gz
	[[ $status -ne 0 ]] || {
		printf 'FAIL: duplicate digest accepted\n' >&2
		return 1
	}
}

@test 'checksums lookup rejects a malformed digest' {
	printf '%s\n' 'abcd  tool.tar.gz' >"$T/SHA256SUMS"
	run checksums_file_digest "$T/SHA256SUMS" tool.tar.gz
	[[ $status -ne 0 ]] || {
		printf 'FAIL: malformed digest accepted\n' >&2
		return 1
	}
}

@test 'integrity verification accepts a matching digest' {
	printf 'payload' >"$T/artifact"
	run verify_artifact_digest sha256 "$(sha256sum "$T/artifact" | cut -d' ' -f1)" "$T/artifact"
	[[ $status -eq 0 ]] || {
		printf 'FAIL: matching digest rejected (output=%s)\n' "$output" >&2
		return 1
	}
}

@test 'integrity verification rejects a mismatched digest' {
	printf 'payload' >"$T/artifact"
	run verify_artifact_digest sha256 "$digest_a" "$T/artifact"
	[[ $status -ne 0 ]] || {
		printf 'FAIL: mismatched digest accepted\n' >&2
		return 1
	}
}

@test 'integrity verification supports sha512 digests' {
	printf 'payload' >"$T/artifact"
	local digest
	digest="$(sha512sum "$T/artifact" | cut -d' ' -f1)"
	run verify_artifact_digest sha512 "$digest" "$T/artifact"
	[[ $status -eq 0 ]] || {
		printf 'FAIL: sha512 digest rejected (output=%s)\n' "$output" >&2
		return 1
	}
}

@test 'publish stages, smoke-checks and replaces a binary atomically' {
	cat >"$T/tool" <<'EOF'
#!/usr/bin/env bash
[[ ${1:-} == --version ]] || exit 1
printf 'tool 1.2.3\n'
EOF
	chmod +x "$T/tool"
	mkdir -p "$T/bin"
	printf 'old' >"$T/bin/tool"
	run publish_verified_binary "$T/tool" "$T/bin/tool" --version
	[[ $status -eq 0 && -x $T/bin/tool && $(<"$T/bin/tool") == *tool* ]] &&
		[[ -z $(find "$T/bin" -name '.verified.*' -print -quit) ]] || {
		printf 'FAIL: atomic publish (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}

@test 'publish leaves the destination untouched when the smoke check fails' {
	cat >"$T/tool" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF
	chmod +x "$T/tool"
	mkdir -p "$T/bin"
	printf 'old' >"$T/bin/tool"
	run publish_verified_binary "$T/tool" "$T/bin/tool" --version
	[[ $status -ne 0 && $(<"$T/bin/tool") == old ]] &&
		[[ -z $(find "$T/bin" -name '.verified.*' -print -quit) ]] || {
		printf 'FAIL: failed smoke check (status=%s output=%s)\n' "$status" "$output" >&2
		return 1
	}
}
