// Package command parses CLI arguments and dispatches them to the phase
// runners and domain packages.
package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/app"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/artifact"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/capability"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/checksums"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/dependency"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/gaps"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/integrity"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/manifest"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/phase"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/report"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/resolve"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

const usage = `Usage: uw <command>

Commands:
  install          Run the install phase
  post-install     Run the post-install phase
  dependency install Satisfy declared dependencies
  artifact resolve Show the artifact selected from metadata
  v2-install       Run the install phase through the new contract path
  register <name>  Register a package repository
  package install <name>  Install a support package
  task apply <name> [--force [item ...]]  Apply a task capability
  task guard <name>  Report a task guard state
  app install <name> Install an application capability
  app version <name> Report an application version
  app apply <name>   Apply an application configuration
  app guard <name>   Report an application guard state
  report           Show the conformance report
  gaps             List host-installed apps not declared by capabilities
  progress         Inspect recorded phase progress
  help             Show this help
`

// Context carries the streams, injected fetch, tasks and environment for one
// command invocation.
type Context struct {
	Exe        string
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Fetch      func(context.Context, string) ([]byte, error)
	Register   func(context.Context, string) error
	Install    func(context.Context, string) error
	ApplyTask  func(context.Context, string, bool, []string) error
	GuardTask  func(context.Context, string) (string, error)
	InstallApp func(context.Context, string) error
	VersionApp func(context.Context, string) (string, error)
	ApplyApp   func(context.Context, string) error
	GuardApp   func(context.Context, string) (string, error)
	RunPhase   func(context.Context, string) int
	Tasks      []task.Task
	ManifestFS fs.FS
	Env        []string
}

type resolved struct {
	FileName       string `json:"file_name"`
	Version        string `json:"version"`
	DownloadURL    string `json:"download_url"`
	Algorithm      string `json:"algorithm"`
	Digest         string `json:"digest"`
	MaterialSource string `json:"material_source"`
	MaterialURL    string `json:"material_url,omitempty"`
}

// Dispatch runs the command named by args and returns its exit status.
func Dispatch(ctx context.Context, c Context, args []string) int {
	if len(args) == 0 {
		return usageError(c.Stderr)
	}
	return dispatchCommand(ctx, c, args)
}

func dispatchCommand(ctx context.Context, c Context, args []string) int {
	if code, handled := dispatchLeaf(ctx, c, args); handled {
		return code
	}
	switch args[0] {
	case "install":
		return installCommand(ctx, c, args)
	case "post-install":
		return runPhase(ctx, c, args)
	case "dependency":
		return dependencyCommand(ctx, c, args)
	case "v2-install":
		return v2InstallCommand(ctx, c, args)
	case "report":
		return reportCommand(ctx, c, args)
	default:
		return usageError(c.Stderr)
	}
}

// dispatchLeaf handles the capability commands that do not run a phase.
func dispatchLeaf(ctx context.Context, c Context, args []string) (int, bool) {
	switch args[0] {
	case "help":
		return helpCommand(c, args), true
	case "artifact":
		return artifactCommand(c, args), true
	case "register":
		return registerCommand(ctx, c, args), true
	case "package":
		return packageCommand(ctx, c, args), true
	case "task":
		return taskCommand(ctx, c, args), true
	case "app":
		return appCommand(ctx, c, args), true
	case "gaps":
		return gapsCommand(ctx, c, args), true
	case "progress":
		return progressCommand(ctx, c, args), true
	default:
		return 0, false
	}
}

func usageError(w io.Writer) int {
	if _, err := fmt.Fprint(w, usage); err != nil {
		return 1
	}
	return 2
}

// fail reports a diagnostic and returns the failure status; a write error is
// also a failure.
func fail(w io.Writer, format string, args ...any) int {
	return failWith(w, 1, format, args...)
}

func failWith(w io.Writer, code int, format string, args ...any) int {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return 1
	}
	return code
}

func helpCommand(c Context, args []string) int {
	if len(args) != 1 {
		return usageError(c.Stderr)
	}
	if _, err := fmt.Fprint(c.Stdout, usage); err != nil {
		return 1
	}
	return 0
}

func installCommand(ctx context.Context, c Context, args []string) int {
	if code := dependencyInstall(ctx, c); code != 0 {
		return code
	}
	c.Env = append(c.Env, "UW_DEPENDENCIES_SATISFIED=1")
	return runPhase(ctx, c, args)
}

