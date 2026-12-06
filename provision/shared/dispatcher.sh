#!/usr/bin/env bash
# [Architecture] Uses Command (partial)

source "$(dirname "${BASH_SOURCE[0]}")/download.sh"
source "$(dirname "${BASH_SOURCE[0]}")/artifact.sh"

dispatch_command() {
	local component=main command
	case $# in
		0)
			printf 'usage: %s [component] {install|version|apply|guard|register}\n' "$0"
			return 0
			;;
		1) command=$1 ;;
		2) component=$1 command=$2 ;;
		*)
			printf 'usage: %s [component] {install|version|apply|guard|register}\n' "$0" >&2
			return 2
			;;
	esac

	case $command in
	install | version | apply | guard | register) : ;;
	*)
		printf 'error: unknown command: %s\n' "$command" >&2
		return 2
		;;
	esac

	local package=${DISPATCH_PACKAGE:-$(basename "$0" .sh | tr '-' '_')}
	local target pattern
	if [[ $component == main ]]; then
		case $command in
		install)
			target="install_${package}"
			pattern='^install_'
			;;
		version)
			target="${package}_version"
			pattern='_version$'
			;;
		apply)
			target="apply_${package}"
			pattern='^apply_'
			;;
		guard)
			target="${package}_guard"
			pattern='_guard$'
			;;
		register)
			target="register_${package}"
			pattern='^register_'
			;;
		esac
	else
		case $command in
		install)
			target="install_${package}_${component}"
			pattern="^install_${package}_${component}"
			;;
		version)
			target="${package}_${component}_version"
			pattern="^${package}_${component}_.*_version$"
			;;
		apply)
			target="apply_${package}_${component}"
			pattern="^apply_${package}_${component}"
			;;
		guard)
			target="${package}_${component}_guard"
			pattern="^${package}_${component}_.*_guard$"
			;;
		register)
			target="register_${package}_${component}"
			pattern="^register_${package}_${component}"
			;;
		esac
	fi

	if ! declare -F "$target" >/dev/null; then
		local -a targets=()
		mapfile -t targets < <(declare -F | awk '{print $3}' | grep -E "$pattern" || true)
		if [[ $command == install ]]; then
			local -a filtered=()
			local candidate
			for candidate in "${targets[@]}"; do
				[[ $candidate == *_repository ]] || filtered+=("$candidate")
			done
			targets=("${filtered[@]}")
		fi
		if [[ ${#targets[@]} -eq 1 ]]; then
			target=${targets[0]}
		fi
	fi

	if ! declare -F "$target" >/dev/null; then
		printf 'error: unknown %s or command: %s %s\n' \
			"$([[ $component == main ]] && printf 'package' || printf 'component')" \
			"$component" "$command" >&2
		return 2
	fi
	"$target"
}
