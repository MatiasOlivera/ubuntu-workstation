package phase

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testConfig(t *testing.T, calls *[]string) (Config, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	c := Config{
		Root:   t.TempDir(),
		Out:    &out,
		ErrOut: &errOut,
		Register: func(_ context.Context, name string) error {
			*calls = append(*calls, "register:"+name)
			return nil
		},
		InstallPackage: func(_ context.Context, name string) error {
			*calls = append(*calls, "package:"+name)
			return nil
		},
		InstallApp: func(_ context.Context, name string) error {
			*calls = append(*calls, "app:"+name)
			return nil
		},
		ApplyApp: func(_ context.Context, name string) error {
			*calls = append(*calls, "apply-app:"+name)
			return nil
		},
		ApplyTask: func(_ context.Context, name string, _ []string) error {
			*calls = append(*calls, "task:"+name)
			return nil
		},
		Run: func(_ context.Context, args ...string) error {
			*calls = append(*calls, "run:"+strings.Join(args, " "))
			return nil
		},
		Capture: func(context.Context, ...string) (string, error) { return "", nil },
		Report: func(context.Context) error {
			*calls = append(*calls, "report")
			return nil
		},
	}
	return c, &out, &errOut
}

func labels(steps []Step) []string {
	out := make([]string, 0, len(steps))
	for _, s := range steps {
		out = append(out, s.Label)
	}
	return out
}

func TestInstallStepOrder(t *testing.T) {
	var calls []string
	c, _, _ := testConfig(t, &calls)
	got := labels(c.InstallSteps())
	want := []string{
		"install_make", "install_curl", "install_chezmoi", "register_flathub",
		"install_flatpak", "install_pulseaudio_utils", "install_fuse", "install_synaptic",
		"install_pip", "install_pipx", "install_keyring", "register_fsearch",
		"register_spotify", "register_chrome", "register_cursor", "register_vscode",
		"register_docker", "register_beekeeper_studio", "register_github_cli", "apt_update",
		"install_timeshift", "install_fsearch", "install_chrome", "install_discord",
		"install_obs", "install_obs_plugins", "install_obsidian", "install_anythingllm",
		"install_spotify", "install_handy", "apply_handy", "install_orca",
		"install_gnome_browser_connector", "install_deja_vu", "apply_deja_vu",
		"install_git", "install_github_cli", "install_cursor_cli", "install_cursor_ide",
		"install_gitkraken", "install_vscode", "install_fonts", "install_docker",
		"install_docker_compose", "install_sbx", "install_postman", "install_beekeeper_studio",
		"install_zsh", "apply_zsh", "install_zoxide", "install_uv", "install_pnpm",
		"install_bun", "install_opencode", "install_ghostty", "apply_ghostty",
		"install_ollama", "install_homebrew", "install_bitwarden_cli", "install_copilot",
		"apply_git_identity", "apply_dotfiles", "apply_credential_sync", "report",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("install steps =\n%v\nwant\n%v", got, want)
	}
	if err := Run(t.Context(), "install", c, c.InstallSteps()); err != 0 {
		t.Fatalf("install phase exit = %d", err)
	}
	if calls[len(calls)-1] != "report" {
		t.Errorf("last call = %q, want report", calls[len(calls)-1])
	}
}

func TestPostInstallStepOrder(t *testing.T) {
	t.Setenv("SKIP_UPGRADE", "1")
	var calls []string
	c, _, _ := testConfig(t, &calls)
	got := labels(c.PostInstallSteps())
	want := []string{
		"install_oh_my_zsh", "install_oh_my_zsh_plugins", "install_powerlevel10k",
		"install_antigravity_cli", "install_fnm", "install_node", "apply_fnm", "report",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("post-install steps = %v, want %v", got, want)
	}

	t.Setenv("SKIP_UPGRADE", "0")
	got = labels(c.PostInstallSteps())
	if got[0] != "apt_update" || got[1] != "apt_upgrade" {
		t.Errorf("post-install upgrade steps = %v", got[:2])
	}
}

func TestStepRunnerFailurePolicy(t *testing.T) {
	tests := []struct {
		name         string
		steps        []Step
		failFast     bool
		wantCode     int
		wantAdvisory bool
	}{
		{
			name: "collects failures",
			steps: []Step{
				{Label: "first"},
				{Label: "second", Run: func(context.Context) error { return errors.New("boom") }},
				{Label: "third"},
			},
			wantCode: 1,
		},
		{
			name: "advisory failure does not fail the phase",
			steps: []Step{
				{Label: "secret", Advisory: true, Run: func(context.Context) error { return errors.New("boom") }},
			},
			wantCode: 0, wantAdvisory: true,
		},
		{
			name: "fail fast stops after the first failure",
			steps: []Step{
				{Label: "first", Run: func(context.Context) error { return errors.New("boom") }},
				{Label: "second"},
			},
			failFast: true, wantCode: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			c, _, errOut := testConfig(t, &calls)
			c.FailFast = tc.failFast
			if code := Run(t.Context(), "install", c, tc.steps); code != tc.wantCode {
				t.Errorf("exit = %d, want %d", code, tc.wantCode)
			}
			if tc.wantAdvisory && strings.Contains(errOut.String(), "step(s) failed") {
				t.Errorf("advisory failure counted: %q", errOut.String())
			}
		})
	}
}

func TestStepRunnerRecordsSpans(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBSERVABILITY_RECORD_DIR", dir)
	t.Setenv("OBSERVABILITY_RUN_ID", "test-run")
	var calls []string
	c, _, _ := testConfig(t, &calls)
	steps := []Step{{Label: "install_uv"}}
	if code := Run(t.Context(), "install.sh", c, steps); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	// #nosec G304 -- record dir is a temporary test directory
	data, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("read spans: %v", err)
	}
	for _, want := range []string{`"kind":"phase"`, `"kind":"step"`, `"name":"install_uv"`, `"run_id":"test-run"`, `"status":"ok"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("spans missing %q: %s", want, data)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "run.json")); err != nil {
		t.Errorf("run.json missing: %v", err)
	}
}
