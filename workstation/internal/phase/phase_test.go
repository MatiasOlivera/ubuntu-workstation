package phase

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
)

func testConfig(t *testing.T, calls *recordingCalls) (Config, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var out, errOut bytes.Buffer
	c := Config{
		Root:      t.TempDir(),
		StateDir:  t.TempDir(),
		MachineID: "test-machine",
		Out:       &out,
		ErrOut:    &errOut,
		Register: func(_ context.Context, name string) error {
			calls.add("register:" + name)
			return nil
		},
		InstallPackage: func(_ context.Context, name string) error {
			calls.add("package:" + name)
			return nil
		},
		InstallApp: func(_ context.Context, name string) error {
			calls.add("app:" + name)
			return nil
		},
		ApplyApp: func(_ context.Context, name string) error {
			calls.add("apply-app:" + name)
			return nil
		},
		ApplyTask: func(_ context.Context, name string, _ []string) error {
			calls.add("task:" + name)
			return nil
		},
		Run: func(_ context.Context, args ...string) error {
			calls.add("run:" + strings.Join(args, " "))
			return nil
		},
		Capture: func(context.Context, ...string) (string, error) { return "", nil },
		Report: func(context.Context) error {
			calls.add("report")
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
	calls := &recordingCalls{}
	c, _, _ := testConfig(t, calls)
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
	if got := calls.snapshot(); len(got) == 0 || got[len(got)-1] != "report" {
		t.Errorf("last call = %q, want report", got)
	}
}

func TestPostInstallStepOrder(t *testing.T) {
	t.Setenv("SKIP_UPGRADE", "1")
	calls := &recordingCalls{}
	c, _, _ := testConfig(t, calls)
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
			calls := &recordingCalls{}
			c, _, errOut := testConfig(t, calls)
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
	calls := &recordingCalls{}
	c, _, _ := testConfig(t, calls)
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

func TestPhaseProgressResume(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T)
	}{
		{
			name: "fresh install runs all steps and report",
			run: func(t *testing.T) {
				ran := &recordingCalls{}
				c, _, _ := testConfig(t, ran)
				steps := []Step{
					{Label: "step_a", Run: func(context.Context) error { ran.add("step_a"); return nil }},
					{Label: "report", Run: func(context.Context) error { ran.add("report"); return nil }},
				}
				if code := Run(t.Context(), "install", c, steps); code != 0 {
					t.Fatalf("exit = %d, want 0", code)
				}
				want := []string{"step_a", "report"}
				if !reflect.DeepEqual(ran.snapshot(), want) {
					t.Errorf("ran = %v, want %v", ran.snapshot(), want)
				}
			},
		},
		{
			name: "resume after failure skips succeeded steps and retries failed",
			run: func(t *testing.T) {
				stateDir := t.TempDir()
				failB := true
				ran1 := &recordingCalls{}
				c1, _, _ := testConfig(t, ran1)
				c1.StateDir = stateDir
				mkSteps := func(ran *recordingCalls) []Step {
					return []Step{
						{Label: "step_a", Run: func(context.Context) error { ran.add("step_a"); return nil }},
						{Label: "step_b", Run: func(context.Context) error {
							ran.add("step_b")
							if failB {
								return errors.New("boom")
							}
							return nil
						}},
						{Label: "step_c", Run: func(context.Context) error { ran.add("step_c"); return nil }},
						{Label: "report", Run: func(context.Context) error { ran.add("report"); return nil }},
					}
				}
				if code := Run(t.Context(), "install", c1, mkSteps(ran1)); code != 1 {
					t.Fatalf("run 1 exit = %d, want 1", code)
				}

				failB = false
				ran2 := &recordingCalls{}
				c2, _, _ := testConfig(t, ran2)
				c2.StateDir = stateDir
				if code := Run(t.Context(), "install", c2, mkSteps(ran2)); code != 0 {
					t.Fatalf("run 2 exit = %d, want 0", code)
				}
				want := []string{"step_b", "report"}
				if !reflect.DeepEqual(ran2.snapshot(), want) {
					t.Errorf("run 2 ran = %v, want %v", ran2.snapshot(), want)
				}
			},
		},
		{
			name: "converged rerun skips completed work but runs report and register_flathub",
			run: func(t *testing.T) {
				t.Setenv("FLATHUB_AVAILABLE", "")
				stateDir := t.TempDir()
				mkSteps := func(ran *recordingCalls, c Config) []Step {
					return []Step{
						c.flathubStep(),
						{Label: "step_a", Run: func(context.Context) error { ran.add("step_a"); return nil }},
						{Label: "report", Run: func(context.Context) error { ran.add("report"); return nil }},
					}
				}
				ran1 := &recordingCalls{}
				c1, _, _ := testConfig(t, ran1)
				c1.StateDir = stateDir
				if code := Run(t.Context(), "install", c1, mkSteps(ran1, c1)); code != 0 {
					t.Fatalf("run 1 exit = %d", code)
				}

				t.Setenv("FLATHUB_AVAILABLE", "")
				ran2 := &recordingCalls{}
				c2, out2, _ := testConfig(t, ran2)
				c2.StateDir = stateDir
				if code := Run(t.Context(), "install", c2, mkSteps(ran2, c2)); code != 0 {
					t.Fatalf("run 2 exit = %d", code)
				}
				want := []string{"register:flathub", "report"}
				if !reflect.DeepEqual(ran2.snapshot(), want) {
					t.Errorf("run 2 ran = %v, want %v", ran2.snapshot(), want)
				}
				if got := os.Getenv("FLATHUB_AVAILABLE"); got != "1" {
					t.Errorf("FLATHUB_AVAILABLE = %q, want 1", got)
				}
				if !strings.Contains(out2.String(), "step_a") {
					t.Errorf("timing output missing skipped step_a: %q", out2.String())
				}
			},
		},
		{
			name: "machine ID change invalidates prior progress",
			run: func(t *testing.T) {
				t.Setenv("XDG_STATE_HOME", t.TempDir())
				ran1 := &recordingCalls{}
				c1, _, _ := testConfig(t, ran1)
				c1.StateDir = ""
				c1.MachineID = "machine-one"
				steps1 := []Step{
					{Label: "step_a", Run: func(context.Context) error { ran1.add("step_a"); return nil }},
				}
				if code := Run(t.Context(), "install", c1, steps1); code != 0 {
					t.Fatalf("run 1 exit = %d", code)
				}

				ran2 := &recordingCalls{}
				c2, _, _ := testConfig(t, ran2)
				c2.StateDir = ""
				c2.MachineID = "machine-two"
				steps2 := []Step{
					{Label: "step_a", Run: func(context.Context) error { ran2.add("step_a"); return nil }},
				}
				if code := Run(t.Context(), "install", c2, steps2); code != 0 {
					t.Fatalf("run 2 exit = %d", code)
				}
				if !reflect.DeepEqual(ran2.snapshot(), []string{"step_a"}) {
					t.Errorf("run 2 ran = %v, want [step_a]", ran2.snapshot())
				}
			},
		},
		{
			name: "UW_RESET_STEPS=1 forces full rerun without erasing history",
			run: func(t *testing.T) {
				stateDir := t.TempDir()
				ran1 := &recordingCalls{}
				c1, _, _ := testConfig(t, ran1)
				c1.StateDir = stateDir
				if code := Run(t.Context(), "install", c1, []Step{
					{Label: "step_a", Run: func(context.Context) error { ran1.add("step_a"); return nil }},
				}); code != 0 {
					t.Fatalf("run 1 exit = %d", code)
				}

				t.Setenv("UW_RESET_STEPS", "1")
				ran2 := &recordingCalls{}
				c2, _, _ := testConfig(t, ran2)
				c2.StateDir = stateDir
				if code := Run(t.Context(), "install", c2, []Step{
					{Label: "step_a", Run: func(context.Context) error { ran2.add("step_a"); return nil }},
				}); code != 0 {
					t.Fatalf("run 2 exit = %d", code)
				}
				if !reflect.DeepEqual(ran2.snapshot(), []string{"step_a"}) {
					t.Errorf("run 2 ran = %v, want [step_a]", ran2.snapshot())
				}

				db, err := sql.Open("sqlite", filepath.Join(stateDir, "state.db"))
				if err != nil {
					t.Fatalf("open db: %v", err)
				}
				defer func() { _ = db.Close() }()
				var runs int
				if err := db.QueryRowContext(t.Context(), `SELECT COUNT(DISTINCT run_id) FROM phase_run`).Scan(&runs); err != nil {
					t.Fatalf("count runs: %v", err)
				}
				if runs != 2 {
					t.Errorf("distinct runs = %d, want 2", runs)
				}
			},
		},
		{
			name: "advisory failure is not recorded as complete",
			run: func(t *testing.T) {
				stateDir := t.TempDir()
				failAdv := true
				ran1 := &recordingCalls{}
				c1, _, _ := testConfig(t, ran1)
				c1.StateDir = stateDir
				mkSteps := func(ran *recordingCalls) []Step {
					return []Step{
						{Label: "adv", Advisory: true, Run: func(context.Context) error {
							ran.add("adv")
							if failAdv {
								return errors.New("adv err")
							}
							return nil
						}},
					}
				}
				if code := Run(t.Context(), "install", c1, mkSteps(ran1)); code != 0 {
					t.Fatalf("run 1 exit = %d, want 0", code)
				}

				failAdv = false
				ran2 := &recordingCalls{}
				c2, _, _ := testConfig(t, ran2)
				c2.StateDir = stateDir
				if code := Run(t.Context(), "install", c2, mkSteps(ran2)); code != 0 {
					t.Fatalf("run 2 exit = %d, want 0", code)
				}
				if !reflect.DeepEqual(ran2.snapshot(), []string{"adv"}) {
					t.Errorf("run 2 ran = %v, want [adv]", ran2.snapshot())
				}
			},
		},
		{
			name: "storage unavailable warns and continues without failing step",
			run: func(t *testing.T) {
				blocker := filepath.Join(t.TempDir(), "not-a-dir")
				if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
				ran := &recordingCalls{}
				c, _, errOut := testConfig(t, ran)
				c.StateDir = blocker
				if code := Run(t.Context(), "install", c, []Step{
					{Label: "step_a", Run: func(context.Context) error { ran.add("step_a"); return nil }},
				}); code != 0 {
					t.Fatalf("exit = %d, want 0", code)
				}
				if !reflect.DeepEqual(ran.snapshot(), []string{"step_a"}) {
					t.Errorf("ran = %v, want [step_a]", ran.snapshot())
				}
				if errOut.Len() == 0 {
					t.Errorf("expected diagnostic warning on ErrOut, got empty")
				}
			},
		},
		{
			name: "distinct run_id and per-step outcomes persisted in 4-table schema",
			run: func(t *testing.T) {
				stateDir := t.TempDir()
				ran1 := &recordingCalls{}
				c1, _, _ := testConfig(t, ran1)
				c1.StateDir = stateDir
				steps := []Step{
					{Label: "step_a", Run: func(context.Context) error { return nil }},
				}
				if code := Run(t.Context(), "install", c1, steps); code != 0 {
					t.Fatalf("run 1 exit = %d", code)
				}
				if code := Run(t.Context(), "install", c1, steps); code != 0 {
					t.Fatalf("run 2 exit = %d", code)
				}

				db, err := sql.Open("sqlite", filepath.Join(stateDir, "state.db"))
				if err != nil {
					t.Fatalf("open db: %v", err)
				}
				defer func() { _ = db.Close() }()

				var phases, stepRows, runs, okResults, skippedResults int
				if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM phase`).Scan(&phases); err != nil {
					t.Fatalf("query phase: %v", err)
				}
				if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM step`).Scan(&stepRows); err != nil {
					t.Fatalf("query step: %v", err)
				}
				if err := db.QueryRowContext(t.Context(), `SELECT COUNT(DISTINCT run_id) FROM phase_run`).Scan(&runs); err != nil {
					t.Fatalf("query phase_run: %v", err)
				}
				if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM step_result WHERE status = 'ok'`).Scan(&okResults); err != nil {
					t.Fatalf("query ok step_result: %v", err)
				}
				if err := db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM step_result WHERE status = 'skipped'`).Scan(&skippedResults); err != nil {
					t.Fatalf("query skipped step_result: %v", err)
				}
				if phases != 1 || stepRows != 1 || runs != 2 || okResults != 1 || skippedResults != 1 {
					t.Errorf("counts = (phases=%d, steps=%d, runs=%d, ok=%d, skipped=%d), want (1, 1, 2, 1, 1)",
						phases, stepRows, runs, okResults, skippedResults)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, tc.run)
	}
}

func TestPrintProgress(t *testing.T) {
	stateDir := t.TempDir()
	c := Config{StateDir: stateDir}

	var empty bytes.Buffer
	if err := PrintProgress(t.Context(), c, "", &empty); err != nil {
		t.Fatalf("empty PrintProgress: %v", err)
	}
	if !strings.Contains(empty.String(), "no progress recorded yet") {
		t.Errorf("empty output = %q", empty.String())
	}

	ran := &recordingCalls{}
	rc, _, _ := testConfig(t, ran)
	rc.StateDir = stateDir
	if code := Run(t.Context(), "install", rc, []Step{{Label: "step_a"}}); code != 0 {
		t.Fatalf("run exit = %d", code)
	}

	var summary bytes.Buffer
	if err := PrintProgress(t.Context(), c, "", &summary); err != nil {
		t.Fatalf("summary PrintProgress: %v", err)
	}
	for _, want := range []string{"| install | ok |", "| install | step_a | ok |"} {
		if !strings.Contains(summary.String(), want) {
			t.Errorf("summary missing %q:\n%s", want, summary.String())
		}
	}

	dbPath, err := StateDBPath(c)
	if err != nil {
		t.Fatalf("StateDBPath: %v", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = db.Close() }()
	var runID string
	if err := db.QueryRowContext(t.Context(), `SELECT run_id FROM phase_run LIMIT 1`).Scan(&runID); err != nil {
		t.Fatalf("query run_id: %v", err)
	}

	var detail bytes.Buffer
	if err := PrintProgress(t.Context(), c, runID, &detail); err != nil {
		t.Fatalf("detail PrintProgress: %v", err)
	}
	for _, want := range []string{"Run: " + runID + " (install)", "| step_a | ok |"} {
		if !strings.Contains(detail.String(), want) {
			t.Errorf("detail missing %q:\n%s", want, detail.String())
		}
	}
}

func TestStepRunnerLinksChildSpansToStep(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBSERVABILITY_RECORD_DIR", dir)
	t.Setenv("OBSERVABILITY_RUN_ID", "test-run")
	calls := &recordingCalls{}
	c, _, _ := testConfig(t, calls)
	steps := []Step{{
		Label: "install_uv",
		Run: func(ctx context.Context) error {
			_, err := observability.ObserveFetch(ctx, "http", "https://example.invalid/uv.tar.gz", func() ([]byte, error) {
				return []byte("uv"), nil
			})
			return err
		},
	}}
	if code := Run(t.Context(), "install.sh", c, steps); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	// #nosec G304 -- record dir is a temporary test directory
	raw, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("read spans: %v", err)
	}
	var stepID, childParent string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var s struct {
			SpanID       string `json:"span_id"`
			ParentSpanID string `json:"parent_span_id"`
			Kind         string `json:"kind"`
		}
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if s.Kind == "step" {
			stepID = s.SpanID
		}
		if s.Kind == "download" {
			childParent = s.ParentSpanID
		}
	}
	if stepID == "" || childParent != stepID {
		t.Fatalf("child parent_span_id = %q, step span_id = %q\n%s", childParent, stepID, raw)
	}
}

