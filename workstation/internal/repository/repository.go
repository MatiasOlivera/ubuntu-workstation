// Package repository owns the repository model: a configured package source
// that is registered once and serves several applications.
package repository

import (
	"context"
	"fmt"
)

// Repository is a configured source of packages that applications are
// installed from.
type Repository struct {
	Name          string
	Source        string
	TrustMaterial string
	run           func(context.Context, string) error
}

// WithRunner returns a copy of r whose registration uses run.
func (r Repository) WithRunner(run func(context.Context, string) error) Repository {
	r.run = run
	return r
}

// Register makes the source available for installs, leaving an already-configured source alone.
func (r Repository) Register(ctx context.Context) error {
	if r.run == nil {
		return fmt.Errorf("no runner configured for %s", r.Name)
	}
	return r.run(ctx, "register")
}
