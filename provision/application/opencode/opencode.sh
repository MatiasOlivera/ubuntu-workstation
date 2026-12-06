#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../shared/dispatcher.sh"

install_opencode() {
    local installed_ver
    if installed_ver="$(opencode_version 2>/dev/null)"; then
        printf 'skip: opencode already installed (%s)\n' "$installed_ver"
        return 0
    fi

    local tmp rc
    tmp="$(mktemp -d)" || {
        printf 'error: opencode: cannot create temporary directory\n' >&2
        return 1
    }
    (opencode_install_verified "$tmp")
    rc=$?
    rm -rf -- "$tmp"
    return "$rc"
}

opencode_install_verified() {
    local tmp=$1 arch asset formula_url metadata artifact_url digest
    local install_dir installed_ver metadata_script
    formula_url="https://raw.githubusercontent.com/anomalyco/homebrew-tap/master/opencode-v2.rb"

    case "$(uname -s)" in
        Linux*) ;;
        *)
            printf 'error: opencode: unsupported OS: %s\n' "$(uname -s)" >&2
            return 1
            ;;
    esac
    case "$(uname -m)" in
        x86_64 | amd64) arch=x64-baseline ;;
        aarch64 | arm64) arch=arm64 ;;
        *)
            printf 'error: opencode: unsupported architecture: %s\n' "$(uname -m)" >&2
            return 1
            ;;
    esac

    command -v curl >/dev/null 2>&1 || {
        printf 'error: opencode: curl required\n' >&2
        return 1
    }
    command -v python3 >/dev/null 2>&1 || {
        printf 'error: opencode: python3 required\n' >&2
        return 1
    }
    command -v tar >/dev/null 2>&1 || {
        printf 'error: opencode: tar required\n' >&2
        return 1
    }

    download_with_retry "$tmp/opencode-v2.rb" "$formula_url" || {
        printf 'error: opencode: cannot download V2 formula\n' >&2
        return 1
    }

    metadata_script="$(dirname "${BASH_SOURCE[0]}")/opencode_metadata.py"
    if ! metadata="$(python3 "$metadata_script" "$tmp/opencode-v2.rb" "opencode-linux-$arch.tar.gz")"; then
        printf 'error: opencode: malformed V2 formula or missing checksum for %s\n' \
            "opencode-linux-$arch.tar.gz" >&2
        return 1
    fi
    IFS=$'\t' read -r artifact_url digest <<< "$metadata"
    asset="${artifact_url##*/}"

    download_with_retry "$tmp/$asset" "$artifact_url" || {
        printf 'error: opencode: cannot download %s\n' "$asset" >&2
        return 1
    }
    verify_artifact_digest sha256 "$digest" "$tmp/$asset" || {
        printf 'error: opencode: checksum mismatch for %s\n' "$asset" >&2
        return 1
    }

    tar -xzf "$tmp/$asset" -C "$tmp" opencode 2>/dev/null || {
        printf 'error: opencode: cannot extract opencode from %s\n' "$asset" >&2
        return 1
    }
    [[ -f $tmp/opencode ]] || {
        printf 'error: opencode: %s has no opencode binary\n' "$asset" >&2
        return 1
    }

    install_dir="$HOME/.opencode/bin"
    mkdir -p "$install_dir" || {
        printf 'error: opencode: cannot create %s\n' "$install_dir" >&2
        return 1
    }
    chmod +x "$tmp/opencode" || {
        printf 'error: opencode: cannot prepare extracted binary\n' >&2
        return 1
    }
    if ! installed_ver="$("$tmp/opencode" --version 2>&1 | head -n 1 | grep .)"; then
        printf 'error: opencode: staged binary failed to run\n' >&2
        return 1
    fi
    if ! publish_verified_binary "$tmp/opencode" "$install_dir/opencode" --version; then
        printf 'error: opencode: cannot install binary in %s\n' "$install_dir" >&2
        return 1
    fi
    printf 'installed: opencode %s to %s/opencode\n' "$installed_ver" "$install_dir"
}

opencode_version() {
    ( PATH="$HOME/.opencode/bin:$PATH"; opencode --version 2>/dev/null | head -n 1 | grep . )
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
