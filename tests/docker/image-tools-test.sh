#!/usr/bin/env bash
# image-tools-test.sh — exercise the container-only install helpers as functions.
# Stubs download, digest and extraction; never touches the host toolchain.
set -u

root="$(cd "$(dirname "$0")/../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
calls="$tmp/calls"
mkdir -p "$calls" "$tmp/bin" "$tmp/install"

fail() { printf 'FAIL: %s\n' "$1" >&2; exit 1; }

cat > "$tmp/bin/curl" <<'EOF'
#!/bin/bash
out=
url=
while [[ $# -gt 0 ]]; do
	case "$1" in
	-o) out=$2; shift 2 ;;
	-*) shift ;;
	*) url=$1; shift ;;
	esac
done
printf '%s\n' "$url" >> "$CALLS_DIR/curl"
printf 'archive bytes\n' > "$out"
EOF

cat > "$tmp/bin/sha256sum" <<'EOF'
#!/bin/bash
cat > "$CALLS_DIR/sha256sum"
EOF

cat > "$tmp/bin/tar" <<'EOF'
#!/bin/bash
printf '%s\n' "$*" >> "$CALLS_DIR/tar"
dir=
while [[ $# -gt 0 ]]; do
	case "$1" in
	-C) dir=$2; shift 2 ;;
	-xzf) shift ;;
	*) shift ;;
	esac
done
mkdir -p "$dir/go/bin"
printf '#!/bin/bash\necho "go version go1.27.4 linux/amd64"\n' > "$dir/go/bin/go"
printf '#!/bin/bash\necho "chezmoi version 2.74.2"\n' > "$dir/chezmoi"
chmod +x "$dir/go/bin/go" "$dir/chezmoi"
EOF

chmod +x "$tmp/bin/curl" "$tmp/bin/sha256sum" "$tmp/bin/tar"
export PATH="$tmp/bin:$PATH" CALLS_DIR="$calls" TMPDIR="$tmp"

printf 'module example.com/test\n\ngo 1.27.0\n\ntoolchain go1.27.4\n' > "$tmp/go.mod"

# Shared functions are callable on their own.
# shellcheck source=install-tool.sh
. "$root/tests/docker/install-tool.sh"
fetch_verified_tarball 'https://example.com/tool.tar.gz' shared-digest "$tmp/shared.tar.gz" \
	|| fail 'fetch_verified_tarball exited nonzero'
grep -Fxq 'https://example.com/tool.tar.gz' "$calls/curl" || fail 'fetch URL'
grep -Fq 'shared-digest' "$calls/sha256sum" || fail 'fetch digest'
extract_member "$tmp/shared.tar.gz" "$tmp/install" go || fail 'extract_member exited nonzero'
grep -Fq "$tmp/install go" "$calls/tar" || fail 'extract member'

# Each helper defines a named, sourceable function instead of running at source.
# shellcheck source=install-go.sh
. "$root/tests/docker/install-go.sh"
GO_MOD="$tmp/go.mod" GO_INSTALL_DIR="$tmp/install" GO_SHA256=go-digest \
	install_go || fail 'install_go exited nonzero'
grep -Fxq 'https://go.dev/dl/go1.27.4.linux-amd64.tar.gz' "$calls/curl" || fail 'go download URL'
grep -Fq 'go-digest' "$calls/sha256sum" || fail 'go digest check'

# shellcheck source=install-chezmoi.sh
. "$root/tests/docker/install-chezmoi.sh"
CHEZMOI_INSTALL_DIR="$tmp/install" CHEZMOI_VERSION=2.74.2 CHEZMOI_SHA256=chezmoi-digest \
	install_chezmoi || fail 'install_chezmoi exited nonzero'
grep -Fxq 'https://github.com/twpayne/chezmoi/releases/download/v2.74.2/chezmoi_2.74.2_linux_amd64.tar.gz' "$calls/curl" || fail 'chezmoi download URL'
grep -Fq 'chezmoi-digest' "$calls/sha256sum" || fail 'chezmoi digest check'

# Executing the helper directly still installs; a missing pin fails closed.
printf 'module example.com/test\n\ngo 1.27.0\n' > "$tmp/no-pin.mod"
if GO_MOD="$tmp/no-pin.mod" GO_SHA256=go-digest bash "$root/tests/docker/install-go.sh" >/dev/null 2>&1; then
	fail 'missing pin should fail closed'
fi

printf 'all container install checks passed\n'
