#!/usr/bin/env bats
# release.bats — hermetic release-contract checks. Real git in throwaway clones; gh and the
# pinned tool are stubbed, so no network, credentials or real release is used.
ROOT="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
RELEASE_SH="$ROOT/scripts/release.sh"
TOOL_SH="$ROOT/scripts/git-cliff.sh"
WORKFLOW="$ROOT/.github/workflows/release.yml"

setup() {
	TMP_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/release-test.XXXXXX")"
	if [ -n "${RELEASE_TEST_KEEP:-}" ]; then
		printf 'sandbox: %s\n' "$TMP_ROOT"
	fi
	setup_case
}

teardown() {
	if [ -z "${RELEASE_TEST_KEEP:-}" ]; then
		rm -rf "$TMP_ROOT"
	fi
}

state_get() {
	grep "^$1=" "$S/state" 2>/dev/null | cut -d= -f2- | head -n 1 || true
}

state_set() {
	local key=$1 value=$2
	grep -v "^$key=" "$S/state" >"$S/state.next" 2>/dev/null || true
	printf '%s=%s\n' "$key" "$value" >>"$S/state.next"
	mv "$S/state.next" "$S/state"
}

# Fresh bare origin + local clone with v0.3.0 and two unreleased commits.
setup_case() {
	S="$TMP_ROOT/case"
	mkdir -p "$S/bin" "$S/home" "$S/local/.github" "$S/assets-input" "$S/published-assets"
	printf 'cli-binary-bytes\n' >"$S/assets-input/uw-linux-amd64"
	printf 'CI=success\nCI_SHA=develop\nCI_PENDING=0\nCI_POLLS=0\nVERSION=v0.4.0\nRELEASED=no\nASSETS=\nCREATE_ARGS=\nUPLOAD_ARGS=\n' >"$S/state"

	git init --bare -q "$S/origin.git"
	git init -q -b main "$S/local"
	git -C "$S/local" config user.name Tester
	git -C "$S/local" config user.email tester@example.com
	git -C "$S/local" config commit.gpgsign false
	printf 'changelog:\n  categories:\n    - title: Features\n      labels: ["enhancement"]\n' \
		>"$S/local/.github/release.yml"
	printf '# test\n' >"$S/local/README.md"
	git -C "$S/local" add .
	git -C "$S/local" commit -q -m 'chore: initial commit'
	git -C "$S/local" tag -a v0.3.0 -m v0.3.0
	git -C "$S/local" remote add origin "$S/origin.git"
	git -C "$S/local" push -q -u origin main
	git -C "$S/local" checkout -q -b develop
	git -C "$S/local" push -q -u origin develop
	printf 'feature\n' >"$S/local/feature.txt"
	git -C "$S/local" add .
	git -C "$S/local" commit -q -m 'feat: add feature'
	printf 'fix\n' >"$S/local/fix.txt"
	git -C "$S/local" add .
	git -C "$S/local" commit -q -m 'fix: correct bug'
	git -C "$S/local" push -q origin develop
	state_set CI_SHA "$(git -C "$S/local" rev-parse --short HEAD)"

	cat >"$S/bin/gh" <<'GH'
#!/bin/sh
set -eu
get() { grep "^$1=" "$GH_STATE" 2>/dev/null | cut -d= -f2- | head -n 1 || true; }
setv() { grep -v "^$1=" "$GH_STATE" >"$GH_STATE.next" 2>/dev/null || true; printf '%s=%s\n' "$1" "$2" >>"$GH_STATE.next"; mv "$GH_STATE.next" "$GH_STATE"; }
case "$*" in
  *"repo view"*) printf 'MatiasOlivera/ubuntu-workstation\n' ;;
  *"generate-notes"*) setv API_ARGS "$*"; printf '## What Changed\n- grouped note\n' ;;
  *"run list"*)
    # An unfiltered list sees the release workflow's own in-progress run.
    case "$*" in
      *"--workflow test"*)
        polls=$(( $(get CI_POLLS) + 1 )); setv CI_POLLS "$polls"
        if [ "$polls" -le "$(get CI_PENDING)" ]; then
          # GitHub leaves conclusion empty until the run finishes.
          printf 'in_progress  %s\n' "$(get CI_SHA)"
        else
          printf 'completed %s %s\n' "$(get CI)" "$(get CI_SHA)"
        fi
        ;;
      *) printf '   \n' ;;
    esac
    ;;
  *"pr create"*)
    title='' body='' labels=''; prev=''
    for arg in "$@"; do
      [ "$prev" = "--title" ] && title=$arg
      [ "$prev" = "--body" ] && body=$arg
      [ "$prev" = "--label" ] && labels=$arg
      prev=$arg
    done
    setv PR_NUMBER 10; setv PR_TITLE "$title"; setv PR_BODY "$body"; setv PR_LABELS "$labels"
    printf 'https://github.com/MatiasOlivera/ubuntu-workstation/pull/10\n' ;;
  *"pr edit"*)
    prev=''
    for arg in "$@"; do
      [ "$prev" = "--add-label" ] && setv RESTAMP_LABEL "$arg"
      prev=$arg
    done
    setv RESTAMP yes ;;
  *"pr list"*)
    [ -n "$(get PR_NUMBER)" ] && printf '%s\n' "$(get PR_NUMBER)" ;;
  *"pr view"*)
    case "$*" in
      *state*) printf 'MERGED\n' ;;
      *mergeCommit*) printf '%s\n' "$(get MERGE)" ;;
      *) printf '{}\n' ;;
    esac ;;
  *"release view"*)
    case "$*" in
      *"--json assets"*) printf '%s\n' "$(get ASSETS)" ;;
      *) [ "$(get RELEASED)" = yes ] ;;
    esac ;;
  *"release create"*)
    prev=''
    for arg in "$@"; do
      if [ "$prev" = "--notes-file" ] && [ -f "$arg" ]; then
        setv PUBLISHED_BODY "$(tr '\n' '|' <"$arg")"
      fi
      [ ! -f "$arg" ] || cp "$arg" "$PUBLISHED_ASSETS/"
      prev=$arg
    done
    setv CREATE_ARGS "$*"; setv RELEASED yes ;;
  *"release upload"*)
    for arg in "$@"; do
      [ ! -f "$arg" ] || cp "$arg" "$PUBLISHED_ASSETS/"
    done
    setv UPLOAD_ARGS "$*"; setv UPLOADED yes ;;
  *) printf 'unexpected gh call: %s\n' "$*" >&2; exit 1 ;;
