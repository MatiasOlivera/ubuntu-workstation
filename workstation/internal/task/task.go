// Package task models imperative work in provisioning that changes machine
// state beyond installing an application.
package task

import (
	"context"
	"fmt"
)

// GuardResult is the observable state of a task guard.
type GuardResult string

const (
	// GuardPresent reports that the task's target holds.
	GuardPresent GuardResult = "PRESENT"
	// GuardMissing reports that the task's target does not hold.
	GuardMissing GuardResult = "MISSING"
	// GuardNotVerifiable reports that the command needed to check the target is absent here.
	GuardNotVerifiable GuardResult = "NOT VERIFIABLE"
)

// Task is imperative work that changes machine state beyond installing an
// application.
type Task struct {
	Name   string
	Target string
	run    func(context.Context, string) (GuardResult, error)
}

// WithRunner returns a copy of t whose guard and apply steps use run.
func (t Task) WithRunner(run func(context.Context, string) (GuardResult, error)) Task {
	t.run = run
	return t
}

// Guard reports state without applying anything.
func (t Task) Guard(ctx context.Context) (GuardResult, error) {
	if t.run == nil {
		return "", fmt.Errorf("no runner configured for %s", t.Name)
	}
	result, err := t.run(ctx, "guard")
	if err != nil {
		return "", err
	}
	switch result {
	case GuardPresent, GuardMissing, GuardNotVerifiable:
		return result, nil
	default:
		return "", fmt.Errorf("unknown guard result %q for %s", result, t.Name)
	}
}

// Apply makes the task's target hold.
func (t Task) Apply(ctx context.Context) error {
	result, err := t.Guard(ctx)
	if err != nil {
		return err
	}
	if result == GuardPresent {
		return nil
	}
	_, err = t.run(ctx, "apply")
	return err
}
