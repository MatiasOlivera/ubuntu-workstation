package capability

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
	domaintask "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

// ErrUnknownApplication signals an application name that has no Go implementation.
var ErrUnknownApplication = errors.New("unknown application")

// ErrUnsupportedAppVerb signals an application verb (such as apply or guard)
// requested for an application that does not define configuration state.
var ErrUnsupportedAppVerb = errors.New("unsupported application verb")

// CommandLock grants exclusive use of resource until its release function runs.
type CommandLock func(context.Context, string) (func(), error)

// AppDeps carries the external operations used by application capabilities.
// Tests replace them to assert the commands, downloads and checks produced.
type AppDeps struct {
	Run      func(context.Context, Exec) (string, error)
	LookPath func(string) (string, error)
	Fetch    func(context.Context, string) ([]byte, error)
	ReadFile func(string) ([]byte, error)
	Stat     func(string) (os.FileInfo, error)
	Getenv   func(string) string
	Arch     func() string
	OS       func() string
}

type applicationSpec struct {
	name    string
	version func(context.Context, Registry) (string, error)
	install func(context.Context, Registry) error
	apply   func(context.Context, Registry) error
	guard   func(context.Context, Registry) (domaintask.GuardResult, error)
}

var applicationByName = map[string]applicationSpec{}

func registerApplications(specs ...applicationSpec) {
	for _, spec := range specs {
		applicationByName[spec.name] = spec
	}
}

func defaultAppDeps() AppDeps {
	return AppDeps{
		Run:      appExec,
		LookPath: exec.LookPath,
		Fetch:    appFetch,
		ReadFile: os.ReadFile,
		Stat:     os.Stat,
		Getenv:   os.Getenv,
		Arch:     func() string { return runtime.GOARCH },
		OS:       func() string { return runtime.GOOS },
	}
}

// WithCommandLock returns a registry whose package-manager commands acquire
// their serialized resource through lock before running.
func (r Registry) WithCommandLock(lock CommandLock) Registry {
	run := r.appDeps.Run
	if run == nil || lock == nil {
		return r
	}
	r.appDeps.Run = func(ctx context.Context, spec Exec) (string, error) {
		resource := observability.CommandResource(spec.Args)
		if resource == "" {
			return run(ctx, spec)
		}
		release, err := lock(ctx, resource)
		if err != nil {
			return "", err
		}
		defer release()
		return run(ctx, spec)
	}
	return r
}

// InstallApp installs the named application capability.
func (r Registry) InstallApp(ctx context.Context, name string) error {
	spec, ok := applicationByName[name]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownApplication, name)
	}
	return spec.install(ctx, r)
}

// VersionApp reports the installed version of the named application capability.
func (r Registry) VersionApp(ctx context.Context, name string) (string, error) {
	spec, ok := applicationByName[name]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownApplication, name)
	}
	return spec.version(ctx, r)
}

// ApplyApp applies configuration for the named application capability.
func (r Registry) ApplyApp(ctx context.Context, name string) error {
	spec, ok := applicationByName[name]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownApplication, name)
	}
	if spec.apply == nil {
		return fmt.Errorf("%w: apply %s", ErrUnsupportedAppVerb, name)
	}
	return spec.apply(ctx, r)
}

// GuardApp reports the configuration guard state of the named application capability.
func (r Registry) GuardApp(ctx context.Context, name string) (domaintask.GuardResult, error) {
	spec, ok := applicationByName[name]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownApplication, name)
	}
	if spec.guard == nil {
		return "", fmt.Errorf("%w: guard %s", ErrUnsupportedAppVerb, name)
	}
	return spec.guard(ctx, r)
}

func appExec(ctx context.Context, spec Exec) (string, error) {
	var out bytes.Buffer
	err := observability.ObserveCommand(ctx, spec.Args, func() error {
		// #nosec G204 -- command and arguments come from the application catalog
		cmd := exec.CommandContext(ctx, spec.Args[0], spec.Args[1:]...)
		if spec.Stdin != "" {
			cmd.Stdin = strings.NewReader(spec.Stdin)
		}
		if len(spec.Env) > 0 {
			cmd.Env = append(os.Environ(), spec.Env...)
		}
		if spec.Out != nil || spec.Err != nil {
			cmd.Stdout = spec.Out
			cmd.Stderr = spec.Err
			return cmd.Run()
		}
		cmd.Stdout = &out
		return cmd.Run()
	})
	return out.String(), err
}

func appFetch(ctx context.Context, url string) ([]byte, error) {
	return observability.ObserveFetch(ctx, "http", url, func() ([]byte, error) {
		// Large release artifacts can exceed a fixed timeout; ctx bounds the request.
		return appFetchWithRetry(ctx, &http.Client{}, url)
	})
}

func appFetchWithRetry(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := waitRetry(ctx, attempt); err != nil {
			return nil, err
		}
		body, err := appFetchOnce(ctx, client, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("fetch %s: %w", url, lastErr)
}

func waitRetry(ctx context.Context, attempt int) error {
	if attempt == 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(attempt) * time.Second):
		return nil
	}
}

func appFetchOnce(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", url, err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	body, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch %s: status %d", url, resp.StatusCode)
	}
	return body, readErr
}

func (r Registry) appOut() io.Writer {
	if r.out != nil {
		return r.out
	}
	return io.Discard
}

func (r Registry) appErrOut() io.Writer {
	if r.errOut != nil {
		return r.errOut
	}
	return io.Discard
}

func (r Registry) runApp(ctx context.Context, args ...string) (string, error) {
	return r.appDeps.Run(ctx, Exec{Args: args})
}

func (r Registry) runAppStream(ctx context.Context, args ...string) error {
	_, err := r.appDeps.Run(ctx, Exec{
		Args: args,
		Out:  r.appOut(),
		Err:  r.appErrOut(),
	})
	return err
}

func (r Registry) writeAppSkip(name, version string) error {
	if version != "" {
		_, err := fmt.Fprintf(r.appOut(), "skip: %s already installed (%s)\n", name, version)
		return err
	}
	_, err := fmt.Fprintf(r.appOut(), "skip: %s already installed\n", name)
	return err
}

func (r Registry) hasCommand(name string) bool {
	if r.appDeps.LookPath == nil {
		return false
	}
	_, err := r.appDeps.LookPath(name)
	return err == nil
}

func (r Registry) homeDir() string {
	if r.appDeps.Getenv != nil {
		if h := r.appDeps.Getenv("HOME"); h != "" {
			return h
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

func dpkgVersion(ctx context.Context, r Registry, pkg string) (string, error) {
	out, err := r.runApp(ctx, "dpkg-query", "-W", "-f=${Version}\n", pkg)
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(out)
	if v == "" {
		return "", fmt.Errorf("empty version for %s", pkg)
	}
	return "Version: " + v, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return s
}

func commandVersion(ctx context.Context, r Registry, bin string, args ...string) (string, error) {
	if !r.hasCommand(bin) {
		return "", fmt.Errorf("%s not found", bin)
	}
	cmdArgs := append([]string{bin}, args...)
	out, err := r.runApp(ctx, cmdArgs...)
	if err != nil {
		return "", err
	}
	v := firstLine(out)
	if v == "" {
		return "", fmt.Errorf("empty version from %s", bin)
	}
	return v, nil
}
