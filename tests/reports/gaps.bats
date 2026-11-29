#!/usr/bin/env bats
#
# gaps.bats — use-case tests for the AppImage section of reports/gaps.sh.
# Black-box: only the printed table is asserted, never function names or code
# layout. Hermetic: fixture HOME, stubbed package managers, no apt/snap/flatpak
# and no network. Host directories (/opt, /usr/share/applications) may add rows,
# so every assertion is about the fixture's own candidates. Fail-closed: any
# failed case exits 1.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
SRC="$ROOT/reports/gaps.sh"

setup() {
	T="$(mktemp -d)"
	H="$T/home"
	mkdir -p "$H/Applications" "$H/.local/share/applications" "$H/.local/bin" "$T/bin"

	# Stub package managers: the apt/snap/flatpak sections must stay empty so only
	# the AppImage section is under test.
	for m in apt-mark snap flatpak dpkg-query; do
		printf '#!/usr/bin/env bash\nexit 0\n' >"$T/bin/$m"
	done
	chmod +x "$T/bin/"*

	printf 'x\n' >"$H/Applications/My Tool.AppImage"
	printf 'x\n' >"$H/Applications/AnythingLLMDesktop.AppImage"
	printf 'x\n' >"$H/Applications/plain.AppImage"

	# Three launcher shapes: a quoted path with a space, a quoted path whose
	# directory contains an escaped quote, and an unquoted path with arguments.
	printf '[Desktop Entry]\nExec="%s/My Tool.AppImage" %%U\n' "$H/Applications" >"$H/.local/share/applications/spaced.desktop"
	printf '[Desktop Entry]\nExec="%s/My\\"Apps/Weird Name.AppImage"\n' "$H" >"$H/.local/share/applications/escaped.desktop"
	printf '[Desktop Entry]\nExec=%s/Applications/plain.AppImage --flag\n' "$H/Applications" >"$H/.local/share/applications/plain.desktop"

	out="$(HOME="$H" PATH="$T/bin:/usr/bin:/bin" bash "$SRC" 2>/dev/null)"
	section="$(printf '%s\n' "$out" | sed -n '/^AppImage$/,$p')"
}

teardown() {
	rm -rf "$T"
}

row() {
	local needle="| $1 |"
	[[ $section == *"$needle"* ]]
}

@test 'a spaced AppImage path stays one candidate' {
	row "My Tool.AppImage"
}

@test 'an escaped quote in a quoted Exec resolves to the real file name' {
	row "Weird Name.AppImage" &&
		! printf '%s\n' "$section" | grep -q 'My\\'
}

@test 'an unquoted Exec stops at its first argument' {
	row "plain.AppImage"
}

@test 'an AppImage installed by setup is not reported as a gap' {
	! row "AnythingLLMDesktop.AppImage"
}
