package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/capability"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/command"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

func cliAt(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "uw")
}

func manifestFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func invoke(args []string, exe, stdin string) (code int, stdout, stderr string) {
	return invokeWith(args, exe, stdin, nil)
}

func invokeWith(args []string, exe, stdin string, setup func(*command.Context)) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	c := command.Context{
		Exe:    exe,
		Stdin:  strings.NewReader(stdin),
		Stdout: &out,
		Stderr: &errOut,
	}
	if setup != nil {
		setup(&c)
	}
	code = command.Dispatch(context.Background(), c, args)
	return code, out.String(), errOut.String()
}

func TestHelpListsCommands(t *testing.T) {
	exe := cliAt(t)

	code, stdout, stderr := invoke([]string{"help"}, exe, "")
	if code != 0 {
		t.Fatalf("help exit = %d, want 0", code)
	}
	if stderr != "" {
		t.Errorf("help stderr = %q, want empty", stderr)
	}
	for _, command := range []string{"install", "post-install", "register", "package install", "task apply", "task guard", "report", "gaps", "progress", "help"} {
		if !strings.Contains(stdout, command) {
			t.Errorf("help output missing %q: %q", command, stdout)
		}
	}
}

func TestGapsCommand(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	exe := cliAt(t)

	code, stdout, stderr := invoke([]string{"gaps"}, exe, "")
	if code != 0 || stderr != "" {
		t.Fatalf("gaps exit = %d, stderr = %q, want 0 and empty", code, stderr)
	}
	for _, section := range []string{"\napt\n", "\nsnap\n", "\nflatpak\n", "\nAppImage\n"} {
		if !strings.Contains(stdout, section) {
			t.Errorf("gaps output missing %q: %q", section, stdout)
		}
	}
	if count := strings.Count(stdout, "none\n"); count != 4 {
		t.Errorf("gaps none sections = %d, want 4: %q", count, stdout)
	}
}

func TestProgressCommand(t *testing.T) {
	stateHome := t.TempDir()
	t.Setenv("XDG_STATE_HOME", stateHome)
	exe := cliAt(t)

	code, stdout, stderr := invoke([]string{"progress", "--path"}, exe, "")
	if code != 0 || stderr != "" {
		t.Fatalf("progress --path exit = %d, stderr = %q", code, stderr)
	}
	if !strings.HasPrefix(strings.TrimSpace(stdout), stateHome) || !strings.HasSuffix(strings.TrimSpace(stdout), "state.db") {
		t.Errorf("progress --path = %q, want under %q ending in state.db", stdout, stateHome)
	}

	code, stdout, stderr = invoke([]string{"progress"}, exe, "")
	if code != 0 || stderr != "" {
		t.Fatalf("progress exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "no progress recorded yet") {
		t.Errorf("progress empty = %q", stdout)
	}

	code, _, _ = invoke([]string{"progress", "--bad"}, exe, "")
	if code != 2 {
		t.Errorf("progress --bad exit = %d, want 2", code)
	}
}

func TestMissingAndUnknownCommandsFailWithUsage(t *testing.T) {
	exe := cliAt(t)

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

func TestPhaseUsesInjectedRunner(t *testing.T) {
	exe := cliAt(t)
	code, stdout, _ := invokeWith([]string{"install"}, exe, "", func(c *command.Context) {
		c.ManifestFS = fstest.MapFS{}
		c.RunPhase = func(_ context.Context, phase string) int {
			_, _ = fmt.Fprintln(c.Stdout, phase)
			return 0
		}
	})
	if code != 0 || stdout != "install\n" {
		t.Fatalf("exit=%d stdout=%q", code, stdout)
	}
}

func TestPhasesForwardEnvironmentAndStreams(t *testing.T) {
	exe := cliAt(t)
	t.Setenv("CLI_TEST_VALUE", "from-test")

	for _, phase := range []string{"install", "post-install"} {
		t.Run(phase, func(t *testing.T) {
			code, stdout, stderr := invokeWith([]string{phase, "one", "two"}, exe, "stdin-data\n", func(c *command.Context) {
				c.ManifestFS = fstest.MapFS{}
				c.RunPhase = func(_ context.Context, name string) int {
					_, _ = fmt.Fprintf(c.Stdout, "phase:%s\nenv:%s\n", name, os.Getenv("CLI_TEST_VALUE"))
					data, _ := io.ReadAll(c.Stdin)
					_, _ = fmt.Fprintf(c.Stdout, "stdin:%s", data)
					return 0
				}
			})
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stderr=%q", code, stderr)
			}
			for _, want := range []string{"phase:" + phase, "env:from-test", "stdin:stdin-data"} {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout = %q, missing %q", stdout, want)
				}
			}
		})
	}
}