type recordingCalls struct {
	mu    sync.Mutex
	calls []string
}

func (r *recordingCalls) add(call string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
}

func (r *recordingCalls) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

func TestWaveExecution(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, c Config, out, errOut *bytes.Buffer, calls *recordingCalls) int
	}{
		{
			name: "independent steps overlap",
			run: func(t *testing.T, c Config, _, _ *bytes.Buffer, _ *recordingCalls) int {
				arrived := make(chan string, 2)
				wait := func(label string) func(context.Context) error {
					return func(ctx context.Context) error {
						arrived <- label
						seen := []string{label}
						for len(seen) < 2 {
							select {
							case other := <-arrived:
								seen = append(seen, other)
							case <-ctx.Done():
								return ctx.Err()
							case <-time.After(time.Second):
								return errors.New("steps did not overlap")
							}
						}
						return nil
					}
				}
				steps := []Step{
					{Label: "install_a", Run: wait("install_a")},
					{Label: "install_b", Run: wait("install_b")},
				}
				return Run(t.Context(), "install", c, steps)
			},
		},
		{
			name: "concurrent steps are capped at four",
			run: func(t *testing.T, c Config, _, _ *bytes.Buffer, calls *recordingCalls) int {
				var active, max atomic.Int32
				steps := make([]Step, 6)
				for i := range steps {
					label := fmt.Sprintf("install_%d", i)
					steps[i] = Step{Label: label, Run: func(context.Context) error {
						current := active.Add(1)
						for {
							seen := max.Load()
							if current <= seen || max.CompareAndSwap(seen, current) {
								break
							}
						}
						time.Sleep(15 * time.Millisecond)
						calls.add(label)
						active.Add(-1)
						return nil
					}}
				}
				code := Run(t.Context(), "install", c, steps)
				if got := max.Load(); got != 4 {
					t.Errorf("max concurrent steps = %d, want 4", got)
				}
				if got := len(calls.snapshot()); got != 6 {
					t.Errorf("completed steps = %d, want 6", got)
				}
				return code
			},
		},
		{
			name: "barrier waits for the wave",
			run: func(t *testing.T, c Config, _, _ *bytes.Buffer, calls *recordingCalls) int {
				doneA := make(chan struct{})
				steps := []Step{
					{Label: "install_a", Run: func(context.Context) error {
						time.Sleep(20 * time.Millisecond)
						calls.add("a")
						close(doneA)
						return nil
					}},
					{Label: "apt_update", Barrier: true, Run: func(context.Context) error {
						select {
						case <-doneA:
							calls.add("barrier")
							return nil
						default:
							return errors.New("barrier ran before the wave finished")
						}
					}},
					{Label: "install_c", Run: func(context.Context) error {
						calls.add("c")
						return nil
					}},
				}
				return Run(t.Context(), "install", c, steps)
			},
		},
		{
			name: "After waits for its dependency",
			run: func(t *testing.T, c Config, _, _ *bytes.Buffer, calls *recordingCalls) int {
				doneA := make(chan struct{})
				steps := []Step{
					{Label: "install_a", Run: func(context.Context) error {
						time.Sleep(20 * time.Millisecond)
						calls.add("a")
						close(doneA)
						return nil
					}},
					{Label: "apply_a", After: "install_a", Run: func(context.Context) error {
						select {
						case <-doneA:
							calls.add("apply")
							return nil
						default:
							return errors.New("apply ran before install")
						}
					}},
				}
				return Run(t.Context(), "install", c, steps)
			},
		},
		{
			name: "collect all failures and ignore advisory",
			run: func(t *testing.T, c Config, _, errOut *bytes.Buffer, calls *recordingCalls) int {
				steps := []Step{
					{Label: "first", Run: func(context.Context) error { return errors.New("boom") }},
					{Label: "advisory", Advisory: true, Run: func(context.Context) error { return errors.New("boom") }},
					{Label: "third", Run: func(context.Context) error { calls.add("third"); return nil }},
				}
				code := Run(t.Context(), "install", c, steps)
				if got := errOut.String(); !strings.Contains(got, "1 step(s) failed") || !strings.Contains(got, "FAILED: first (status 1)") {
					t.Errorf("diagnostics = %q, want failed step and 1 step(s) failed", got)
				}
				if !reflect.DeepEqual(calls.snapshot(), []string{"third"}) {
					t.Errorf("completed steps = %q, want [third]", calls.snapshot())
				}
				return code
			},
		},
		{
			name: "fail fast cancels remaining steps",
			run: func(t *testing.T, c Config, _, _ *bytes.Buffer, calls *recordingCalls) int {
				c.FailFast = true
				started := make(chan struct{})
				steps := []Step{
					{Label: "first", Run: func(context.Context) error {
						calls.add("first")
						close(started)
						return errors.New("boom")
					}},
					{Label: "second", Run: func(ctx context.Context) error {
						select {
						case <-started:
							return errors.New("second ran after fail fast")
						case <-ctx.Done():
							return ctx.Err()
						}
					}},
				}
				return Run(t.Context(), "install", c, steps)
			},
		},
		{
			name: "console omits per-step timing lines",
			run: func(t *testing.T, c Config, out, _ *bytes.Buffer, _ *recordingCalls) int {
				steps := []Step{{Label: "install_a"}, {Label: "install_b"}}
				code := Run(t.Context(), "install", c, steps)
				got := out.String()
				if strings.Contains(got, "[+") {
					t.Errorf("output = %q, want no [+Ns] timing line", got)
				}
				if !strings.Contains(got, "install_a") || !strings.Contains(got, "install_b") {
					t.Errorf("output = %q, want both step labels", got)
				}
				return code
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := &recordingCalls{}
			c, out, errOut := testConfig(t, &recordingCalls{})
			t.Setenv("OBSERVABILITY_RECORD_DIR", "")
			want := 0
			if tc.name == "collect all failures and ignore advisory" || tc.name == "fail fast cancels remaining steps" {
				want = 1
			}
			if code := tc.run(t, c, out, errOut, calls); code != want {
				t.Errorf("exit = %d, want %d (errOut=%q)", code, want, errOut.String())
			}
		})
	}
}

