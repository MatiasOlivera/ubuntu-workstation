// Package capability routes domain verbs to capability implementations.
package capability

import (
	"context"
	"errors"
)

// ErrInvalidChecker signals a checker name that cannot be a shell function.
var ErrInvalidChecker = errors.New("invalid checker")

// Registry maps capability verbs to their current implementations.
type Registry struct {
	Root  string
	check func(context.Context, string, string) (string, error)
}

// New returns a registry rooted at root that uses the temporary legacy bridge.
func New(root string) Registry {
	return Registry{
		Root: root,
		check: func(ctx context.Context, capability, checker string) (string, error) {
			return legacyCheck(ctx, root, capability, checker)
		},
	}
}

// WithRunner returns a registry that uses the supplied check runner.
func (r Registry) WithRunner(run func(context.Context, string, string) (string, error)) Registry {
	r.check = run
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