func dependencyCommand(ctx context.Context, c Context, args []string) int {
	if len(args) != 2 || args[1] != "install" {
		return usageError(c.Stderr)
	}
	return dependencyInstall(ctx, c)
}

func artifactCommand(c Context, args []string) int {
	if len(args) != 4 || args[1] != "resolve" {
		return usageError(c.Stderr)
	}
	return artifactResolve(c, args[2], args[3])
}

func v2InstallCommand(ctx context.Context, c Context, args []string) int {
	if len(args) != 5 {
		return usageError(c.Stderr)
	}
	return v2Install(ctx, c, args[1], args[2], args[3], args[4])
}

func registerCommand(ctx context.Context, c Context, args []string) int {
	if len(args) != 2 {
		return usageError(c.Stderr)
	}
	if err := registerRepository(ctx, c, args[1]); err != nil {
		return fail(c.Stderr, "error: register: %v\n", err)
	}
	return 0
}

func registerRepository(ctx context.Context, c Context, name string) error {
	if c.Register != nil {
		return c.Register(ctx, name)
	}
	registry := capability.New(filepath.Dir(c.Exe)).WithOutput(c.Stdout)
	return registry.Register(ctx, name)
}

func packageCommand(ctx context.Context, c Context, args []string) int {
	if len(args) != 3 || args[1] != "install" {
		return usageError(c.Stderr)
	}
	if err := installPackage(ctx, c, args[2]); err != nil {
		return fail(c.Stderr, "error: package install: %v\n", err)
	}
	return 0
}

func installPackage(ctx context.Context, c Context, name string) error {
	if c.Install != nil {
		return c.Install(ctx, name)
	}
	registry := capability.New(filepath.Dir(c.Exe)).WithOutput(c.Stdout)
	return registry.Install(ctx, name)
}

func taskCommand(ctx context.Context, c Context, args []string) int {
	if len(args) < 3 {
		return usageError(c.Stderr)
	}
	switch args[1] {
	case "apply":
		return taskApplyCommand(ctx, c, args)
	case "guard":
		return taskGuardCommand(ctx, c, args)
	default:
		return usageError(c.Stderr)
	}
}

func taskGuardCommand(ctx context.Context, c Context, args []string) int {
	if len(args) != 3 {
		return usageError(c.Stderr)
	}
	state, err := guardTask(ctx, c, args[2])
	if err != nil {
		return fail(c.Stderr, "error: task guard: %v\n", err)
	}
	if _, err := fmt.Fprint(c.Stdout, state); err != nil {
		return 1
	}
	return 0
}

func taskApplyCommand(ctx context.Context, c Context, args []string) int {
	force, items, ok := taskApplyArgs(args[3:])
	if !ok {
		return usageError(c.Stderr)
	}
	if err := applyTask(ctx, c, args[2], force, items); err != nil {
		code := 1
		if errors.Is(err, capability.ErrTaskUsage) {
			code = 2
		}
		return failWith(c.Stderr, code, "error: task apply: %v\n", err)
	}
	return 0
}

func taskApplyArgs(args []string) (bool, []string, bool) {
	if len(args) == 0 {
		return false, nil, true
	}
	if args[0] != "--force" && args[0] != "-f" {
		return false, nil, false
	}
	return true, args[1:], true
}

func applyTask(ctx context.Context, c Context, name string, force bool, items []string) error {
	if c.ApplyTask != nil {
		return c.ApplyTask(ctx, name, force, items)
	}
	registry := capability.New(filepath.Dir(c.Exe)).
		WithOutput(c.Stdout).WithErrorOutput(c.Stderr).WithInput(c.Stdin)
	return registry.Apply(ctx, name, force, items...)
}

func guardTask(ctx context.Context, c Context, name string) (string, error) {
	if c.GuardTask != nil {
		return c.GuardTask(ctx, name)
	}
	registry := capability.New(filepath.Dir(c.Exe)).WithOutput(c.Stdout).WithErrorOutput(c.Stderr)
	return registry.Guard(ctx, "task/"+name, "task_guard")
}

func appCommand(ctx context.Context, c Context, args []string) int {
	if len(args) != 3 {
		return usageError(c.Stderr)
	}
	switch args[1] {
	case "install":
		return appInstallCommand(ctx, c, args[2])
	case "version":
		return appVersionCommand(ctx, c, args[2])
	case "apply":
		return appApplyCommand(ctx, c, args[2])
	case "guard":
		return appGuardCommand(ctx, c, args[2])
	default:
		return usageError(c.Stderr)
	}
}