func TestWaveProgressResume(t *testing.T) {
	calls := &recordingCalls{}
	c, _, errOut := testConfig(t, &recordingCalls{})
	steps := []Step{
		{Label: "install_a", Run: func(context.Context) error { calls.add("a"); return nil }},
		{Label: "install_b", Run: func(context.Context) error { return errors.New("boom") }},
	}
	if code := Run(t.Context(), "install", c, steps); code != 1 {
		t.Fatalf("first run exit = %d, want 1", code)
	}
	calls = &recordingCalls{}
	c2, _, errOut2 := testConfig(t, &recordingCalls{})
	c2.StateDir = c.StateDir
	steps[1].Run = func(context.Context) error { calls.add("b"); return nil }
	if code := Run(t.Context(), "install", c2, steps); code != 0 {
		t.Fatalf("resume exit = %d, want 0 (errOut=%q)", code, errOut2.String())
	}
	if got := errOut.String() + errOut2.String(); strings.Contains(got, "warning: progress") {
		t.Errorf("progress warnings = %q, want none", got)
	}
	if got := calls.snapshot(); !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("resumed calls = %q, want [b]", got)
	}
}

func TestWaveSpans(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBSERVABILITY_RECORD_DIR", dir)
	t.Setenv("OBSERVABILITY_RUN_ID", "wave-run")
	calls := &recordingCalls{}
	c, _, _ := testConfig(t, &recordingCalls{})
	steps := []Step{
		{Label: "install_a", Run: func(context.Context) error { calls.add("a"); return nil }},
		{Label: "install_b", Run: func(context.Context) error { calls.add("b"); return nil }},
	}
	if code := Run(t.Context(), "install", c, steps); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	// #nosec G304 -- record dir is a temporary test directory
	raw, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("read spans.jsonl: %v", err)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var span struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		}
		if err := json.Unmarshal([]byte(line), &span); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if span.Kind == "step" {
			seen[span.Name] = true
		}
	}
	for _, want := range []string{"install_a", "install_b"} {
		if !seen[want] {
			t.Errorf("spans missing step %q", want)
		}
	}
}

