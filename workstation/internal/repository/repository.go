// Package repository owns the repository model: a configured package source
// that is registered once and serves several applications.
package repository

import (
	"context"
	"fmt"
)

type Repository struct {
	Name          string
	Source        string
	TrustMaterial string
	run           func(context.Context, string) error
}

func (r Repository) WithRunner(run func(context.Context, string) error) Repository {
	r.run = run
	return r
}

func (r Repository) Register(ctx context.Context) error {
	if r.run == nil {
		return fmt.Errorf("no runner configured for %s", r.Name)
	}
	return r.run(ctx, "register")
}
