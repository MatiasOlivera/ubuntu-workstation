#!/usr/bin/env bash

source "$(dirname "${BASH_SOURCE[0]}")/../../helpers/dispatcher.sh"

install_obs_plugins() {
	local installed_ver
	if installed_ver="$(obs_plugins_version 2>/dev/null)"; then
		printf 'skip: obs plugins already installed (%s)\n' "$installed_ver"
		return 0
	fi
	sudo flatpak install flathub -y \
		com.obsproject.Studio.Plugin.SceneSwitcher \
		com.obsproject.Studio.Plugin.AdvancedMasks \
		com.obsproject.Studio.Plugin.MoveTransition \
		com.obsproject.Studio.Plugin.PipeWireAudioCapture \
		com.obsproject.Studio.Plugin.SourceClone \
		com.obsproject.Studio.Plugin.StrokeGlowShadow \
		com.obsproject.Studio.Plugin.SourceCopy
}

obs_plugins_version() {
	flatpak list 2>/dev/null | grep -i "com.obsproject.Studio.Plugin" | head -n 1 | grep .
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
	dispatch_command "$@"
fi
