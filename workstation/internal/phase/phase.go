// Package phase runs the ordered install and post-install steps.
package phase

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Step is one declarative unit of phase work. The runner owns ordering,
// timing, failure policy and observability; a step owns one action.
type Step struct {
	Label    string
	Advisory bool
	Run      func(context.Context) error
}

// Config supplies the typed verbs a phase's steps call and the streams they use.
type Config struct {
	Root           string
	StateDir       string
	MachineID      string
	Out            io.Writer
	ErrOut         io.Writer
	Env            []string
	FailFast       bool
	Register       func(context.Context, string) error
	InstallPackage func(context.Context, string) error
	InstallApp     func(context.Context, string) error
	ApplyApp       func(context.Context, string) error
	ApplyTask      func(context.Context, string, []string) error
	Run            func(context.Context, ...string) error
	Capture        func(context.Context, ...string) (string, error)
	Report         func(context.Context) error
}

// InstallSteps returns the install phase in its declared order.
func (c Config) InstallSteps() []Step {
	return []Step{
		appInstall(c, "make"),
		appInstall(c, "curl"),
		appInstall(c, "chezmoi"),
		c.flathubStep(),
		appInstall(c, "flatpak"),
		appInstall(c, "pulseaudio-utils"),
		appInstall(c, "fuse"),
		appInstall(c, "synaptic"),
		appInstall(c, "pip"),
		appInstall(c, "pipx"),
		appInstall(c, "keyring"),
		repoRegister(c, "fsearch"),
		repoRegister(c, "spotify"),
		repoRegister(c, "chrome"),
		repoRegister(c, "cursor"),
		repoRegister(c, "vscode"),
		repoRegister(c, "docker"),
		repoRegister(c, "beekeeper-studio"),
		repoRegister(c, "github-cli"),
		c.commandStep("apt_update", "sudo", "apt", "update"),
		appInstall(c, "timeshift"),
		appInstall(c, "fsearch"),
		appInstall(c, "chrome"),
		appInstall(c, "discord"),
		appInstall(c, "obs"),
		appInstall(c, "obs-plugins"),
		appInstall(c, "obsidian"),
		appInstall(c, "anythingllm"),
		appInstall(c, "spotify"),
		appInstall(c, "handy"),
		appApply(c, "handy"),
		appInstall(c, "orca"),
		appInstall(c, "gnome-browser-connector"),
		appInstall(c, "deja-vu"),
		appApply(c, "deja-vu"),
		appInstall(c, "git"),
		appInstall(c, "github-cli"),
		appInstall(c, "cursor-cli"),
		appInstall(c, "cursor-ide"),
		appInstall(c, "gitkraken"),
		appInstall(c, "vscode"),
		appInstall(c, "fonts"),
		appInstall(c, "docker"),
		appInstall(c, "docker-compose"),
		appInstall(c, "sbx"),
		appInstall(c, "postman"),
		appInstall(c, "beekeeper-studio"),
		appInstall(c, "zsh"),
		appApply(c, "zsh"),
		appInstall(c, "zoxide"),
		appInstall(c, "uv"),
		appInstall(c, "pnpm"),
		appInstall(c, "bun"),
		appInstall(c, "opencode"),
		appInstall(c, "ghostty"),
		appApply(c, "ghostty"),
		appInstall(c, "ollama"),
		appInstall(c, "homebrew"),
		appInstall(c, "bitwarden-cli"),
		appInstall(c, "copilot"),
		taskApply(c, "git-identity"),
		taskApply(c, "dotfiles"),
		{Label: "apply_credential_sync", Advisory: true, Run: func(ctx context.Context) error {
			return c.ApplyTask(ctx, "credential-sync", nil)
		}},
		{Label: "report", Run: func(ctx context.Context) error { return c.Report(ctx) }},
	}
}

