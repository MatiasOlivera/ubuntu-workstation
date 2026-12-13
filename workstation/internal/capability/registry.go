// Package capability routes domain verbs to capability implementations.
package capability

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
)

// ErrInvalidChecker signals a checker name that cannot be a shell function.
var ErrInvalidChecker = errors.New("invalid checker")

// Registry maps capability verbs to their current implementations.
type Registry struct {
	Root     string
	check    func(context.Context, string, string) (string, error)
	out      io.Writer
	errOut   io.Writer
	in       io.Reader
	repoDeps RepositoryDeps
	pkgDeps  PackageDeps
	taskDeps TaskDeps
	appDeps  AppDeps
}

// New returns a registry rooted at root that uses the temporary legacy bridge.
func New(root string) Registry {
	run := repositoryRun
	return Registry{
		Root: root,
		check: func(ctx context.Context, capability, checker string) (string, error) {
			return legacyCheck(ctx, root, capability, checker)
		},
		out:      os.Stdout,
		errOut:   os.Stderr,
		in:       os.Stdin,
		taskDeps: defaultTaskDeps(),
		appDeps:  defaultAppDeps(),
		repoDeps: RepositoryDeps{
			Run:   run,
			Fetch: repositoryFetch,
			Facts: func(ctx context.Context) (string, string, error) {
				return repositoryFacts(ctx, run)
			},
		},
		pkgDeps: PackageDeps{
			Status:  packageStatus,
			Install: packageInstall,
		},
	}
}

// WithRunner returns a registry that uses the supplied check runner.
func (r Registry) WithRunner(run func(context.Context, string, string) (string, error)) Registry {
	r.check = run
	return r
}

// WithOutput returns a registry that writes capability status to w.
func (r Registry) WithOutput(w io.Writer) Registry {
	r.out = w
	return r
}

// WithErrorOutput returns a registry that writes task diagnostics to w.
func (r Registry) WithErrorOutput(w io.Writer) Registry {
	r.errOut = w
	return r
}

// WithInput returns a registry that reads interactive task input from in.
func (r Registry) WithInput(in io.Reader) Registry {
	r.in = in
	return r
}

// WithTaskDeps returns a registry whose task capabilities use deps.
func (r Registry) WithTaskDeps(deps TaskDeps) Registry {
	r.taskDeps = deps
	return r
}

// WithRepositoryDeps returns a registry whose registrations use deps.
func (r Registry) WithRepositoryDeps(deps RepositoryDeps) Registry {
	r.repoDeps = deps
	return r
}

// WithPackageDeps returns a registry whose package installs use deps.
func (r Registry) WithPackageDeps(deps PackageDeps) Registry {
	r.pkgDeps = deps
	return r
}

// WithAppDeps returns a registry whose application capabilities use deps.
func (r Registry) WithAppDeps(deps AppDeps) Registry {
	r.appDeps = deps
	return r
}

// Version reports the installed version of a capability.
func (r Registry) Version(ctx context.Context, capability, checker string) (string, error) {
	if v, ok, err := r.appVersionLine(ctx, capability); ok {
		return v, err
	}
	return r.check(ctx, capability, checker)
}

func (r Registry) appVersionLine(ctx context.Context, capability string) (string, bool, error) {
	name, ok := strings.CutPrefix(capability, "application/")
	if !ok {
		return "", false, nil
	}
	spec, ok := applicationByName[name]
	if !ok {
		return "", false, nil
	}
	v, err := spec.version(ctx, r)
	if err != nil {
		return "", true, err
	}
	if v != "" && !strings.HasSuffix(v, "\n") {
		v += "\n"
	}
	return v, true, nil
}

// Guard reports the current guard state of a capability. Migrated tasks and
// applications use their Go implementation; unmigrated capabilities use the legacy bridge.
func (r Registry) Guard(ctx context.Context, capability, checker string) (string, error) {
	if state, ok, err := r.appGuardLine(ctx, capability); ok {
		return state, err
	}
	name, ok := strings.CutPrefix(capability, "task/")
	if !ok {
		return r.check(ctx, capability, checker)
	}
	spec, ok := taskByName[name]
	if !ok {
		return r.check(ctx, capability, checker)
	}
	result, err := spec.guard(ctx, r)
	if err != nil {
		return "", err
	}
	return string(result) + "\n", nil
}

func (r Registry) appGuardLine(ctx context.Context, capability string) (string, bool, error) {
	name, ok := strings.CutPrefix(capability, "application/")
	if !ok {
		return "", false, nil
	}
	spec, ok := applicationByName[name]
	if !ok || spec.guard == nil {
		return "", false, nil
	}
	result, err := spec.guard(ctx, r)
	if err != nil {
		return "", true, err
	}
	return string(result) + "\n", true, nil
}
