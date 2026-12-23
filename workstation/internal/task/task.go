// Package task models imperative work in provisioning that changes machine
// state beyond installing an application.
package task

import (
	"context"
	"errors"
	"fmt"
)

// ErrInvalidObservation signals a guard result or conformance role outside the domain values.
var ErrInvalidObservation = errors.New("invalid observation")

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

// ConformanceRole distinguishes verdict-bearing observations from advisory ones.
type ConformanceRole string

const (
	// RoleConformance means the observation contributes to conformance.
	RoleConformance ConformanceRole = "CONFORMANCE"
	// RoleInformational means the observation is visible but does not contribute to conformance.
	RoleInformational ConformanceRole = "INFORMATIONAL"
)

// Observation combines a guard result with the role that determines its effect on conformance.
type Observation struct {
	result GuardResult
	role   ConformanceRole
}

// NewObservation constructs an observation from a guard result and conformance role.
func NewObservation(result GuardResult, role ConformanceRole) (Observation, error) {
	switch result {
	case GuardPresent, GuardMissing, GuardNotVerifiable:
	default:
		return Observation{}, fmt.Errorf("%w: guard result %q", ErrInvalidObservation, result)
	}
	switch role {
	case RoleConformance, RoleInformational:
	default:
		return Observation{}, fmt.Errorf("%w: conformance role %q", ErrInvalidObservation, role)
	}
	return Observation{result: result, role: role}, nil
}

// Result returns the observation's guard result.
func (o Observation) Result() GuardResult { return o.result }

// Role returns the observation's conformance role.
func (o Observation) Role() ConformanceRole { return o.role }

// AffectsConformance reports whether the observation contributes to the verdict.
func (o Observation) AffectsConformance() bool { return o.role == RoleConformance }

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