func appInstallCommand(ctx context.Context, c Context, name string) int {
	if err := installApp(ctx, c, name); err != nil {
		return fail(c.Stderr, "error: app install: %v\n", err)
	}
	return 0
}

func appVersionCommand(ctx context.Context, c Context, name string) int {
	ver, err := versionApp(ctx, c, name)
	if err != nil {
		return fail(c.Stderr, "error: app version: %v\n", err)
	}
	if ver != "" && !strings.HasSuffix(ver, "\n") {
		ver += "\n"
	}
	if _, err := fmt.Fprint(c.Stdout, ver); err != nil {
		return 1
	}
	return 0
}

func appApplyCommand(ctx context.Context, c Context, name string) int {
	if err := applyApp(ctx, c, name); err != nil {
		return fail(c.Stderr, "error: app apply: %v\n", err)
	}
	return 0
}

func appGuardCommand(ctx context.Context, c Context, name string) int {
	state, err := guardApp(ctx, c, name)
	if err != nil {
		return fail(c.Stderr, "error: app guard: %v\n", err)
	}
	if _, err := fmt.Fprint(c.Stdout, state); err != nil {
		return 1
	}
	return 0
}

func installApp(ctx context.Context, c Context, name string) error {
	if c.InstallApp != nil {
		return c.InstallApp(ctx, name)
	}
	registry := capability.New(filepath.Dir(c.Exe)).WithOutput(c.Stdout).WithErrorOutput(c.Stderr).WithInput(c.Stdin)
	return registry.InstallApp(ctx, name)
}

func versionApp(ctx context.Context, c Context, name string) (string, error) {
	if c.VersionApp != nil {
		return c.VersionApp(ctx, name)
	}
	registry := capability.New(filepath.Dir(c.Exe)).WithOutput(c.Stdout).WithErrorOutput(c.Stderr)
	return registry.VersionApp(ctx, name)
}

func applyApp(ctx context.Context, c Context, name string) error {
	if c.ApplyApp != nil {
		return c.ApplyApp(ctx, name)
	}
	registry := capability.New(filepath.Dir(c.Exe)).WithOutput(c.Stdout).WithErrorOutput(c.Stderr).WithInput(c.Stdin)
	return registry.ApplyApp(ctx, name)
}

func guardApp(ctx context.Context, c Context, name string) (string, error) {
	if c.GuardApp != nil {
		return c.GuardApp(ctx, name)
	}
	registry := capability.New(filepath.Dir(c.Exe)).WithOutput(c.Stdout).WithErrorOutput(c.Stderr)
	res, err := registry.GuardApp(ctx, name)
	if err != nil {
		return "", err
	}
	return string(res) + "\n", nil
}

func reportCommand(ctx context.Context, c Context, args []string) int {
	if len(args) != 1 {
		return usageError(c.Stderr)
	}
	registry := capability.New(filepath.Dir(c.Exe))
	checks := report.Checkers{Version: registry.Version, Guard: registry.Guard}
	fsys := c.ManifestFS
	if fsys == nil {
		fsys = manifest.Files
	}
	if err := report.From(ctx, fsys, checks, c.Stdout); err != nil {
		return fail(c.Stderr, "error: report: %v\n", err)
	}
	return 0
}

func gapsCommand(ctx context.Context, c Context, args []string) int {
	if len(args) != 1 {
		return usageError(c.Stderr)
	}
	if err := gaps.Report(ctx, c.Stdout); err != nil {
		return fail(c.Stderr, "error: gaps: %v\n", err)
	}
	return 0
}

func progressCommand(ctx context.Context, c Context, args []string) int {
	if len(args) == 2 && args[1] == "--path" {
		return progressPathCommand(c)
	}
	runID := ""
	if len(args) == 3 && args[1] == "--run" {
		runID = args[2]
	} else if len(args) != 1 {
		return usageError(c.Stderr)
	}
	if err := phase.PrintProgress(ctx, phase.Config{}, runID, c.Stdout); err != nil {
		return fail(c.Stderr, "error: progress: %v\n", err)
	}
	return 0
}

func progressPathCommand(c Context) int {
	p, err := phase.StateDBPath(phase.Config{})
	if err != nil {
		return fail(c.Stderr, "error: progress: %v\n", err)
	}
	_, _ = fmt.Fprintln(c.Stdout, p)
	return 0
}

