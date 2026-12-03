#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

fonts_dependencies() {
	sudo apt install -y unzip fontconfig
}

install_fonts() {
	local installed_ver
	if installed_ver="$(fonts_version 2>/dev/null)"; then
		printf 'skip: fonts already installed (%s)\n' "$installed_ver"
		return 0
	fi
	fonts_dependencies || {
		printf 'error: fonts: dependency installation failed\n' >&2
		return 1
	}
	sudo apt install -y fonts-firacode || {
		printf 'error: fonts: dependency installation failed\n' >&2
		return 1
	}

	local dir="$HOME/.local/share/fonts"
	mkdir -p "$dir/Iosevka" "$dir/MesloLGS_NF" || {
		printf 'error: fonts: cannot create font directories\n' >&2
		return 1
	}

	local ver="34.8.1"
	for variant in "" "Term"; do
		local archive="$dir/Iosevka/PkgTTF-Iosevka${variant}-${ver}.zip"
		download_with_retry "$archive" \
			"https://github.com/be5invis/Iosevka/releases/download/v${ver}/PkgTTF-Iosevka${variant}-${ver}.zip" || {
			printf 'error: fonts: cannot download Iosevka%s\n' "$variant" >&2
			return 1
		}
		if ! unzip -oq "$archive" -d "$dir/Iosevka"; then
			rm -f -- "$archive" || {
				printf 'error: fonts: cannot remove failed archive %s\n' "$archive" >&2
			}
			printf 'error: fonts: cannot extract Iosevka%s\n' "$variant" >&2
			return 1
		fi
		rm -f -- "$archive" || {
			printf 'error: fonts: cannot remove %s\n' "$archive" >&2
			return 1
		}
	done

	for style in Regular Bold Italic "Bold Italic"; do
		download_with_retry "$dir/MesloLGS_NF/MesloLGS NF ${style}.ttf" \
			"https://github.com/romkatv/powerlevel10k-media/raw/master/MesloLGS%20NF%20${style// /%20}.ttf" || {
			printf 'error: fonts: cannot download MesloLGS NF %s\n' "$style" >&2
			return 1
		}
	done

	fc-cache -f || {
		printf 'error: fonts: cannot rebuild font cache\n' >&2
		return 1
	}
}

fonts_version() {
	fc-list 2>/dev/null | grep -qi "firacode" &&
		fc-list 2>/dev/null | grep -qi "iosevka" &&
		fc-list 2>/dev/null | grep -qi "meslo" &&
		echo present
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