esac
GH
	chmod +x "$S/bin/gh"

	# Polling is real in release.sh; the stub keeps the suite instant.
	printf '#!/bin/sh\nexit 0\n' >"$S/bin/sleep"
	chmod +x "$S/bin/sleep"

	cat >"$S/bin/git-cliff" <<'CLIFF'
#!/bin/sh
set -eu
get() { grep "^$1=" "$CLIFF_STATE" 2>/dev/null | cut -d= -f2- | head -n 1 || true; }
case "$*" in
  *"--bumped-version"*) printf '%s\n' "$(get VERSION)" ;;
  *)
    out=''; prev=''
    for arg in "$@"; do
      [ "$prev" = "-o" ] && out=$arg
      prev=$arg
    done
    [ -z "$out" ] && exit 0
    ver=$(get VERSION)
    printf '# Changelog\n\n## [%s] - 2026-11-25\n\n### Added\n- feat: add feature\n' "${ver#v}" >"$out"
    ;;
esac
CLIFF
	chmod +x "$S/bin/git-cliff"
}

run_release() {
	release_home=${RELEASE_HOME:-$HOME}
	(
		cd "$S/local" || exit 1
		PATH="$S/bin:$PATH" GH_STATE="$S/state" CLIFF_STATE="$S/state" \
			GIT_CLIFF="$S/bin/git-cliff" GH_TOKEN=stub \
			CLI_BINARY="${CLI_BINARY_OVERRIDE:-$S/assets-input/uw-linux-amd64}" \
			PUBLISHED_ASSETS="$S/published-assets" \
			HOME="$release_home" XDG_CONFIG_HOME="$release_home/.config" \
			bash "$RELEASE_SH" "$@"
	)
}