func runPhase(ctx context.Context, c Context, args []string) int {
	name := args[0]
	if c.RunPhase != nil {
		return c.RunPhase(ctx, name)
	}
	root := filepath.Dir(c.Exe)
	locker := phase.NewResourceLocker()
	registry := capability.New(root).
		WithOutput(c.Stdout).
		WithErrorOutput(c.Stderr).
		WithInput(c.Stdin).
		WithCommandLock(locker.Acquire)
	for _, kv := range c.Env {
		if key, value, ok := strings.Cut(kv, "="); ok {
			_ = os.Setenv(key, value)
		}
	}
	cfg := phase.Config{
		Root:           root,
		Out:            c.Stdout,
		ErrOut:         c.Stderr,
		Env:            c.Env,
		Register:       registry.Register,
		InstallPackage: registry.Install,
		InstallApp:     registry.InstallApp,
		ApplyApp:       registry.ApplyApp,
		ApplyTask: func(ctx context.Context, name string, items []string) error {
			return registry.Apply(ctx, name, false, items...)
		},
		Run: func(ctx context.Context, cmdArgs ...string) error {
			release, err := locker.Acquire(ctx, observability.CommandResource(cmdArgs))
			if err != nil {
				return err
			}
			defer release()
			return runPhaseCommand(ctx, c, cmdArgs...)
		},
		Capture: func(ctx context.Context, cmdArgs ...string) (string, error) {
			// #nosec G204 -- phase commands are declared by the step list
			out, err := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...).Output()
			return string(out), err
		},
		Report: func(ctx context.Context) error {
			checks := report.Checkers{Version: registry.Version, Guard: registry.Guard}
			return report.Report(ctx, checks, c.Stdout)
		},
	}
	steps := cfg.PostInstallSteps()
	if name == "install" {
		steps = cfg.InstallSteps()
	}
	return phase.Run(ctx, name, cfg, steps)
}

func runPhaseCommand(ctx context.Context, c Context, args ...string) error {
	return observability.ObserveCommand(ctx, args, func() error {
		// #nosec G204 -- phase commands are declared by the step list
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Stdin = c.Stdin
		cmd.Stdout = c.Stdout
		cmd.Stderr = c.Stderr
		cmd.Env = append(os.Environ(), c.Env...)
		return cmd.Run()
	})
}

func dependencyInstall(ctx context.Context, c Context) int {
	fsys := c.ManifestFS
	if fsys == nil {
		fsys = manifest.Files
	}
	targets, err := dependency.Resolve(fsys)
	if err != nil {
		return fail(c.Stderr, "error: dependency install: %v\n", err)
	}
	for _, target := range targets {
		if code := installTarget(ctx, c, target); code != 0 {
			return code
		}
	}
	return 0
}

func installTarget(ctx context.Context, c Context, target dependency.Target) int {
	switch target.Kind {
	case dependency.RepositoryKind:
		if err := registerRepository(ctx, c, target.Name); err != nil {
			return fail(c.Stderr, "error: register %s: %v\n", target.Name, err)
		}
		return 0
	case dependency.PackageKind:
		if err := installPackage(ctx, c, target.Name); err != nil {
			return fail(c.Stderr, "error: install %s: %v\n", target.Name, err)
		}
		return 0
	case dependency.ApplicationKind:
		if err := installApp(ctx, c, target.Name); err != nil {
			return fail(c.Stderr, "error: app install: %v\n", err)
		}
		return 0
	default:
		return fail(c.Stderr, "error: unknown dependency kind: %s\n", target.Kind)
	}
}

func artifactResolve(c Context, path, asset string) int {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return fail(c.Stderr, "error: artifact resolve: %v\n", err)
	}
	a, i, _, err := resolve.FromGitHubRelease(raw, asset)
	if err != nil {
		return fail(c.Stderr, "error: artifact resolve: %v\n", err)
	}
	out := resolved{
		FileName:       a.FileName,
		Version:        a.Version,
		DownloadURL:    a.DownloadURL,
		Algorithm:      i.Algorithm,
		Digest:         i.Digest,
		MaterialSource: i.MaterialSource,
		MaterialURL:    i.MaterialURL,
	}
	if err := json.NewEncoder(c.Stdout).Encode(out); err != nil {
		return fail(c.Stderr, "error: artifact resolve: %v\n", err)
	}
	return 0
}