func TestResourceLocker(t *testing.T) {
	tests := []struct {
		name string
		run  func(t *testing.T, locker *ResourceLocker)
	}{
		{
			name: "one holder per resource",
			run: func(t *testing.T, locker *ResourceLocker) {
				release, err := locker.Acquire(t.Context(), "apt")
				if err != nil {
					t.Fatalf("first Acquire(apt) error = %v", err)
				}
				got := make(chan error, 1)
				go func() {
					_, err := locker.Acquire(t.Context(), "apt")
					got <- err
				}()
				select {
				case err := <-got:
					t.Fatalf("second Acquire(apt) while held = %v, want blocked", err)
				case <-time.After(30 * time.Millisecond):
				}
				release()
				select {
				case err := <-got:
					if err != nil {
						t.Fatalf("second Acquire(apt) after release = %v", err)
					}
				case <-time.After(time.Second):
					t.Fatal("second Acquire(apt) did not unblock after release")
				}
			},
		},
		{
			name: "different resources overlap",
			run: func(t *testing.T, locker *ResourceLocker) {
				aptRelease, err := locker.Acquire(t.Context(), "apt")
				if err != nil {
					t.Fatalf("Acquire(apt) error = %v", err)
				}
				defer aptRelease()
				flatpakRelease, err := locker.Acquire(t.Context(), "flatpak")
				if err != nil {
					t.Fatalf("Acquire(flatpak) while apt held = %v", err)
				}
				flatpakRelease()
			},
		},
		{
			name: "empty resource is never serialized",
			run: func(t *testing.T, locker *ResourceLocker) {
				first, err := locker.Acquire(t.Context(), "")
				if err != nil {
					t.Fatalf("first Acquire(\"\") error = %v", err)
				}
				defer first()
				second, err := locker.Acquire(t.Context(), "")
				if err != nil {
					t.Fatalf("second Acquire(\"\") while first held = %v", err)
				}
				second()
			},
		},
		{
			name: "cancellation unblocks waiter",
			run: func(t *testing.T, locker *ResourceLocker) {
				release, err := locker.Acquire(t.Context(), "snap")
				if err != nil {
					t.Fatalf("Acquire(snap) error = %v", err)
				}
				defer release()
				ctx, cancel := context.WithCancel(t.Context())
				got := make(chan error, 1)
				go func() {
					_, err := locker.Acquire(ctx, "snap")
					got <- err
				}()
				cancel()
				select {
				case err := <-got:
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("Acquire(snap) on cancel = %v, want context.Canceled", err)
					}
				case <-time.After(time.Second):
					t.Fatal("Acquire(snap) did not unblock on cancellation")
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.run(t, NewResourceLocker())
		})
	}
}