func TestPhaseExitStatusIsForwarded(t *testing.T) {
	exe := cliAt(t)
	code, _, _ := invokeWith([]string{"install"}, exe, "", func(c *command.Context) {
		c.ManifestFS = fstest.MapFS{}
		c.RunPhase = func(context.Context, string) int { return 7 }
	})
	if code != 7 {
		t.Fatalf("exit = %d, want 7", code)
	}
}

func TestArtifactResolveReportsTheSelectionWithoutInstalling(t *testing.T) {
	exe := cliAt(t)
	path := filepath.Join(t.TempDir(), "release.json")
	const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	raw := `{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip","digest":"sha256:` + digest + `"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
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
	exe := cliAt(t)
	path := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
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

const testDigest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func writeMetadata(t *testing.T, releaseJSON string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "release.json")
	if err := os.WriteFile(path, []byte(releaseJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func dispatchWith(c command.Context, args []string) (int, string, string) {
	var out, errOut bytes.Buffer
	c.Stdout = &out
	c.Stderr = &errOut
	code := command.Dispatch(context.Background(), c, args)
	return code, out.String(), errOut.String()
}

func TestV2InstallSkipsAnInstalledApplication(t *testing.T) {
	meta := writeMetadata(t, `{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip","digest":"sha256:`+testDigest+`"}]}`)
	location := filepath.Join(t.TempDir(), "bun")
	c := command.Context{Exe: "uw", Fetch: func(context.Context, string) ([]byte, error) {
		t.Error("installed application triggered a fetch")
		return nil, nil
	}}
	code, _, stderr := dispatchWith(c, []string{"v2-install", meta, "bun-linux-x64.zip", location, "printf 1.2.3"})
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, stderr)
	}
	if _, err := os.Stat(location); err == nil {
		t.Error("installed application was replaced")
	}
}

func TestV2InstallFetchesInParallelThenInstallsAndRunsTask(t *testing.T) {
	artifactBytes := []byte("verified artifact bytes")
	sum := sha256.Sum256(artifactBytes)
	digest := hex.EncodeToString(sum[:])
	meta := writeMetadata(t, `{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip"},{"name":"SHASUMS256.txt","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/SHASUMS256.txt"}]}`)
	started := make(chan string, 2)
	release := make(chan struct{})
	c := command.Context{Exe: "uw", Fetch: func(_ context.Context, url string) ([]byte, error) {
		started <- url
		<-release
		if strings.HasSuffix(url, "SHASUMS256.txt") {
			return []byte(digest + "  bun-linux-x64.zip\n"), nil
		}
		return artifactBytes, nil
	}}
	var taskCalls []string
	installTask := task.Task{Name: "default login shell", Target: "zsh"}.WithRunner(func(_ context.Context, name string) (task.GuardResult, error) {
		taskCalls = append(taskCalls, name)
		if name == "guard" {
			return task.GuardMissing, nil
		}
		return task.GuardPresent, nil
	})
	c.Tasks = []task.Task{installTask}
	location := filepath.Join(t.TempDir(), "bun")

	type result struct {
		code   int
		stderr string
	}
	done := make(chan result, 1)
	go func() {
		code, _, stderr := dispatchWith(c, []string{"v2-install", meta, "bun-linux-x64.zip", location, "false"})
		done <- result{code: code, stderr: stderr}
	}()
	<-started
	<-started
	close(release)
	got := <-done

	if got.code != 0 {
		t.Fatalf("exit = %d, stderr = %q", got.code, got.stderr)
	}
	installed, err := os.ReadFile(filepath.Clean(location))
	if err != nil {
		t.Fatalf("artifact not installed: %v", err)
	}
	if !bytes.Equal(installed, artifactBytes) {
		t.Fatalf("installed bytes = %q", installed)
	}
	if len(taskCalls) != 2 || taskCalls[0] != "guard" || taskCalls[1] != "apply" {
		t.Fatalf("task calls = %v, want guard then apply", taskCalls)
	}
}

func TestV2InstallRejectsTamperedArtifact(t *testing.T) {
	meta := writeMetadata(t, `{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip","digest":"sha256:`+testDigest+`"}]}`)
	location := filepath.Join(t.TempDir(), "bun")
	c := command.Context{Exe: "uw", Fetch: func(context.Context, string) ([]byte, error) {
		return []byte("tampered"), nil
	}}
	code, _, stderr := dispatchWith(c, []string{"v2-install", meta, "bun-linux-x64.zip", location, "false"})
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stderr = %q", code, stderr)
	}
	if _, err := os.Stat(location); err == nil {
		t.Error("tampered artifact was installed")
	}
	if _, err := os.Stat(location + ".stage"); err == nil {
		t.Error("tampered artifact was staged")
	}
}

