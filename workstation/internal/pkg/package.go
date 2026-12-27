// Package pkg owns the package model: a unit of software installed to satisfy
// a dependency.
package pkg

import (
	"context"
	"errors"
	"fmt"
)

// ErrNoRunner reports a package with no install runner.
var ErrNoRunner = errors.New("no install runner")

// Package is a unit of software installed to satisfy a dependency.
type Package struct {
	Name string
	run  func(context.Context) error
}

// WithRunner returns a copy of p whose installation uses run.
func (p Package) WithRunner(run func(context.Context) error) Package {
	p.run = run
	return p
}

// Install makes the package's desired state true.
func (p Package) Install(ctx context.Context) error {
	if p.run == nil {
		return fmt.Errorf("%w: %s", ErrNoRunner, p.Name)
	}
	return p.run(ctx)
}
