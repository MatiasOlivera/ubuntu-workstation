// Package capability routes domain verbs to capability implementations.
package capability

import (
	"context"
	"errors"
	"io"
	"os"
)

// ErrInvalidChecker signals a checker name that cannot be a shell function.
var ErrInvalidChecker = errors.New("invalid checker")

// Registry maps capability verbs to their current implementations.
type Registry struct {
	Root     string
	check    func(context.Context, string, string) (string, error)
	out      io.Writer
	repoDeps RepositoryDeps
	pkgDeps  PackageDeps
}

// New returns a registry rooted at root that uses the temporary legacy bridge.
func New(root string) Registry {
	run := repositoryRun
	return Registry{
		Root: root,
		check: func(ctx context.Context, capability, checker string) (string, error) {
			return legacyCheck(ctx, root, capability, checker)
		},
		out: os.Stdout,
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

// Version reports the installed version of a capability.
func (r Registry) Version(ctx context.Context, capability, checker string) (string, error) {
	return r.check(ctx, capability, checker)
}

// Guard reports the current guard state of a capability.
func (r Registry) Guard(ctx context.Context, capability, checker string) (string, error) {
	return r.check(ctx, capability, checker)
}
