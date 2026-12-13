package capability

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func okRun(Exec) (string, error) { return "", nil }

func failedRun(Exec) (string, error) { return "", errors.New("command failed") }

func lookupKey(secret secretSpec) string {
	return strings.Join([]string{"secret-tool", "lookup", "service", secret.service, "account", secret.account}, " ")
}

func presentKeys(specs ...secretSpec) map[string]func(Exec) (string, error) {
	script := make(map[string]func(Exec) (string, error), len(specs))
	for _, secret := range specs {
		script[lookupKey(secret)] = okRun
	}
	return script
}

func taskDepsFor(script map[string]func(Exec) (string, error), interactive bool, missingTools ...string) (TaskDeps, *[]Exec) {
	calls := new([]Exec)
	deps := TaskDeps{
		Run: func(_ context.Context, cmd Exec) (string, error) {
			*calls = append(*calls, cmd)
			key := strings.Join(cmd.Args, " ")
			run, ok := script[key]
			if !ok {
				return "", fmt.Errorf("unexpected command %q", key)
			}
			return run(cmd)
		},
		LookPath: func(name string) (string, error) {
			if slices.Contains(missingTools, name) {
				return "", errors.New("command not found")
			}
			return "/usr/bin/" + name, nil
		},
		Interactive: func(io.Reader) bool { return interactive },
	}
	return deps, calls
}

func taskTestRegistry(t *testing.T, deps TaskDeps, input string) (Registry, *bytes.Buffer) {
	t.Helper()
	out := new(bytes.Buffer)
	registry := New(t.TempDir()).WithOutput(out).WithInput(strings.NewReader(input)).WithTaskDeps(deps)
	return registry, out
}

func callKeys(calls []Exec) []string {
	keys := make([]string, 0, len(calls))
	for _, cmd := range calls {
		keys = append(keys, strings.Join(cmd.Args, " "))
	}
	return keys
}

func TestTaskGuardStates(t *testing.T) {
	t.Setenv("DOTFILES_DIR", "/checkout/dotfiles")
	tests := []struct {
		name        string
		task        string
		missingTool string
		script      map[string]func(Exec) (string, error)
		want        string
	}{
		{
			name:        "credential sync without secret-tool",
			task:        "credential-sync",
			missingTool: "secret-tool",
			want:        "NOT VERIFIABLE",
		},
		{
			name:   "credential sync with every entry present",
			task:   "credential-sync",
			script: presentKeys(secretsMap...),
			want:   "PRESENT",
		},
		{
			name:   "credential sync with one entry missing",
			task:   "credential-sync",
			script: presentKeys(secretsMap[:3]...),
			want:   "MISSING",
		},
		{
			name:        "dotfiles without chezmoi",
			task:        "dotfiles",
			missingTool: "chezmoi",
			want:        "NOT VERIFIABLE",
		},
		{
			name:   "dotfiles that verify",
			task:   "dotfiles",
			script: map[string]func(Exec) (string, error){"chezmoi verify --source /checkout/dotfiles": okRun},
			want:   "PRESENT",
		},
		{
			name:   "dotfiles that fail verification",
			task:   "dotfiles",
			script: map[string]func(Exec) (string, error){"chezmoi verify --source /checkout/dotfiles": failedRun},
			want:   "MISSING",
		},
		{
			name:        "git identity without git",
			task:        "git-identity",
			missingTool: "git",
			want:        "NOT VERIFIABLE",
		},
		{
			name: "git identity configured",
			task: "git-identity",
			script: map[string]func(Exec) (string, error){
				"git config --global --get user.name":  okRun,
				"git config --global --get user.email": okRun,
			},
			want: "PRESENT",
		},
		{
			name: "git identity missing email",
			task: "git-identity",
			script: map[string]func(Exec) (string, error){
				"git config --global --get user.name": okRun,
			},
			want: "MISSING",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			deps, _ := taskDepsFor(tc.script, false, tc.missingTool)
			registry, _ := taskTestRegistry(t, deps, "")
			got, err := registry.Guard(t.Context(), "task/"+tc.task, "task_guard")
			if err != nil {
				t.Fatalf("guard %s: %v", tc.task, err)
			}
			if want := tc.want + "\n"; got != want {
				t.Errorf("guard=%q want=%q", got, want)
			}
		})
	}
}