# Stage the prepared release commit, then promote develop with a merge commit.
promote() {
	git -C "$S/local" checkout -q develop
	if [ ! -f "$S/local/CHANGELOG.md" ]; then
		printf '# Changelog\n\n## [0.4.0] - 2026-11-25\n' >"$S/local/CHANGELOG.md"
		git -C "$S/local" add .
		git -C "$S/local" commit -q -m 'chore(release): v0.4.0'
		git -C "$S/local" push -q origin develop
		state_set CI_SHA "$(git -C "$S/local" rev-parse --short HEAD)"
	fi
	state_set PR_NUMBER 10
	git -C "$S/local" checkout -q main
	git -C "$S/local" merge -q --no-ff -m 'Merge pull request #10 from develop' develop
	git -C "$S/local" push -q origin main
	state_set MERGE "$(git -C "$S/local" rev-parse --short HEAD)"
}

expect_failure() {
	local name=$1 output
	if output=$(run_release "${@:2}" 2>&1); then
		printf 'FAIL: %s: expected non-zero exit, got success\n' "$name" >&2
		printf '%s\n' "$output" >&2
		return 1
	fi
	printf '%s\n' "$output" >>"$S/log"
	if ! printf '%s\n' "$output" | grep -q '^release:'; then
		printf 'FAIL: %s: failed without a release guard message\n' "$name" >&2
		printf '%s\n' "$output" >&2
		return 1
	fi
}

expect_success() {
	local name=$1 output
	if ! output=$(run_release "${@:2}" 2>&1); then
		printf 'FAIL: %s: unexpected failure\n' "$name" >&2
		printf '%s\n' "$output" >&2
		return 1
	fi
	printf '%s\n' "$output" >>"$S/log"
}

assert_eq() {
	if [ "$2" != "$3" ]; then
		printf "FAIL: %s: expected '$2', got '$3'\n" "$1" >&2
		return 1
	fi
}

assert_contains() {
	case "$2" in
	*"$3"*) ;;
	*)
		printf "FAIL: %s: '$2' does not contain '$3'\n" "$1" >&2
		return 1
		;;
	esac
}


@test 'prepare refuses a wrong branch' {
	git -C "$S/local" checkout -q -b chore/other develop
	expect_failure 'prepare wrong branch' prepare
	local tags
	tags=$(git -C "$S/local" tag --list | wc -l)
	assert_eq 'wrong branch leaves tags alone' 1 "$tags"
}

@test 'prepare refuses a dirty tree' {
	printf 'uncommitted\n' >>"$S/local/README.md"
	expect_failure 'prepare dirty tree' prepare
	assert_eq 'dirty tree opens no PR' '' "$(state_get PR_NUMBER)"
}

@test 'prepare refuses an existing tag' {
	git -C "$S/local" tag -a v0.4.0 -m v0.4.0
	expect_failure 'prepare existing tag' prepare
	assert_eq 'existing tag keeps changelog absent' no "$(test -f "$S/local/CHANGELOG.md" && echo yes || echo no)"
}

@test 'prepare refuses red CI' {
	state_set CI failure
	expect_failure 'prepare red CI' prepare
	assert_eq 'red CI opens no PR' '' "$(state_get PR_NUMBER)"
}

@test 'prepare waits for pending CI' {
	state_set CI_PENDING 2
	expect_success 'prepare waits for pending CI' prepare
	assert_eq 'pending run was polled before green' 3 "$(state_get CI_POLLS)"
	assert_eq 'promotion PR opened after CI concluded' 10 "$(state_get PR_NUMBER)"
	assert_eq 'no tag created by prepare' 1 "$(git -C "$S/local" tag --list | wc -l)"
}