// PostInstallSteps returns the post-install phase in its declared order.
func (c Config) PostInstallSteps() []Step {
	steps := []Step{}
	if os.Getenv("SKIP_UPGRADE") != "1" {
		steps = append(steps,
			c.commandStep("apt_update", "sudo", "apt", "update"),
			c.commandStep("apt_upgrade", "sudo", "apt", "upgrade", "-y"),
		)
	}
	return append(steps,
		appInstall(c, "oh-my-zsh"),
		appInstall(c, "oh-my-zsh-plugins"),
		appInstall(c, "powerlevel10k"),
		appInstall(c, "antigravity-cli"),
		appInstall(c, "fnm"),
		appInstall(c, "node"),
		appApply(c, "fnm"),
		Step{Label: "report", Run: func(ctx context.Context) error { return c.Report(ctx) }},
	)
}

func stepLabel(verb, name string) string {
	return verb + "_" + strings.ReplaceAll(name, "-", "_")
}

func appInstall(c Config, name string) Step {
	return Step{Label: stepLabel("install", name), Run: func(ctx context.Context) error {
		return c.InstallApp(ctx, name)
	}}
}

func appApply(c Config, name string) Step {
	return Step{Label: stepLabel("apply", name), Run: func(ctx context.Context) error {
		return c.ApplyApp(ctx, name)
	}}
}

func repoRegister(c Config, name string) Step {
	return Step{Label: stepLabel("register", name), Run: func(ctx context.Context) error {
		return c.Register(ctx, name)
	}}
}

func taskApply(c Config, name string) Step {
	return Step{Label: stepLabel("apply", name), Run: func(ctx context.Context) error {
		return c.ApplyTask(ctx, name, nil)
	}}
}

func (c Config) commandStep(label string, args ...string) Step {
	return Step{Label: label, Run: func(ctx context.Context) error {
		return c.Run(ctx, args...)
	}}
}

//nolint:revive // the state file must be set up, read and cleaned around one register
func (c Config) flathubStep() Step {
	return Step{Label: "register_flathub", Run: func(ctx context.Context) error {
		state, err := os.CreateTemp("", "uw-flathub.*")
		if err != nil {
			return err
		}
		name := state.Name()
		if err := state.Close(); err != nil {
			return err
		}
		if err := os.WriteFile(name, []byte("1\n"), 0o600); err != nil {
			return err
		}
		defer func() { _ = os.Remove(name) }()
		if err := c.Register(ctx, "flathub"); err != nil {
			return err
		}
		// #nosec G304 -- the state file was created by this step
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		available := strings.TrimSpace(string(raw))
		if available == "" {
			available = "1"
		}
		return os.Setenv("FLATHUB_AVAILABLE", available)
	}}
}

// Run executes steps in order and returns 1 when a non-advisory step failed.
//
//nolint:revive // the runner owns timing, diagnostics, failure policy and records
func Run(ctx context.Context, label string, c Config, steps []Step) int {
	rec := newRecorder(label, c)
	defer rec.close()
	rec.phaseBegin()
	defer func() { rec.phaseEnd(rec.status) }()

	store := openProgressStore(ctx, label, c, steps)
	failed := 0
	defer func() { store.finish(ctx, failed) }()

	stop := startKeepalive(ctx, c)
	defer stop()

	for _, step := range steps {
		start := time.Now()
		rec.stepBegin(step.Label)
		if store.shouldSkip(step.Label) {
			elapsed := int(time.Since(start).Seconds())
			_, _ = fmt.Fprintf(c.Out, "[+%ds] %s\n", elapsed, step.Label)
			store.recordStep(ctx, step.Label, "skipped")
			rec.stepEnd(step.Label, 0, start)
			continue
		}
		var err error
		if step.Run != nil {
			err = step.Run(ctx)
		}
		status := 0
		stepStatus := "ok"
		if err != nil {
			status = 1
			stepStatus = "failed"
			if step.Advisory {
				stepStatus = "advisory_failed"
			}
		}
		store.recordStep(ctx, step.Label, stepStatus)
		elapsed := int(time.Since(start).Seconds())
		_, _ = fmt.Fprintf(c.Out, "[+%ds] %s\n", elapsed, step.Label)
		if err != nil {
			_, _ = fmt.Fprintf(c.ErrOut, "FAILED: %s (status %d)\n", step.Label, status)
			if !step.Advisory {
				failed++
				if c.FailFast {
					rec.stepEnd(step.Label, status, start)
					return 1
				}
			}
		}
		rec.stepEnd(step.Label, status, start)
	}
	rec.status = failed
	if failed > 0 {
		_, _ = fmt.Fprintf(c.ErrOut, "%d step(s) failed\n", failed)
		return 1
	}
	return 0
}