func TestApplyGuardsBeforeApplying(t *testing.T) {
	t.Setenv("DOTFILES_DIR", "/checkout/dotfiles")
	tests := []struct {
		name   string
		task   string
		script map[string]func(Exec) (string, error)
		want   string
	}{
		{
			name:   "credential sync",
			task:   "credential-sync",
			script: presentKeys(secretsMap...),
			want:   "skip: all 4 secret(s) present in keyring\n",
		},
		{
			name:   "dotfiles",
			task:   "dotfiles",
			script: map[string]func(Exec) (string, error){"chezmoi verify --source /checkout/dotfiles": okRun},
		},
		{
			name: "git identity",
			task: "git-identity",
			script: map[string]func(Exec) (string, error){
				"git config --global --get user.name":  okRun,
				"git config --global --get user.email": okRun,
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			deps, calls := taskDepsFor(tc.script, false)
			registry, out := taskTestRegistry(t, deps, "")
			if err := registry.Apply(t.Context(), tc.task, false); err != nil {
				t.Fatalf("apply %s: %v", tc.task, err)
			}
			for _, cmd := range *calls {
				if strings.Contains(strings.Join(cmd.Args, " "), "apply") ||
					strings.Contains(strings.Join(cmd.Args, " "), "bw ") {
					t.Errorf("apply ran after a present guard: %v", cmd.Args)
				}
			}
			if out.String() != tc.want {
				t.Errorf("output=%q want=%q", out.String(), tc.want)
			}
		})
	}
}

func rotationScript(status string, syncErr, getErr bool) map[string]func(Exec) (string, error) {
	script := presentKeys(secretsMap...)
	script["bw status"] = func(Exec) (string, error) { return status, nil }
	script["bw login"] = okRun
	script["bw unlock --raw"] = func(Exec) (string, error) { return "sess-123\n", nil }
	script["bw sync"] = func(Exec) (string, error) {
		if syncErr {
			return "", errors.New("sync failed")
		}
		return "", nil
	}
	script["bw get password KILO_API_KEY"] = func(Exec) (string, error) {
		if getErr {
			return "", errors.New("not found")
		}
		return "new-value", nil
	}
	script["secret-tool store --label KILO_API_KEY service kilo account api-key"] = okRun
	script["bw lock"] = okRun
	return script
}

