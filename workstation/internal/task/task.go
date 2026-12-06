package task

import (
	"context"
	"fmt"
)

// GuardResult is the observable state of a task guard.
type GuardResult string

const (
	GuardPresent       GuardResult = "PRESENT"
	GuardMissing       GuardResult = "MISSING"
	GuardNotVerifiable GuardResult = "NOT VERIFIABLE"
)

type Task struct {
	Name   string
	Target string
	run    func(context.Context, string) (GuardResult, error)
}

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