func startKeepalive(ctx context.Context, c Config) func() {
	if c.Capture == nil {
		return func() {}
	}
	if _, err := c.Capture(ctx, "sudo", "-n", "true"); err == nil {
		return launchKeepalive(ctx, c)
	}
	if !isTerminal() {
		_, _ = fmt.Fprintln(c.ErrOut, "error: sudo authentication required, run in an interactive terminal")
		return func() {}
	}
	if err := c.Run(ctx, "sudo", "-v"); err != nil {
		_, _ = fmt.Fprintf(c.ErrOut, "error: sudo -v: %v\n", err)
	}
	return launchKeepalive(ctx, c)
}

//nolint:revive // the keepalive loop exits on context cancellation
func launchKeepalive(ctx context.Context, c Config) func() {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(50 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if c.Run != nil {
					_ = c.Run(ctx, "sudo", "-n", "true")
				}
			}
		}
	}()
	return func() {
		// The goroutine exits when the command context is cancelled.
	}
}

func isTerminal() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// recorder writes the durable observability record when a record dir is set.
type recorder struct {
	enabled    bool
	dir        string
	label      string
	runID      string
	traceID    string
	phase      string
	status     int
	spans      *os.File
	netBefore  int64
	phaseStart time.Time
	stepStart  time.Time
	stepID     string
	logRef     string
	current    string
}

func newRecorder(label string, c Config) *recorder {
	dir := os.Getenv("OBSERVABILITY_RECORD_DIR")
	if dir == "" {
		return &recorder{}
	}
	traceID := randomHex(16)
	runID := os.Getenv("OBSERVABILITY_RUN_ID")
	r := &recorder{enabled: true, dir: dir, label: label, runID: runID, traceID: traceID,
		phase: strings.TrimSuffix(filepath.Base(label), ".sh")}
	// #nosec G301,G703 -- observability records are owned by the e2e harness
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		return &recorder{}
	}
	path := filepath.Join(dir, "spans.jsonl")
	// #nosec G302,G304,G703 -- span records are readable by the e2e collector
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return &recorder{}
	}
	r.spans = file
	r.writeRun()
	r.installShims(c.Root)
	return r
}

func (r *recorder) writeRun() {
	meta := map[string]string{
		"run_id":       r.runID,
		"timestamp":    time.Now().UTC().Format(time.RFC3339),
		"git_sha":      os.Getenv("OBSERVABILITY_GIT_SHA"),
		"git_branch":   os.Getenv("OBSERVABILITY_GIT_BRANCH"),
		"vm_name":      os.Getenv("OBSERVABILITY_VM_NAME"),
		"ubuntu_image": os.Getenv("OBSERVABILITY_IMAGE"),
	}
	data, err := json.Marshal(meta)
	if err == nil {
		// #nosec G306 -- run metadata is read by the e2e collector
		_ = os.WriteFile(filepath.Join(r.dir, "run.json"), append(data, '\n'), 0o644)
	}
}

func (r *recorder) installShims(root string) {
	src := filepath.Join(root, "observability", "observability-shims")
	dest := filepath.Join(r.dir, "shims")
	// #nosec G301 -- shims live under the harness-owned record dir
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return
	}
	for _, name := range []string{"curl", "wget", "git", "sudo"} {
		// #nosec G304 -- shim names are a fixed set from this package
		data, err := os.ReadFile(filepath.Join(src, name+".sh"))
		if err != nil {
			continue
		}
		// #nosec G306,G703 -- shims must be executable on PATH
		_ = os.WriteFile(filepath.Join(dest, name), data, 0o755)
	}
	for _, kv := range [][2]string{
		{"OBSERVABILITY_E2E_TRACE_ID", r.traceID},
		{"OBSERVABILITY_E2E_RUN_ID", r.runID},
		{"OBSERVABILITY_E2E_PHASE", r.phase},
		{"OBSERVABILITY_E2E_RECORD_DIR", r.dir},
		{"OBSERVABILITY_E2E_HELPER", filepath.Join(root, "observability", "observability.sh")},
	} {
		_ = os.Setenv(kv[0], kv[1])
	}
}

