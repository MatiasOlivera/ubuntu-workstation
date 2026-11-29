package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cliAt(t *testing.T) (exe, setupDir string) {
	t.Helper()
	dir := t.TempDir()
	setupDir = filepath.Join(dir, "setup")
	if err := os.Mkdir(setupDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "ubuntu-workstation"), setupDir
}

func writePhase(t *testing.T, setupDir, name, body string) {
	t.Helper()
	path := filepath.Join(setupDir, name+".sh")
	if err := os.WriteFile(path, []byte("#!/usr/bin/env bash\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func invoke(args []string, exe, stdin string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = run(args, exe, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestHelpListsCommands(t *testing.T) {
	exe, _ := cliAt(t)

	code, stdout, stderr := invoke([]string{"help"}, exe, "")
	if code != 0 {
		t.Fatalf("help exit = %d, want 0", code)
	}
	if stderr != "" {
		t.Errorf("help stderr = %q, want empty", stderr)
	}
	for _, command := range []string{"install", "post-install", "help"} {
		if !strings.Contains(stdout, command) {
			t.Errorf("help output missing %q: %q", command, stdout)
		}
	}
}

func TestMissingAndUnknownCommandsFailWithUsage(t *testing.T) {
	exe, _ := cliAt(t)

	cases := []struct {
		name string
		args []string
	}{
		{name: "no command"},
		{name: "unknown command", args: []string{"bogus"}},
		{name: "help with extra argument", args: []string{"help", "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := invoke(tc.args, exe, "")
			if code != 2 {
				t.Fatalf("exit = %d, want 2", code)
			}
			if stdout != "" {
				t.Errorf("stdout = %q, want empty", stdout)
			}
			if !strings.Contains(stderr, "Usage:") || !strings.Contains(stderr, "post-install") {
				t.Errorf("stderr = %q, want usage", stderr)
			}
		})
	}
}

func TestPhaseDoesNotUseBashFromPATH(t *testing.T) {
	exe, setupDir := cliAt(t)
	writePhase(t, setupDir, "install", "printf 'real-shell'\n")

	binDir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "hijacked")
	fakeBash := []byte("#!/bin/bash\nprintf hijacked > \"$HIJACK_MARKER\"\n")
	if err := os.WriteFile(filepath.Join(binDir, "bash"), fakeBash, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	t.Setenv("HIJACK_MARKER", marker)

	code, stdout, _ := invoke([]string{"install"}, exe, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if stdout != "real-shell" {
		t.Errorf("stdout = %q, want real-shell", stdout)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("fake bash from PATH was used")
	}
}

func TestPhasesForwardArgsEnvironmentAndStreams(t *testing.T) {
	exe, setupDir := cliAt(t)
	t.Setenv("CLI_TEST_VALUE", "from-test")

	body := `printf 'phase:__PHASE__\n'
printf 'args:%s\n' "$*"
printf 'env:%s\n' "${CLI_TEST_VALUE:-}"
cat
`
	for _, phase := range []string{"install", "post-install"} {
		t.Run(phase, func(t *testing.T) {
			writePhase(t, setupDir, phase, strings.ReplaceAll(body, "__PHASE__", phase))

			code, stdout, stderr := invoke([]string{phase, "one", "two"}, exe, "stdin-data\n")
			if code != 0 {
				t.Fatalf("exit = %d, want 0", code)
			}
			if stderr != "" {
				t.Errorf("stderr = %q, want empty", stderr)
			}
			for _, want := range []string{
				"phase:" + phase,
				"args:one two",
				"env:from-test",
				"stdin-data",
			} {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout = %q, missing %q", stdout, want)
				}
			}
		})
	}
}

func TestPhaseRunsWithoutExecutableBit(t *testing.T) {
	exe, setupDir := cliAt(t)
	path := filepath.Join(setupDir, "install.sh")
	if err := os.WriteFile(path, []byte("printf 'no-exec-bit'\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := invoke([]string{"install"}, exe, "")
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stderr = %q", code, stderr)
	}
	if stdout != "no-exec-bit" {
		t.Errorf("stdout = %q, want no-exec-bit", stdout)
	}
}

func TestPhaseKilledBySignalReturnsFailureStatus(t *testing.T) {
	exe, setupDir := cliAt(t)
	writePhase(t, setupDir, "install", "kill -TERM $$\n")

	code, _, stderr := invoke([]string{"install"}, exe, "")
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stderr = %q", code, stderr)
	}
}

func TestPhaseExitStatusIsForwarded(t *testing.T) {
	exe, setupDir := cliAt(t)
	writePhase(t, setupDir, "install", "exit 7\n")

	code, _, _ := invoke([]string{"install"}, exe, "")
	if code != 7 {
		t.Fatalf("exit = %d, want 7", code)
	}
}

func TestMissingPhaseReportsItsPath(t *testing.T) {
	exe, setupDir := cliAt(t)
	expected := filepath.Join(setupDir, "install.sh")

	code, stdout, stderr := invoke([]string{"install"}, exe, "")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, expected) {
		t.Errorf("stderr = %q, want path %q", stderr, expected)
	}
}

func TestArtifactResolveReportsTheSelectionWithoutInstalling(t *testing.T) {
	exe, setupDir := cliAt(t)
	path := filepath.Join(t.TempDir(), "release.json")
	const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	raw := `{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip","digest":"sha256:` + digest + `"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	writePhase(t, setupDir, "install", "printf installed\n")

	code, stdout, stderr := invoke([]string{"artifact", "resolve", path, "bun-linux-x64.zip"}, exe, "")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"bun-linux-x64.zip", "bun-v9.9.9", digest} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, missing %q", stdout, want)
		}
	}
	if strings.Contains(stdout, "installed") {
		t.Error("artifact resolve ran a phase script")
	}
}

func TestArtifactResolveFailsClosedOnMalformedMetadata(t *testing.T) {
	exe, _ := cliAt(t)
	path := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := invoke([]string{"artifact", "resolve", path, "bun-linux-x64.zip"}, exe, "")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "artifact resolve") {
		t.Errorf("stderr = %q, want named failure", stderr)
	}
}

func TestCmdDelegatesThroughTheCommandLayer(t *testing.T) {
	raw, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "internal/command") {
		t.Error("cmd does not import the command layer")
	}
	for _, domain := range []string{"internal/app", "internal/artifact", "internal/resolve", "internal/metadata"} {
		if strings.Contains(string(raw), domain) {
			t.Errorf("cmd imports domain package %s", domain)
		}
	}
}