func logInstall(t *testing.T, path, line string) error {
	t.Helper()
	entry, err := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = entry.Close() }()
	_, err = fmt.Fprintln(entry, line)
	return err
}

func TestHelpListsDependencyCommand(t *testing.T) {
	exe := cliAt(t)

	code, stdout, stderr := invoke([]string{"help"}, exe, "")
	if code != 0 || stderr != "" {
		t.Fatalf("help exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "dependency install") {
		t.Errorf("help output missing dependency install: %q", stdout)
	}
}

func TestDependencyInstallRunsLeavesInGraphOrder(t *testing.T) {
	exe := cliAt(t)
	log := filepath.Join(t.TempDir(), "order")
	fsys := manifestFS(map[string]string{
		"data/application/obs-plugins/dependencies.json": `{"dependsOn":{"package":["unzip"],"application":["obs"]}}`,
		"data/application/obs/report.tsv":                "",
	})

	code, _, stderr := invokeWith([]string{"dependency", "install"}, exe, "", func(c *command.Context) {
		c.ManifestFS = fsys
		c.Install = func(_ context.Context, name string) error { return logInstall(t, log, name) }
		c.InstallApp = func(_ context.Context, name string) error {
			if name == "obs-plugins" {
				return logInstall(t, log, "plugins")
			}
			return logInstall(t, log, name)
		}
	})
	if code != 0 {
		t.Fatalf("dependency install exit = %d, stderr = %q", code, stderr)
	}
	got, err := os.ReadFile(filepath.Clean(log))
	if err != nil {
		t.Fatal(err)
	}
	if want := "unzip\nobs\nplugins\n"; string(got) != want {
		t.Fatalf("install order = %q, want %q", got, want)
	}
}

func TestDependencyInstallRegistersRepositoryBeforeApplication(t *testing.T) {
	exe := cliAt(t)
	log := filepath.Join(t.TempDir(), "order")
	fsys := manifestFS(map[string]string{
		"data/repository/flathub/dependencies.json":      `{"dependsOn":{"application":["flatpak"]}}`,
		"data/application/obs/dependencies.json":         `{"dependsOn":{"repository":["flathub"]}}`,
		"data/application/obs-plugins/dependencies.json": `{"dependsOn":{"application":["obs"]}}`,
		"data/application/flatpak/report.tsv":            "",
	})

	register := func(ctx context.Context, name string) error {
		if name != "flathub" {
			return fmt.Errorf("unexpected repository %s", name)
		}
		entry, err := os.OpenFile(filepath.Clean(log), os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer func() { _ = entry.Close() }()
		_, err = fmt.Fprintln(entry, "flathub:register")
		return err
	}
	code, _, stderr := invokeWith([]string{"dependency", "install"}, exe, "", func(c *command.Context) {
		c.ManifestFS = fsys
		c.Register = register
		c.InstallApp = func(_ context.Context, name string) error {
			if name == "obs-plugins" {
				name = "plugins"
			}
			entry, err := os.OpenFile(filepath.Clean(log), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return err
			}
			defer func() { _ = entry.Close() }()
			_, err = fmt.Fprintf(entry, "%s:install\n", name)
			return err
		}
	})
	if code != 0 {
		t.Fatalf("dependency install exit = %d, stderr = %q", code, stderr)
	}
	got, err := os.ReadFile(filepath.Clean(log))
	if err != nil {
		t.Fatal(err)
	}
	if want := "flatpak:install\nflathub:register\nobs:install\nplugins:install\n"; string(got) != want {
		t.Fatalf("install order = %q, want %q", got, want)
	}
}

func TestDependencyInstallFailsOnUnknownTarget(t *testing.T) {
	exe := cliAt(t)
	fsys := manifestFS(map[string]string{
		"data/application/bun/dependencies.json": `{"dependsOn":{"package":["missing"]}}`,
	})

	code, _, stderr := invokeWith([]string{"dependency", "install"}, exe, "", func(c *command.Context) {
		c.ManifestFS = fsys
	})
	if code == 0 {
		t.Fatal("dependency install accepted an unknown package")
	}
	if !strings.Contains(stderr, "missing") {
		t.Fatalf("stderr should name the missing package: %q", stderr)
	}
}

func TestRegisterCommandUsesInjectedRegistry(t *testing.T) {
	exe := cliAt(t)
	var got []string
	code, _, stderr := invokeWith([]string{"register", "flathub"}, exe, "", func(c *command.Context) {
		c.Register = func(_ context.Context, name string) error {
			got = append(got, name)
			return nil
		}
	})
	if code != 0 {
		t.Fatalf("register exit = %d, stderr = %q", code, stderr)
	}
	if !slices.Equal(got, []string{"flathub"}) {
		t.Errorf("registered=%v want=[flathub]", got)
	}
}

func TestRegisterCommandRejectsBadArguments(t *testing.T) {
	exe := cliAt(t)
	for _, args := range [][]string{{"register"}, {"register", "one", "two"}} {
		code, _, _ := invoke(args, exe, "")
		if code != 2 {
			t.Errorf("args=%v exit=%d want=2", args, code)
		}
	}
}

func TestPackageCommandUsesInjectedRegistry(t *testing.T) {
	exe := cliAt(t)
	var got []string
	code, _, stderr := invokeWith([]string{"package", "install", "unzip"}, exe, "", func(c *command.Context) {
		c.Install = func(_ context.Context, name string) error {
			got = append(got, name)
			return nil
		}
	})
	if code != 0 {
		t.Fatalf("package install exit = %d, stderr = %q", code, stderr)
	}
	if !slices.Equal(got, []string{"unzip"}) {
		t.Errorf("installed=%v want=[unzip]", got)
	}
}

func TestPackageCommandRejectsBadArguments(t *testing.T) {
	exe := cliAt(t)
	for _, args := range [][]string{
		{"package"}, {"package", "install"}, {"package", "register", "unzip"}, {"package", "install", "one", "two"},
	} {
		code, _, _ := invoke(args, exe, "")
		if code != 2 {
			t.Errorf("args=%v exit=%d want=2", args, code)
		}
	}
}

func TestTaskApplyUsesInjectedRegistry(t *testing.T) {
	exe := cliAt(t)
	tests := []struct {
		name      string
		args      []string
		wantName  string
		wantForce bool
		wantItems []string
	}{
		{
			name:     "plain apply",
			args:     []string{"task", "apply", "dotfiles"},
			wantName: "dotfiles",
		},
		{
			name:      "force with selected items",
			args:      []string{"task", "apply", "credential-sync", "--force", "KILO_API_KEY", "SOFA_API_KEY"},
			wantName:  "credential-sync",
			wantForce: true,
			wantItems: []string{"KILO_API_KEY", "SOFA_API_KEY"},
		},
		{
			name:      "short force flag",
			args:      []string{"task", "apply", "credential-sync", "-f"},
			wantName:  "credential-sync",
			wantForce: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotName string
			var gotForce bool
			var gotItems []string
			code, _, stderr := invokeWith(tc.args, exe, "", func(c *command.Context) {
				c.ApplyTask = func(_ context.Context, name string, force bool, items []string) error {
					gotName, gotForce, gotItems = name, force, items
					return nil
				}
			})
			if code != 0 || stderr != "" {
				t.Fatalf("exit=%d stderr=%q", code, stderr)
			}
			if gotName != tc.wantName || gotForce != tc.wantForce || !slices.Equal(gotItems, tc.wantItems) {
				t.Errorf("apply=(%q, %v, %v) want=(%q, %v, %v)",
					gotName, gotForce, gotItems, tc.wantName, tc.wantForce, tc.wantItems)
			}
		})
	}
}

func TestTaskGuardUsesInjectedRegistry(t *testing.T) {
	exe := cliAt(t)
	var gotName string
	code, stdout, stderr := invokeWith([]string{"task", "guard", "dotfiles"}, exe, "", func(c *command.Context) {
		c.GuardTask = func(_ context.Context, name string) (string, error) {
			gotName = name
			return "PRESENT\n", nil
		}
	})
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if gotName != "dotfiles" {
		t.Errorf("guard name=%q want dotfiles", gotName)
	}
	if stdout != "PRESENT\n" {
		t.Errorf("stdout=%q want PRESENT", stdout)
	}
}

func TestTaskCommandRejectsBadArguments(t *testing.T) {
	exe := cliAt(t)
	for _, args := range [][]string{
		{"task"},
		{"task", "apply"},
		{"task", "guard"},
		{"task", "guard", "one", "two"},
		{"task", "bogus", "dotfiles"},
		{"task", "apply", "credential-sync", "KILO_API_KEY"},
	} {
		code, _, _ := invoke(args, exe, "")
		if code != 2 {
			t.Errorf("args=%v exit=%d want=2", args, code)
		}
	}
}

func TestTaskApplyReportsUsageErrorWithStatusTwo(t *testing.T) {
	exe := cliAt(t)
	code, _, stderr := invokeWith([]string{"task", "apply", "credential-sync"}, exe, "", func(c *command.Context) {
		c.ApplyTask = func(context.Context, string, bool, []string) error {
			return fmt.Errorf("wrap: %w", capability.ErrTaskUsage)
		}
	})
	if code != 2 || !strings.Contains(stderr, "task usage") {
		t.Fatalf("exit=%d stderr=%q want status 2 and task usage", code, stderr)
	}
}

func TestTaskApplyReportsFailure(t *testing.T) {
	exe := cliAt(t)
	code, _, stderr := invokeWith([]string{"task", "apply", "dotfiles"}, exe, "", func(c *command.Context) {
		c.ApplyTask = func(context.Context, string, bool, []string) error {
			return errors.New("chezmoi failed")
		}
	})
	if code != 1 || !strings.Contains(stderr, "chezmoi failed") {
		t.Fatalf("exit=%d stderr=%q want status 1 and cause", code, stderr)
	}
}

func TestInstallSatisfiesDependenciesBeforeThePhase(t *testing.T) {
	exe := cliAt(t)
	log := filepath.Join(t.TempDir(), "order")
	fsys := manifestFS(map[string]string{
		"data/application/bun/dependencies.json": `{"dependsOn":{"package":["unzip"]}}`,
	})
	code, _, stderr := invokeWith([]string{"install"}, exe, "", func(c *command.Context) {
		c.ManifestFS = fsys
		c.Install = func(_ context.Context, name string) error {
			if name != "unzip" {
				return fmt.Errorf("unexpected package %s", name)
			}
			return logInstall(t, log, "dependency")
		}
		c.RunPhase = func(_ context.Context, _ string) int {
			// #nosec G304 -- test log path comes from a temporary directory
			file, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = file.Close() }()
			_, _ = fmt.Fprintf(file, "phase\n")
			return 0
		}
	})
	if code != 0 {
		t.Fatalf("install exit = %d, stderr = %q", code, stderr)
	}
	got, err := os.ReadFile(filepath.Clean(log))
	if err != nil {
		t.Fatal(err)
	}
	if want := "dependency\nphase\n"; string(got) != want {
		t.Fatalf("install order = %q, want %q", got, want)
	}
}