func (r *recorder) close() {
	if r.spans != nil {
		_ = r.spans.Close()
	}
}

func (r *recorder) phaseBegin() {
	// The phase span's start is captured before steps run.
	r.phaseStart = time.Now()
}

func (r *recorder) phaseEnd(status int) {
	if !r.enabled || r.spans == nil {
		return
	}
	r.emit("phase", r.label, r.phaseStart, time.Now(), status, "", "[]")
}

func (r *recorder) stepBegin(label string) {
	if !r.enabled || r.spans == nil {
		return
	}
	r.current = label
	r.stepStart = time.Now()
	r.netBefore = netBytes()
	r.stepID = randomHex(8)
	r.logRef = "logs/" + r.stepID + ".log"
	if file, err := os.Create(filepath.Join(r.dir, r.logRef)); err == nil {
		_ = file.Close()
	}
}

func (r *recorder) stepEnd(label string, status int, start time.Time) {
	if !r.enabled || r.spans == nil {
		return
	}
	attrs := fmt.Sprintf(`[{"key":"app","value":{"stringValue":%q}},{"key":"phase","value":{"stringValue":%q}},{"key":"run_id","value":{"stringValue":%q}},{"key":"exit_code","value":{"intValue":%d}},{"key":"bytes_net_approx","value":{"intValue":%d}},{"key":"bytes_disk_approx","value":{"intValue":0}}]`,
		label, r.phase, r.runID, status, netBytes()-r.netBefore)
	r.emit("step", label, start, time.Now(), status, r.logRef, attrs)
}

func (r *recorder) emit(kind, name string, start, end time.Time, status int, logRef, attrs string) {
	state := "ok"
	if status != 0 {
		state = "error"
	}
	span := struct {
		TraceID      string          `json:"trace_id"`
		SpanID       string          `json:"span_id"`
		ParentSpanID string          `json:"parent_span_id"`
		Name         string          `json:"name"`
		Kind         string          `json:"kind"`
		Phase        string          `json:"phase"`
		StartNS      int64           `json:"start_ns"`
		EndNS        int64           `json:"end_ns"`
		DurationMS   int64           `json:"duration_ms"`
		Status       string          `json:"status"`
		ExitCode     int             `json:"exit_code"`
		LogRef       string          `json:"log_ref"`
		RunID        string          `json:"run_id"`
		Attributes   json.RawMessage `json:"attributes"`
	}{
		TraceID: r.traceID, SpanID: randomHex(16), ParentSpanID: "",
		Name: name, Kind: kind, Phase: r.phase,
		StartNS: start.UnixNano(), EndNS: end.UnixNano(),
		DurationMS: end.Sub(start).Milliseconds(), Status: state, ExitCode: status,
		LogRef: logRef, RunID: r.runID, Attributes: json.RawMessage(attrs),
	}
	data, err := json.Marshal(span)
	if err == nil {
		_, _ = r.spans.Write(append(data, '\n'))
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err == nil {
		return hex.EncodeToString(b)
	}
	return strings.Repeat("0", n*2)
}

//nolint:revive // the /proc/net/dev format needs these guards
func netBytes() int64 {
	file, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0
	}
	defer func() { _ = file.Close() }()
	var total int64
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 || !strings.Contains(fields[0], ":") {
			continue
		}
		receive, err1 := strconv.ParseInt(fields[1], 10, 64)
		transmit, err2 := strconv.ParseInt(fields[9], 10, 64)
		if err1 == nil && err2 == nil {
			total += receive + transmit
		}
	}
	return total
}