@test 'prepare fails when CI never concludes' {
	state_set CI_PENDING 99
	expect_failure 'prepare refuses pending CI' prepare
	assert_eq 'guard polled up to the bound' 12 "$(state_get CI_POLLS)"
	assert_contains 'timeout names the pending status' "$(cat "$S/log")" 'status: in_progress'
	assert_eq 'pending CI opened no PR' '' "$(state_get PR_NUMBER)"
	assert_eq 'pending CI left no changelog' no "$(test -f "$S/local/CHANGELOG.md" && echo yes || echo no)"
}

@test 'prepare names cancelled CI' {
	state_set CI cancelled
	expect_failure 'prepare refuses cancelled CI' prepare
	assert_contains 'cancelled conclusion is named' "$(cat "$S/log")" 'conclusion: cancelled'
	assert_eq 'cancelled CI is not waited on' 1 "$(state_get CI_POLLS)"
	assert_eq 'cancelled CI opens no PR' '' "$(state_get PR_NUMBER)"
}

@test 'prepare creates a release commit and PR' {
	expect_success 'prepare on green develop' prepare
	assert_eq 'promotion PR opened' 10 "$(state_get PR_NUMBER)"
	assert_eq 'created promotion PR carries release label' release "$(state_get PR_LABELS)"
	assert_eq 'changelog committed' 0.4.0 "$(git -C "$S/local" show HEAD:CHANGELOG.md | sed -nE 's/^## \[([^]]+)\].*/\1/p')"
	assert_eq 'tag not created by prepare' 1 "$(git -C "$S/local" tag --list | wc -l)"
	assert_eq 'release not created by prepare' no "$(state_get RELEASED)"
}

@test 'prepare re-stamps an open PR' {
	state_set PR_NUMBER 10
	expect_success 'prepare re-stamps open PR' prepare
	assert_eq 'open PR edited, not recreated' yes "$(state_get RESTAMP)"
	assert_eq 're-stamped PR keeps release label' release "$(state_get RESTAMP_LABEL)"
}


@test 'preview is read-only' {
	expect_success 'preview on develop' preview
	assert_contains 'preview prints generated notes' "$(cat "$S/log")" 'grouped note'
	assert_contains 'preview prints version' "$(cat "$S/log")" 'v0.4.0'
	assert_eq 'preview creates no tag' 1 "$(git -C "$S/local" tag --list | wc -l)"
	assert_eq 'preview leaves no changelog' no "$(test -f "$S/local/CHANGELOG.md" && echo yes || echo no)"
	assert_eq 'preview issues no release call' '' "$(state_get CREATE_ARGS)"
	assert_contains 'preview targets develop' "$(state_get API_ARGS)" 'target_commitish=develop'
}

@test 'preview warns on unpromoted config' {
	printf 'changelog:\n  categories:\n    - title: Other\n      labels: ["*"]\n' \
		>"$S/local/.github/release.yml"
	git -C "$S/local" add . && git -C "$S/local" commit -q -m 'docs: change grouping'
	git -C "$S/local" push -q origin develop
	expect_success 'preview with divergent config' preview
	assert_contains 'divergence warning names target' "$(cat "$S/log")" 'main'
}


@test 'publish refuses a squash merge' {
	git -C "$S/local" checkout -q main
	printf 'squash\n' >"$S/local/squash.txt"
	git -C "$S/local" add . && git -C "$S/local" commit -q -m 'chore(release): v0.4.0'
	git -C "$S/local" push -q origin main
	state_set MERGE "$(git -C "$S/local" rev-parse --short HEAD)"
	state_set PR_NUMBER 10
	git -C "$S/local" checkout -q develop
	expect_failure 'publish refuses squash merge' publish
	assert_eq 'squash merge leaves no release' no "$(state_get RELEASED)"
}

@test 'publish refuses red CI' {
	promote
	state_set CI failure
	expect_failure 'publish refuses red CI' publish
	assert_eq 'red CI leaves no tag' 1 "$(git -C "$S/local" tag --list | wc -l)"
}

