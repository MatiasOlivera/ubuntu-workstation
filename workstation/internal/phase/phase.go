// Package phase runs the ordered install and post-install steps.
package phase

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
)

const maxConcurrentSteps = 4

// Step is one declarative unit of phase work. The runner owns ordering,
// wave concurrency, failure policy and observability; a step owns one action.
// Barrier waits for the current wave before running alone; After waits for the
// named step to finish within or before the current wave.
type Step struct {
	Label    string
	Advisory bool
	Barrier  bool
	After    string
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
		barrier(c.flathubStep()),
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
		barrier(c.commandStep("apt_update", "sudo", "apt", "update")),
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
		after(appApply(c, "handy"), "install_handy"),
		appInstall(c, "orca"),
		appInstall(c, "gnome-browser-connector"),
		appInstall(c, "deja-vu"),
		after(appApply(c, "deja-vu"), "install_deja_vu"),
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
		after(appApply(c, "zsh"), "install_zsh"),
		appInstall(c, "zoxide"),
		appInstall(c, "uv"),
		appInstall(c, "pnpm"),
		appInstall(c, "bun"),
		appInstall(c, "opencode"),
		appInstall(c, "ghostty"),
		after(appApply(c, "ghostty"), "install_ghostty"),
		appInstall(c, "ollama"),
		appInstall(c, "homebrew"),
		appInstall(c, "bitwarden-cli"),
		appInstall(c, "copilot"),
		barrier(taskApply(c, "git-identity")),
		barrier(taskApply(c, "dotfiles")),
		barrier(Step{Label: "apply_credential_sync", Advisory: true, Run: func(ctx context.Context) error {
			return c.ApplyTask(ctx, "credential-sync", nil)
		}}),
		barrier(Step{Label: "report", Run: func(ctx context.Context) error { return c.Report(ctx) }}),
	}
}

// PostInstallSteps returns the post-install phase in its declared order.
func (c Config) PostInstallSteps() []Step {
	steps := []Step{}
	if os.Getenv("SKIP_UPGRADE") != "1" {
		steps = append(steps,
			barrier(c.commandStep("apt_update", "sudo", "apt", "update")),
			barrier(c.commandStep("apt_upgrade", "sudo", "apt", "upgrade", "-y")),
		)
	}
	return append(steps,
		appInstall(c, "oh-my-zsh"),
		appInstall(c, "oh-my-zsh-plugins"),
		appInstall(c, "powerlevel10k"),
		appInstall(c, "antigravity-cli"),
		appInstall(c, "fnm"),
		appInstall(c, "node"),
		after(appApply(c, "fnm"), "install_fnm"),
		barrier(Step{Label: "report", Run: func(ctx context.Context) error { return c.Report(ctx) }}),
	)
}

func stepLabel(verb, name string) string {
	return verb + "_" + strings.ReplaceAll(name, "-", "_")
}

// barrier returns s marked to run alone after the preceding wave finishes.
func barrier(s Step) Step {
	s.Barrier = true
	return s
}

// after returns s marked to wait for the named step to complete.
func after(s Step, label string) Step {
	s.After = label
	return s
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

// Run executes steps in waves and returns 1 when a non-advisory step failed.
// Barrier steps and fail-fast mode end a wave before continuing.
//
//nolint:revive // the runner owns wave scheduling, diagnostics, failure policy and records
func Run(ctx context.Context, label string, c Config, steps []Step) int {
	rec := observability.New(label)
	defer rec.Close()
	phaseStart := rec.PhaseBegin()
	phaseStatus := 0
	defer func() { rec.PhaseEnd(phaseStart, phaseStatus) }()

	store := openProgressStore(ctx, label, c, steps)
	failed := 0
	defer func() { store.finish(ctx, failed) }()

	stop := startKeepalive(ctx, c)
	defer stop()

	waveCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	done := make(map[string]chan struct{}, len(steps))
	earlier := make(map[string]bool, len(steps))
	for _, step := range steps {
		if step.After != "" && !earlier[step.After] {
			_, _ = fmt.Fprintf(c.ErrOut, "FAILED: %s (unknown or later dependency %s)\n", step.Label, step.After)
			phaseStatus = 1
			return 1
		}
		done[step.Label] = make(chan struct{})
		earlier[step.Label] = true
	}

	lines := make([]string, len(steps))
	errLines := make([]string, len(steps))
	stepFailed := make([]bool, len(steps))
	advisory := make([]bool, len(steps))
	sem := make(chan struct{}, maxConcurrentSteps)
	var wg sync.WaitGroup

	flush := func(from, to int) int {
		count := 0
		for i := from; i < to; i++ {
			if lines[i] != "" {
				_, _ = fmt.Fprintln(c.Out, lines[i])
			}
			if errLines[i] != "" {
				_, _ = fmt.Fprintln(c.ErrOut, errLines[i])
			}
			if stepFailed[i] && !advisory[i] {
				count++
			}
		}
		return count
	}

	runOne := func(i int, step Step) {
		start := time.Now()
		netBefore := rec.NetBytes()
		stepCtx, stepID := rec.StepBegin(waveCtx, step.Label)
		status := 0
		stepStatus := "ok"
		if store.shouldSkip(step.Label) {
			store.recordStep(stepCtx, step.Label, "skipped")
			rec.StepEnd(step.Label, stepID, start, 0, netBefore)
			lines[i] = step.Label
			return
		}
		var err error
		if step.Run != nil {
			err = step.Run(stepCtx)
		}
		if err != nil {
			status = 1
			stepStatus = "failed"
			if step.Advisory {
				stepStatus = "advisory_failed"
			}
		}
		store.recordStep(stepCtx, step.Label, stepStatus)
		lines[i] = step.Label
		if err != nil {
			errLines[i] = fmt.Sprintf("FAILED: %s (status %d)", step.Label, status)
			stepFailed[i] = true
			advisory[i] = step.Advisory
		}
		rec.StepEnd(step.Label, stepID, start, status, netBefore)
	}

	startIdx := 0
	for i, step := range steps {
		if step.Barrier || c.FailFast || step.Label == "report" || step.Label == "register_flathub" {
			wg.Wait()
			failed += flush(startIdx, i)
			startIdx = i
			runOne(i, step)
			failed += flush(i, i+1)
			startIdx = i + 1
			if c.FailFast && stepFailed[i] && !advisory[i] {
				phaseStatus = 1
				return 1
			}
			continue
		}
		wg.Add(1)
		go func(i int, step Step) {
			defer wg.Done()
			defer close(done[step.Label])
			if step.After != "" {
				select {
				case <-done[step.After]:
				case <-waveCtx.Done():
					return
				}
			}
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-waveCtx.Done():
				return
			}
			runOne(i, step)
		}(i, step)
	}
	wg.Wait()
	failed += flush(startIdx, len(steps))
	phaseStatus = failed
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
