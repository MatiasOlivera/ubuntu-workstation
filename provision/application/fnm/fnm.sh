#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_fnm() {
    local installed_ver
    if installed_ver="$(fnm_version 2>/dev/null)"; then
        printf 'skip: fnm already installed (%s)\n' "$installed_ver"
        return 0
    fi

    local arch asset
    arch="$(uname -m)"
    case $arch in
        x86_64 | amd64) asset=fnm-linux.zip ;;
        aarch* | arm64 | armv8*) asset=fnm-arm64.zip ;;
        arm | armv7*) asset=fnm-arm32.zip ;;
        *) printf 'error: fnm: unsupported architecture: %s\n' "$arch" >&2; return 1 ;;
    esac

    fnm_install_verified "$asset"
}

# Reads one release response and returns its tag, exact asset URL, and digest.
# The digest is GitHub's release-asset digest fallback: current fnm releases do
# not publish a separate checksum or signature covering the binary asset.
fnm_release_asset_info() {
    python3 "$(dirname "${BASH_SOURCE[0]}")/fnm_metadata.py" "$1" "$2"
}

# Subshell keeps cleanup local and leaves provision/post-install.sh's traps alone.
fnm_install_verified() (
    local asset=$1 tag download_url expected_digest raw_info tmp artifact entry
    local install_dir installed_ver
    local api_url=https://api.github.com/repos/Schniz/fnm/releases/latest

    local tool
    for tool in curl python3 unzip mktemp mkdir chmod rm; do
        if ! command -v "$tool" >/dev/null 2>&1; then
            printf 'error: fnm: %s is required\n' "$tool" >&2
            return 1
        fi
    done

    tmp="$(mktemp -d "${TMPDIR:-/tmp}/fnm.XXXXXXXX")" || {
        printf 'error: fnm: cannot create temporary directory\n' >&2
        return 1
    }
    trap 'rm -rf -- "$tmp"' EXIT

    if ! download_with_retry "$tmp/release.json" "$api_url"; then
        printf 'error: fnm: cannot fetch release metadata\n' >&2
        return 1
    fi
    if ! raw_info="$(fnm_release_asset_info "$tmp/release.json" "$asset")"; then
        return 1
    fi
    IFS=$'\t' read -r tag download_url expected_digest <<< "$raw_info"

    artifact="$tmp/$asset"
    if ! download_with_retry "$artifact" "$download_url"; then
        printf 'error: fnm: cannot download %s\n' "$asset" >&2
        return 1
    fi
    if ! verify_artifact_digest sha256 "$expected_digest" "$artifact"; then
        printf 'error: fnm: checksum mismatch for %s (%s)\n' "$asset" "$tag" >&2
        return 1
    fi
    if ! unzip -tqq "$artifact" >/dev/null 2>&1; then
        printf 'error: fnm: invalid ZIP archive: %s\n' "$asset" >&2
        return 1
    fi

    entry="${asset%.zip}/fnm"
    if ! unzip -p "$artifact" "$entry" > "$tmp/fnm" 2>/dev/null; then
        if ! unzip -p "$artifact" fnm > "$tmp/fnm" 2>/dev/null; then
            printf 'error: fnm: archive has no fnm executable\n' >&2
            return 1
        fi
    fi
    if [[ ! -s $tmp/fnm ]]; then
        printf 'error: fnm: archive has no fnm executable\n' >&2
        return 1
    fi
    chmod +x "$tmp/fnm" || {
        printf 'error: fnm: cannot prepare extracted binary\n' >&2
        return 1
    }
    if ! installed_ver="$("$tmp/fnm" --version 2>/dev/null)"; then
        printf 'error: fnm: extracted binary failed to run\n' >&2
        return 1
    fi
    installed_ver="${installed_ver%%$'\n'*}"
    if [[ -z $installed_ver ]]; then
        printf 'error: fnm: extracted binary returned no version\n' >&2
        return 1
    fi

    install_dir="$HOME/.local/share/fnm"
    if ! mkdir -p "$install_dir"; then
        printf 'error: fnm: cannot create install directory\n' >&2
        return 1
    fi
    if ! publish_verified_binary "$tmp/fnm" "$install_dir/fnm" --version; then
        printf 'error: fnm: cannot install verified binary\n' >&2
        return 1
    fi
    printf 'installed: fnm %s (verified with GitHub SHA-256)\n' "$installed_ver"
)

fnm_version() {
    export PATH="$HOME/.local/share/fnm:$PATH"
    fnm --version 2>/dev/null | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