@test 'publish fails when CI never concludes' {
	promote
	state_set CI_PENDING 99
	expect_failure 'publish refuses pending CI' publish
	assert_contains 'publish timeout names status' "$(cat "$S/log")" 'status: in_progress'
	assert_eq 'pending CI leaves no tag' 1 "$(git -C "$S/local" tag --list | wc -l)"
	assert_eq 'pending CI leaves no release' no "$(state_get RELEASED)"
}

@test 'publish refuses a version mismatch' {
	state_set VERSION v0.5.0
	promote
	expect_failure 'publish refuses version mismatch' publish
	assert_eq 'mismatch leaves no release' no "$(state_get RELEASED)"
}

@test 'publish tags merges and publishes' {
	promote
	expect_success 'publish on promotion merge' publish
	local merge tag_peel
	merge="$(state_get MERGE)"
	tag_peel=$(git -C "$S/local" rev-parse 'v0.4.0^{commit}' | cut -c1-7)
	assert_eq 'tag peels to merge commit' "$merge" "$tag_peel"
	assert_eq 'release published' yes "$(state_get RELEASED)"
	assert_contains 'release body comes from API' "$(state_get PUBLISHED_BODY)" 'grouped note'
	assert_contains 'release verifies tag' "$(state_get CREATE_ARGS)" '--verify-tag'
	assert_contains 'release targets merge' "$(state_get CREATE_ARGS)" "--target $merge"
	git -C "$S/local" fetch -q origin develop
	if ! git -C "$S/local" merge-base --is-ancestor v0.4.0 origin/develop; then
		printf 'FAIL: tag reachable from develop\n' >&2
		return 1
	fi
}

@test 'publish resumes from an existing tag' {
	promote
	git -C "$S/local" tag -a v0.4.0 -m v0.4.0 "$(state_get MERGE)"
	git -C "$S/local" push -q origin v0.4.0
	expect_success 'publish resumes from existing tag' publish
	assert_eq 'resumed publish creates release' yes "$(state_get RELEASED)"
}

@test 'publish refuses a foreign tag' {
	promote
	git -C "$S/local" tag -a v0.4.0 -m v0.4.0 HEAD~1
	expect_failure 'publish refuses foreign tag' publish
	assert_eq 'foreign tag leaves no release' no "$(state_get RELEASED)"
}

@test 'publish refuses a missing git identity' {
	promote
	git -C "$S/local" config user.name ''
	git -C "$S/local" config user.email ''
	RELEASE_HOME="$S/home"
	expect_failure 'publish without git identity' publish
	assert_contains 'missing identity is named' "$(cat "$S/log")" 'git identity'
	assert_eq 'no identity leaves no local tag' 1 "$(git -C "$S/local" tag --list | wc -l)"
	assert_eq 'no identity pushes no tag' 0 "$(git -C "$S/local" ls-remote --tags origin | wc -l)"
	assert_eq 'no identity leaves no release' no "$(state_get RELEASED)"
	RELEASE_HOME=''
}

@test 'publish uses workflow-supplied git identity' {
	promote
	# Move develop past the promotion so the merge-back creates a commit.
	git -C "$S/local" checkout -q develop
	printf 'later work\n' >"$S/local/later.txt"
	git -C "$S/local" add .
	git -C "$S/local" commit -q -m 'feat: later work'
	git -C "$S/local" push -q origin develop
	git -C "$S/local" checkout -q main
	git -C "$S/local" config --unset user.name
	git -C "$S/local" config --unset user.email
	RELEASE_HOME="$S/home"
	export GIT_AUTHOR_NAME='github-actions[bot]'
	export GIT_AUTHOR_EMAIL='41898282+github-actions[bot]@users.noreply.github.com'
	export GIT_COMMITTER_NAME='github-actions[bot]'
	export GIT_COMMITTER_EMAIL='41898282+github-actions[bot]@users.noreply.github.com'
	expect_success 'publish with workflow-supplied identity' publish
	assert_eq 'workflow identity publishes release' yes "$(state_get RELEASED)"
	tagger=$(git -C "$S/local" for-each-ref --format='%(taggername)' refs/tags/v0.4.0)
	assert_eq 'tag attributed to the bot' 'github-actions[bot]' "$tagger"
	git -C "$S/local" fetch -q origin develop
	author=$(git -C "$S/local" log -1 --format='%an' origin/develop)
	assert_eq 'merge-back attributed to the bot' 'github-actions[bot]' "$author"
	unset GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL
	RELEASE_HOME=''
}


