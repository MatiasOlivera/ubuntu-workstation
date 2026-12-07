#!/usr/bin/env bash
# static-test.sh — static/functional check phase (extracted from test.sh).
# Defines run_static_checks(); called by test.sh after sourcing.

run_static_checks() {
	printf 'versions: bash=%s bats=%s shellcheck=%s\n' \
		"$BASH_VERSION" \
		"$(command -v bats >/dev/null 2>&1 && bats --version 2>/dev/null | head -n 1 || echo missing)" \
		"$(command -v shellcheck >/dev/null 2>&1 && shellcheck --version 2>/dev/null | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -n 1 || echo missing)"

	mapfile -t ALL_SCRIPTS < <(find "$PROVISION_DIR" -name '*.sh' -not -path "$ROOT/.git/*" | sort)

	# 1. syntax: bash -n over every script
	for f in "${ALL_SCRIPTS[@]}"; do
		if bash -n "$f"; then
			pass "bash -n $f"
		else
			fail "bash -n $f"
		fi
	done

	# 2. every library script is sourced by install.sh or post-install.sh.
	for f in "${ALL_SCRIPTS[@]}"; do
		case "$f" in
		"$PROVISION_DIR/install.sh" | "$PROVISION_DIR/post-install.sh") continue ;;
		"$PROVISION_DIR/shared/"* | "$PROVISION_DIR/package/"*) continue ;;
		esac
		if reason="$(bash "$ROOT/tests/contract-check.sh" sourced "$PROVISION_DIR/install.sh" "$PROVISION_DIR/post-install.sh" "$f" 2>&1)"; then
			pass "sourced $f"
		else
			fail "${reason:-not sourced: $f}"
		fi
	done

	# 3. source-only: each library script defines >=1 install_*/config_* function
	# at top level and has no top-level commands. Parsed as text — scripts are
	# never sourced here, so the check cannot execute untrusted repo code.
	for f in "${ALL_SCRIPTS[@]}"; do
		case "$f" in
		"$PROVISION_DIR/install.sh" | "$PROVISION_DIR/post-install.sh") continue ;;
		"$PROVISION_DIR/shared/"* | "$PROVISION_DIR/package/"*) continue ;;
		esac
		if reason="$(bash "$ROOT/tests/source-only-check.sh" "$f" 2>&1)"; then
			pass "source-only $f"
		else
			fail "source-only $f: ${reason:-check failed}"
		fi
	done

	# 3b. capability sources point only down the allowed dependency direction.
	if bash "$ROOT/tests/dependency-check.sh"; then
		pass "dependency direction"
	else
		fail "dependency direction"
	fi

	# 3c. report manifests are well-formed and owned by their capability.
	if bash "$ROOT/tests/reports/manifest-check.sh"; then
		pass "report manifests"
	else
		fail "report manifests"
	fi

	# 3d. support packages are installed only by their package leaf.
	if bash "$ROOT/tests/dependency-declaration-check.sh"; then
		pass "dependency declarations"
	else
		fail "dependency declarations"
	fi

	# 4. every *config*.sh works standalone (BASH_SOURCE guard via tests/contract-check.sh)
	while IFS= read -r f; do
		if reason="$(bash "$ROOT/tests/contract-check.sh" guard "$f" 2>&1)"; then
			pass "standalone guard $f"
		else
			fail "${reason:-standalone guard missing in $f}"
		fi
	done < <(find "$PROVISION_DIR" -name '*config*.sh' -not -path "$ROOT/.git/*" | sort)

	# 5. shellcheck is declared: a missing tool must fail, never turn into a skip.
	# SC1091 (can't follow $VAR sources) excluded: check 2 verifies targets exist.
	if command -v shellcheck >/dev/null 2>&1 && shellcheck -e SC1091 "${ALL_SCRIPTS[@]}"; then
		pass "shellcheck"
	else
		fail "shellcheck (shellcheck required)"
	fi

	# 6. Go unit tests: pinned toolchain, offline, no host mutation.
	if bash "$ROOT/tests/go-test.sh"; then
		pass "go test ./..."
	else
		fail "go test ./..."
	fi

	# 7. Python metadata parser unit tests: hermetic, no network, no host mutation.
	mapfile -t PYTHON_TEST_DIRS < <(
		find "$ROOT/provision" -type f -name 'test_*.py' -printf '%h\n' | sort -u
	)
	if [[ ${#PYTHON_TEST_DIRS[@]} -eq 0 ]]; then
		fail "python3 -m unittest"
	else
		for dir in "${PYTHON_TEST_DIRS[@]}"; do
			if (cd "$ROOT" && PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s "$dir" -p 'test_*.py' -v); then
				pass "python3 -m unittest $dir"
			else
				fail "python3 -m unittest $dir"
			fi
		done
	fi

	# 8. functional tests: every *.bats under tests/ and setup capabilities must pass.
	# Stubs included: tests must mock secrets/network (never touch the real thing).
	if ! command -v bats >/dev/null 2>&1; then
		fail "bats not installed (install bats or run: docker compose -f tests/compose.yml run --rm test)"
	else
		mapfile -t FUNCTIONAL_TESTS < <(
			find "$ROOT/tests" "$ROOT/provision" -name '*.bats' -not -path "$ROOT/.git/*" | sort
		)
		if [[ ${#FUNCTIONAL_TESTS[@]} -eq 0 ]]; then
			fail "no functional tests found under $ROOT/tests"
		else
			for f in "${FUNCTIONAL_TESTS[@]}"; do
				if bats "$f"; then
					pass "functional $f"
				else
					fail "functional $f"
				fi
			done
		fi
	fi
}