func TestAppCommandUsesInjectedHooks(t *testing.T) {
	exe := cliAt(t)
	var calls []string
	hooks := func(c *command.Context) {
		c.InstallApp = func(_ context.Context, name string) error {
			calls = append(calls, "install:"+name)
			return nil
		}
		c.VersionApp = func(_ context.Context, name string) (string, error) {
			calls = append(calls, "version:"+name)
			return "1.2.3", nil
		}
		c.ApplyApp = func(_ context.Context, name string) error {
			calls = append(calls, "apply:"+name)
			return nil
		}
		c.GuardApp = func(_ context.Context, name string) (string, error) {
			calls = append(calls, "guard:"+name)
			return "PRESENT\n", nil
		}
	}

	if code, _, stderr := invokeWith([]string{"app", "install", "curl"}, exe, "", hooks); code != 0 {
		t.Fatalf("app install exit=%d stderr=%q", code, stderr)
	}
	if code, stdout, stderr := invokeWith([]string{"app", "version", "curl"}, exe, "", hooks); code != 0 || stdout != "1.2.3\n" {
		t.Fatalf("app version exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if code, _, stderr := invokeWith([]string{"app", "apply", "zsh"}, exe, "", hooks); code != 0 {
		t.Fatalf("app apply exit=%d stderr=%q", code, stderr)
	}
	if code, stdout, stderr := invokeWith([]string{"app", "guard", "zsh"}, exe, "", hooks); code != 0 || stdout != "PRESENT\n" {
		t.Fatalf("app guard exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	want := []string{"install:curl", "version:curl", "apply:zsh", "guard:zsh"}
	if !slices.Equal(calls, want) {
		t.Errorf("calls=%v want=%v", calls, want)
	}
}

func TestAppCommandRejectsBadArguments(t *testing.T) {
	exe := cliAt(t)
	for _, args := range [][]string{
		{"app"},
		{"app", "install"},
		{"app", "install", "curl", "extra"},
		{"app", "bogus", "curl"},
	} {
		code, _, _ := invoke(args, exe, "")
		if code != 2 {
			t.Errorf("args=%v exit=%d want=2", args, code)
		}
	}
}