func TestCredentialSyncApply(t *testing.T) {
	tests := []struct {
		name        string
		force       bool
		items       []string
		interactive bool
		script      map[string]func(Exec) (string, error)
		wantOutput  []string
		wantCalls   []string
		wantErr     string
	}{
		{
			name:       "non-interactive run reports what is pending",
			script:     presentKeys(secretsMap[:3]...),
			wantOutput: []string{"pending: 1 secret(s) missing from keyring", "  SOFA_API_KEY sofa api-key"},
			wantCalls: []string{
				lookupKey(secretsMap[0]), lookupKey(secretsMap[1]),
				lookupKey(secretsMap[2]), lookupKey(secretsMap[3]),
				lookupKey(secretsMap[0]), lookupKey(secretsMap[1]),
				lookupKey(secretsMap[2]), lookupKey(secretsMap[3]),
			},
		},
		{
			name:    "an item without force is a usage error",
			items:   []string{"KILO_API_KEY"},
			wantErr: "task usage",
		},
		{
			name:    "an unknown item fails before touching the vault",
			force:   true,
			items:   []string{"bogus"},
			wantErr: "unknown secret: bogus",
		},
		{
			name:        "force re-syncs only the named item",
			force:       true,
			items:       []string{"KILO_API_KEY"},
			interactive: true,
			script:      rotationScript(`{"status":"unlocked"}`, false, false),
			wantOutput:  []string{"synced: KILO_API_KEY"},
			wantCalls: []string{
				lookupKey(secretsMap[1]), "bw status", "bw unlock --raw", "bw sync",
				"bw get password KILO_API_KEY",
				"secret-tool store --label KILO_API_KEY service kilo account api-key", "bw lock",
			},
		},
		{
			name:        "a logged-out vault logs in before unlocking",
			force:       true,
			items:       []string{"KILO_API_KEY"},
			interactive: true,
			script:      rotationScript(`{"status":"unauthenticated"}`, false, false),
			wantOutput:  []string{"vault: not logged in", "synced: KILO_API_KEY"},
			wantCalls: []string{
				lookupKey(secretsMap[1]), "bw status", "bw login", "bw unlock --raw", "bw sync",
				"bw get password KILO_API_KEY",
				"secret-tool store --label KILO_API_KEY service kilo account api-key", "bw lock",
			},
		},
		{
			name:        "a failed sync stores nothing and locks the vault",
			force:       true,
			items:       []string{"KILO_API_KEY"},
			interactive: true,
			script:      rotationScript(`{"status":"unlocked"}`, true, false),
			wantErr:     "could not sync vault; keyring left untouched",
			wantCalls: []string{
				lookupKey(secretsMap[1]), "bw status", "bw unlock --raw", "bw sync", "bw lock",
			},
		},
		{
			name:        "a missing vault item leaves the keyring untouched",
			force:       true,
			items:       []string{"KILO_API_KEY"},
			interactive: true,
			script:      rotationScript(`{"status":"unlocked"}`, false, true),
			wantOutput:  []string{"error: could not sync KILO_API_KEY (missing item?)"},
			wantErr:     "read KILO_API_KEY",
			wantCalls: []string{
				lookupKey(secretsMap[1]), "bw status", "bw unlock --raw", "bw sync",
				"bw get password KILO_API_KEY", "bw lock",
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			deps, calls := taskDepsFor(tc.script, tc.interactive)
			registry, out := taskTestRegistry(t, deps, "")
			err := registry.Apply(t.Context(), "credential-sync", tc.force, tc.items...)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("apply: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error=%v want=%q", err, tc.wantErr)
			}
			for _, want := range tc.wantOutput {
				if !strings.Contains(out.String(), want) {
					t.Errorf("output=%q missing %q", out.String(), want)
				}
			}
			if tc.wantCalls != nil {
				if got := callKeys(*calls); !slices.Equal(got, tc.wantCalls) {
					t.Errorf("calls=%v want=%v", got, tc.wantCalls)
				}
			}
		})
	}
}

func TestCredentialSyncKeepsSessionOutOfArguments(t *testing.T) {
	deps, calls := taskDepsFor(rotationScript(`{"status":"unlocked"}`, false, false), true)
	registry, _ := taskTestRegistry(t, deps, "")
	if err := registry.Apply(t.Context(), "credential-sync", true, "KILO_API_KEY"); err != nil {
		t.Fatalf("apply: %v", err)
	}
	for _, cmd := range *calls {
		for _, arg := range cmd.Args {
			if arg == "sess-123" || strings.Contains(arg, "new-value") {
				t.Errorf("secret or session exposed in arguments: %v", cmd.Args)
			}
		}
	}
	for _, cmd := range *calls {
		key := strings.Join(cmd.Args, " ")
		if key == "bw sync" || strings.HasPrefix(key, "bw get ") ||
			strings.HasPrefix(key, "secret-tool store") || key == "bw lock" {
			if !slices.Contains(cmd.Env, "BW_SESSION=sess-123") {
				t.Errorf("%s missing BW_SESSION env: %v", key, cmd.Env)
			}
		}
		if strings.HasPrefix(key, "secret-tool store") && cmd.Stdin != "new-value" {
			t.Errorf("store stdin=%q want the vault value", cmd.Stdin)
		}
	}
}