func v2Install(ctx context.Context, c Context, metaPath, asset, location, versionCommand string) int {
	a, i, cf, err := v2Selection(metaPath, asset)
	if err != nil {
		return fail(c.Stderr, "error: v2-install: %v\n", err)
	}
	application := v2Application(a, location, versionCommand)
	if version, err := application.Version(ctx); err == nil {
		return reportSkip(c, a.FileName, version)
	}

	artifactBytes, material, err := fetchBoth(ctx, c, a.DownloadURL, i.MaterialURL)
	if err != nil {
		return fail(c.Stderr, "error: v2-install: %v\n", err)
	}
	if err := verifyInstall(&i, cf, material, artifactBytes); err != nil {
		return fail(c.Stderr, "error: v2-install: %v\n", err)
	}
	if err := application.Install(ctx, artifactBytes); err != nil {
		return fail(c.Stderr, "error: v2-install: %v\n", err)
	}
	if err := applyTasks(ctx, c); err != nil {
		return fail(c.Stderr, "error: v2-install: task: %v\n", err)
	}
	return reportInstalled(c, a)
}

func v2Selection(metaPath, asset string) (artifact.Artifact, integrity.Integrity, checksums.File, error) {
	raw, err := os.ReadFile(filepath.Clean(metaPath))
	if err != nil {
		return artifact.Artifact{}, integrity.Integrity{}, checksums.File{}, err
	}
	return resolve.FromGitHubRelease(raw, asset)
}

func v2Application(a artifact.Artifact, location, versionCommand string) app.Application {
	return app.Application{
		Name:            a.FileName,
		Method:          app.MethodVerifiedArtifact,
		TargetVersion:   a.Version,
		InstallLocation: location,
		VersionCommand:  versionCommand,
	}.WithRunner(func(ctx context.Context, name string, args ...string) (string, error) {
		switch name {
		case "version":
			// #nosec G204 -- the version command is declared in the release metadata call
			out, err := exec.CommandContext(ctx, "sh", "-c", versionCommand).Output()
			return strings.TrimSpace(string(out)), err
		case "stage":
			// #nosec G306 -- the staged artifact must be executable after the rename
			return "", os.WriteFile(location+".stage", []byte(args[0]), 0o755)
		case "replace":
			return "", os.Rename(location+".stage", location)
		default:
			return "", fmt.Errorf("unknown operation %s", name)
		}
	})
}

func verifyInstall(i *integrity.Integrity, cf checksums.File, material, artifactBytes []byte) error {
	if i.MaterialSource == "checksums" {
		digest, err := cf.ResolveDigest(material, i.AssetName)
		if err != nil {
			return err
		}
		i.Digest = digest
	}
	return i.Verify(artifactBytes)
}

func applyTasks(ctx context.Context, c Context) error {
	for _, pending := range c.Tasks {
		if err := pending.Apply(ctx); err != nil {
			return err
		}
	}
	return nil
}

func reportSkip(c Context, name, version string) int {
	if _, err := fmt.Fprintf(c.Stdout, "skip: %s already installed (%s)\n", name, version); err != nil {
		return 1
	}
	return 0
}

func reportInstalled(c Context, a artifact.Artifact) int {
	if _, err := fmt.Fprintf(c.Stdout, "installed: %s %s\n", a.FileName, a.Version); err != nil {
		return 1
	}
	return 0
}

type fetched struct {
	url  string
	data []byte
	err  error
}

func fetchBoth(ctx context.Context, c Context, artifactURL, materialURL string) ([]byte, []byte, error) {
	urls := []string{artifactURL}
	if materialURL != "" {
		urls = append(urls, materialURL)
	}
	results := make(chan fetched, len(urls))
	for _, url := range urls {
		go fetchInto(ctx, c, url, results)
	}
	return collectFetched(results, len(urls), artifactURL)
}

func fetchInto(ctx context.Context, c Context, url string, results chan<- fetched) {
	data, err := fetch(ctx, c, url)
	results <- fetched{url: url, data: data, err: err}
}

func collectFetched(results <-chan fetched, count int, artifactURL string) ([]byte, []byte, error) {
	var artifactBytes, material []byte
	for range count {
		got := <-results
		if got.err != nil {
			return nil, nil, got.err
		}
		if got.url == artifactURL {
			artifactBytes = got.data
		} else {
			material = got.data
		}
	}
	return artifactBytes, material, nil
}

func fetch(ctx context.Context, c Context, url string) ([]byte, error) {
	if c.Fetch != nil {
		return c.Fetch(ctx, url)
	}
	return observability.ObserveFetch(ctx, "http", url, func() ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("fetch %s: status %d", url, resp.StatusCode)
		}
		return io.ReadAll(resp.Body)
	})
}
