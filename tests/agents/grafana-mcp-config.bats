#!/usr/bin/env bats
#
# grafana-mcp-config.bats — hermetic contract checks for the development-only
# Grafana MCP configs. Reads committed files only; no network or system changes.

ROOT="$(cd "$BATS_TEST_DIRNAME/../.." && pwd)"
VERSION="mcp-grafana==2.2.0"
TOOLS="search,datasource,prometheus,loki,alerting,dashboard,tempo"

diagnose() {
	printf 'FAIL: %s\n' "$1" >&2
	return 1
}

grafana_contracts() {
	python3 - "$ROOT" "$VERSION" "$TOOLS" 2>&1 <<'PY'
import json
import sys
from pathlib import Path

root, version, tools = Path(sys.argv[1]), sys.argv[2], sys.argv[3]
failures = 0


def check(ok, message):
    global failures
    if ok:
        print("ok: " + message)
    else:
        print("FAIL: " + message, file=sys.stderr)
        failures += 1


def load(relative):
    path = root / relative
    if not path.is_file():
        check(False, relative + " exists")
        return None
    try:
        return json.loads(path.read_text())
    except (OSError, json.JSONDecodeError) as exc:
        check(False, relative + " parses (" + str(exc) + ")")
        return None


def tool_arg(args):
    prefix = "--enabled-tools="
    return next((arg for arg in args if arg.startswith(prefix)), None)


config = load("opencode.json")
if config is not None:
    server = config.get("mcp", {}).get("servers", {}).get("grafana")
    check(server is not None, "opencode: mcp.servers.grafana exists")
    if server:
        command = server.get("command", [])
        check(server.get("type") == "local", "opencode: local server type")
        check(command[:2] == ["uvx", version], "opencode: pinned uvx command")
        check(tool_arg(command[2:]) == "--enabled-tools=" + tools,
              "opencode: explicit tool set")
        environment = server.get("environment", {})
        check(environment.get("GRAFANA_URL") == "{env:GRAFANA_URL}",
              "opencode: URL env reference")
        check(environment.get("GRAFANA_SERVICE_ACCOUNT_TOKEN")
              == "{env:GRAFANA_SERVICE_ACCOUNT_TOKEN}",
              "opencode: token env reference")

config = load(".github/mcp.json")
if config is not None:
    server = config.get("mcpServers", {}).get("grafana")
    check(server is not None, "copilot: mcpServers.grafana exists")
    if server:
        args = server.get("args", [])
        check(server.get("command") == "uvx", "copilot: uvx command")
        check(args[:1] == [version], "copilot: pinned version")
        check(tool_arg(args[1:]) == "--enabled-tools=" + tools,
              "copilot: explicit tool set")
        environment = server.get("env", {})
        check(environment.get("GRAFANA_URL") == "${GRAFANA_URL}",
              "copilot: URL env reference")
        check(environment.get("GRAFANA_SERVICE_ACCOUNT_TOKEN")
              == "${GRAFANA_SERVICE_ACCOUNT_TOKEN}",
              "copilot: token env reference")

config = load(".kilocode/mcp.json")
if config is not None:
    server = config.get("mcpServers", {}).get("grafana")
    check(server is not None, "kilo: mcpServers.grafana exists")
    if server:
        args = server.get("args", [])
        check(server.get("command") == "uvx", "kilo: uvx command")
        check(args[:1] == [version], "kilo: pinned version")
        check(tool_arg(args[1:]) == "--enabled-tools=" + tools,
              "kilo: explicit tool set")
        # Kilo does not expand {env:...} in MCP env values; it inherits the
        # exported process environment instead.
        check("env" not in server, "kilo: no env block (inherits shell env)")

for relative in ("opencode.json", ".github/mcp.json", ".kilocode/mcp.json"):
    path = root / relative
    text = path.read_text() if path.is_file() else ""
    check("glsa_" not in text, relative + ": no literal Grafana token")

sys.exit(1 if failures else 0)
PY
}

@test 'committed MCP configs pin Grafana with explicit tools and env references' {
	run grafana_contracts
	[[ $status -eq 0 ]] ||
		diagnose "grafana MCP config contracts (status=$status): $output"
}

@test 'install.sh has no Grafana MCP wiring' {
	! grep -qE 'mcp-grafana|GRAFANA_SERVICE_ACCOUNT_TOKEN|GRAFANA_URL' "$ROOT/workstation/internal/phase/phase.go" ||
		diagnose 'provision/install.sh must not wire the development MCP'
}

@test 'post-install.sh has no Grafana MCP wiring' {
	! grep -qE 'mcp-grafana|GRAFANA_SERVICE_ACCOUNT_TOKEN|GRAFANA_URL' "$ROOT/workstation/internal/phase/phase.go" ||
		diagnose 'provision/post-install.sh must not wire the development MCP'
}

@test 'zshrc has no Grafana MCP wiring' {
	! grep -qE 'mcp-grafana|GRAFANA_SERVICE_ACCOUNT_TOKEN|GRAFANA_URL' "$ROOT/dotfiles/dot_zshrc" ||
		diagnose 'dotfiles/dot_zshrc must not wire the development MCP'
}

@test 'the commit deny-list still excludes the Gemini MCP config' {
	grep -qF 'dotfiles/dot_gemini/config/mcp_config.json' "$ROOT/.gitignore" ||
		diagnose 'commit deny-list lost the agy MCP config entry'
}

@test 'the deploy deny-list still excludes the Gemini MCP config' {
	grep -qF '.gemini/config/mcp_config.json' "$ROOT/dotfiles/.chezmoiignore" ||
		diagnose 'deploy deny-list lost the agy MCP config entry'
}