@test 'publish attaches the binary and its checksum' {
	promote
	expect_success 'publish with assets' publish
	assert_contains 'binary asset attached' "$(state_get CREATE_ARGS)" 'uw-linux-amd64'
	assert_contains 'checksum asset attached' "$(state_get CREATE_ARGS)" 'uw-linux-amd64.sha256'
	if ! cmp -s "$S/assets-input/uw-linux-amd64" "$S/published-assets/uw-linux-amd64"; then
		printf 'FAIL: published binary differs from the built bytes\n' >&2
		return 1
	fi
	if ! (cd "$S/published-assets" && sha256sum -c uw-linux-amd64.sha256 >/dev/null 2>&1); then
		printf 'FAIL: published checksum does not match the published binary\n' >&2
		return 1
	fi
}

@test 'publish refuses a missing CLI binary' {
	promote
	CLI_BINARY_OVERRIDE="$S/no-such-binary" expect_failure 'publish missing binary' publish
	assert_eq 'missing binary leaves no release' no "$(state_get RELEASED)"
}

@test 'publish uploads missing assets when resuming' {
	promote
	state_set RELEASED yes
	state_set ASSETS ''
	expect_success 'resume uploads assets' publish
	assert_contains 'upload names the binary' "$(state_get UPLOAD_ARGS)" 'uw-linux-amd64'
	assert_contains 'upload names the checksum' "$(state_get UPLOAD_ARGS)" 'uw-linux-amd64.sha256'
	assert_eq 'resume does not create another release' '' "$(state_get CREATE_ARGS)"
}

@test 'the pinned tool rejects a bad checksum' {
	if [ ! -f "$TOOL_SH" ]; then
		printf 'FAIL: checksum guard: helper missing\n' >&2
		return 1
	fi
	printf 'archive' >"$S/archive.tar.gz"
	printf 'deadbeef  archive.tar.gz\n' >"$S/bad.sha512"
	if (cd "$S" && bash "$TOOL_SH" --selftest-verify archive.tar.gz bad.sha512) >/dev/null 2>&1; then
		printf 'FAIL: checksum guard accepted a bad checksum\n' >&2
		return 1
	fi
}

@test 'the release workflow declares its contract' {
	if [ ! -f "$WORKFLOW" ]; then
		printf 'FAIL: workflow contract: file missing\n' >&2
		return 1
	fi
	local wf
	wf=$(cat "$WORKFLOW")
	assert_contains 'workflow triggers on closed PR' "$wf" 'types: [closed]'
	assert_contains 'workflow limits base to main' "$wf" 'branches: [main]'
	assert_contains 'workflow grants tag permission' "$wf" 'contents: write'
	assert_contains 'workflow invokes publish' "$wf" 'publish'
	assert_contains 'workflow supplies author name' "$wf" 'GIT_AUTHOR_NAME'
	assert_contains 'workflow supplies author email' "$wf" 'GIT_AUTHOR_EMAIL'
	assert_contains 'workflow supplies committer name' "$wf" 'GIT_COMMITTER_NAME'
	assert_contains 'workflow supplies committer email' "$wf" 'GIT_COMMITTER_EMAIL'
	assert_contains 'workflow builds in the declared image' "$wf" 'docker build'
	assert_contains 'workflow builds with the pinned toolchain' "$wf" 'GOTOOLCHAIN=local'
	assert_contains 'workflow trusts the mounted checkout' "$wf" 'safe.directory /work'
	assert_contains 'workflow supplies the built binary' "$wf" 'CLI_BINARY'
}

@test 'the release label stays excluded from notes' {
	if ! grep -qE '^[[:space:]]*- release$' "$ROOT/.github/release.yml"; then
		printf 'FAIL: release label no longer excluded from generated notes\n' >&2
		return 1
	fi
}
