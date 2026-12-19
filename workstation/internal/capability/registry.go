// Package capability routes domain verbs to capability implementations.
package capability

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// ErrUnknownCapability signals a report capability with no Go implementation.
var ErrUnknownCapability = errors.New("unknown capability")

// Registry maps capability verbs to their current implementations.
type Registry struct {
	Root     string
	out      io.Writer
	errOut   io.Writer
	in       io.Reader
	repoDeps RepositoryDeps
	pkgDeps  PackageDeps
	taskDeps TaskDeps
	appDeps  AppDeps
}

// New returns a registry rooted at root whose capabilities use Go implementations.
func New(root string) Registry {
	run := repositoryRun
	return Registry{
		Root:     root,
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

// Version reports the installed version of an application capability.
func (r Registry) Version(ctx context.Context, capability string, _ string) (string, error) {
	name, ok := strings.CutPrefix(capability, "application/")
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownCapability, capability)
	}
	spec, ok := applicationByName[name]
	if !ok {
		return "", fmt.Errorf("%w: %s", ErrUnknownCapability, capability)
	}
	v, err := spec.version(ctx, r)
	if err != nil {
		return "", err
	}
	if v != "" && !strings.HasSuffix(v, "\n") {
		v += "\n"
	}
	return v, nil
}

// Guard reports the guard state of a task or application capability.
//
//nolint:revive // both capability trees share one report-facing guard route
func (r Registry) Guard(ctx context.Context, capability string, _ string) (string, error) {
	if name, ok := strings.CutPrefix(capability, "application/"); ok {
		spec, ok := applicationByName[name]
		if !ok || spec.guard == nil {
			return "", fmt.Errorf("%w: %s", ErrUnknownCapability, capability)
		}
		result, err := spec.guard(ctx, r)
		if err != nil {
			return "", err
		}
		return string(result) + "\n", nil
	}
	if name, ok := strings.CutPrefix(capability, "task/"); ok {
		spec, ok := taskByName[name]
		if !ok {
			return "", fmt.Errorf("%w: %s", ErrUnknownCapability, capability)
		}
		result, err := spec.guard(ctx, r)
		if err != nil {
			return "", err
		}
		return string(result) + "\n", nil
	}
	return "", fmt.Errorf("%w: %s", ErrUnknownCapability, capability)
}
