#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

# Pinned EGO release: v17 (version_tag 76198) covers Shell 46-51.
# UUID keeps the upstream name; repo-side identifiers use deja-vu.
DEJA_VU_UUID="deja-window@mcast.gnomext.com"
DEJA_VU_VERSION="17"
DEJA_VU_URL="https://extensions.gnome.org/download-extension/${DEJA_VU_UUID}.shell-extension.zip?version_tag=76198"

deja_vu_download() {
	download_with_retry "$1" "$DEJA_VU_URL"
}

deja_vu_extract() {
	unzip -oq "$1" -d "$2"
}

deja_vu_publish() {
	# -T keeps this a rename (never move-into-directory); numbered backups
	# never collide with a stale backup, and are swept after success.
	mkdir -p "$(dirname "$2")" || return 1
	mv -T --backup=numbered "$1" "$2" || return 1
	# Sweep old numbered backups, best-effort: leftovers are benign since
	# the next publish takes the next free number.
	local b
	for b in "$2".~*~; do
		[ -e "$b" ] && rm -rf "$b"
	done
	return 0
}

deja_vu_compile_schemas() {
	command -v glib-compile-schemas >/dev/null 2>&1 || return 1
	glib-compile-schemas "$1/schemas"
}

install_deja_vu() {
	local installed_ver
	if installed_ver="$(deja_vu_version 2>/dev/null)" && [[ $installed_ver == "$DEJA_VU_VERSION" ]]; then
		printf 'skip: deja-vu already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo apt-get install -y unzip libglib2.0-bin || return 1
	local extension_root work zip stage dir
	extension_root="$HOME/.local/share/gnome-shell/extensions"
	mkdir -p "$extension_root" || return 1
	work="$(mktemp -d "$extension_root/.deja-vu.XXXXXX")" || return 1
	trap 'rm -rf "$work"' RETURN
	zip="$work/deja-vu.zip"
	stage="$work/stage"
	mkdir -p "$stage" || return 1
	deja_vu_download "$zip" || return 1
	deja_vu_extract "$zip" "$stage" || return 1
	deja_vu_compile_schemas "$stage" || return 1
	dir="$extension_root/$DEJA_VU_UUID"
	deja_vu_publish "$stage" "$dir"
}

config_deja_vu() {
	# Cheap state: enable on every run. No-op without gnome-extensions
	# (server VMs); the next graphical login picks it up. Failures
	# propagate when the tool exists so a disabled extension is visible.
	command -v gnome-extensions >/dev/null 2>&1 || return 0
	gnome-extensions enable "$DEJA_VU_UUID"
}

deja_vu_config_guard() {
	command -v gsettings >/dev/null 2>&1 || {
		printf 'NOT VERIFIABLE\n'
		return 0
	}
	# `gnome-extensions enable` writes this key; `list --enabled` needs a shell.
	if gsettings get org.gnome.shell enabled-extensions 2>/dev/null | grep -qF "$DEJA_VU_UUID"; then
		printf 'PRESENT\n'
	else
		printf 'MISSING\n'
	fi
}

deja_vu_version() {
	grep -o '"version": [0-9]*' "$HOME/.local/share/gnome-shell/extensions/$DEJA_VU_UUID/metadata.json" 2>/dev/null | head -n 1 | grep -o '[0-9]*'
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