func TestDotfilesApplyUsesForceAndSource(t *testing.T) {
	t.Setenv("DOTFILES_DIR", "/checkout/dotfiles")
	want := dotfilesApplyExec("/checkout/dotfiles")
	deps, calls := taskDepsFor(map[string]func(Exec) (string, error){
		"chezmoi verify --source /checkout/dotfiles": failedRun,
		strings.Join(want.Args, " "):                 okRun,
	}, false)
	registry, _ := taskTestRegistry(t, deps, "")
	if err := registry.Apply(t.Context(), "dotfiles", false); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(*calls) != 2 {
		t.Fatalf("calls=%v want a guard and an apply", callKeys(*calls))
	}
	if got := (*calls)[1]; !slices.Equal(got.Args, want.Args) {
		t.Errorf("apply args=%v want=%v", got.Args, want.Args)
	}
}

func TestGitIdentityApply(t *testing.T) {
	tests := []struct {
		name     string
		envName  string
		envEmail string
		input    string
		existing string
		wantFile string
		wantOut  string
	}{
		{
			name:     "values come from the environment",
			envName:  "Ada",
			envEmail: "ada@example.com",
			wantFile: "[data]\n\tname = \"Ada\"\n\temail = \"ada@example.com\"\n",
		},
		{
			name:     "missing values are prompted for",
			input:    "Grace\ngrace@example.com\n",
			wantFile: "[data]\n\tname = \"Grace\"\n\temail = \"grace@example.com\"\n",
			wantOut:  "Git name: Git email: ",
		},
		{
			name:     "quotes in values are escaped",
			envName:  `A "B"`,
			envEmail: "ada@example.com",
			wantFile: "[data]\n\tname = \"A \\\"B\\\"\"\n\temail = \"ada@example.com\"\n",
		},
		{
			name:     "an existing config is left alone",
			existing: "[data]\n\tname = \"Old\"\n",
			wantFile: "[data]\n\tname = \"Old\"\n",
			wantOut:  "skip: git identity already configured\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("CHEZMOI_NAME", tc.envName)
			t.Setenv("CHEZMOI_EMAIL", tc.envEmail)
			path := filepath.Join(os.Getenv("HOME"), ".config", "chezmoi", "chezmoi.toml")
			if tc.existing != "" {
				// #nosec G703 -- fixture path lives inside t.TempDir()
				if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
					t.Fatal(err)
				}
				// #nosec G703 -- fixture path lives inside t.TempDir()
				if err := os.WriteFile(path, []byte(tc.existing), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			deps, _ := taskDepsFor(map[string]func(Exec) (string, error){
				"git config --global --get user.name": failedRun,
			}, false)
			registry, out := taskTestRegistry(t, deps, tc.input)
			if err := registry.Apply(t.Context(), "git-identity", false); err != nil {
				t.Fatalf("apply: %v", err)
			}
			// #nosec G703, G304 -- fixture path lives inside t.TempDir()
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read config: %v", err)
			}
			if string(got) != tc.wantFile {
				t.Errorf("config=%q want=%q", got, tc.wantFile)
			}
			if out.String() != tc.wantOut {
				t.Errorf("output=%q want=%q", out.String(), tc.wantOut)
			}
		})
	}
}

func TestApplyRejectsUnknownTask(t *testing.T) {
	deps, _ := taskDepsFor(nil, false)
	registry, _ := taskTestRegistry(t, deps, "")
	if err := registry.Apply(t.Context(), "bogus", false); !errors.Is(err, ErrUnknownTask) {
		t.Errorf("error=%v want %v", err, ErrUnknownTask)
	}
}

func ExampleRegistry_Apply() {
	var out bytes.Buffer
	deps, _ := taskDepsFor(presentKeys(secretsMap...), false)
	registry := New("/checkout").WithOutput(&out).WithInput(strings.NewReader("")).WithTaskDeps(deps)
	if err := registry.Apply(context.Background(), "credential-sync", false); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(out.String())
	// Output: skip: all 4 secret(s) present in keyring
}
