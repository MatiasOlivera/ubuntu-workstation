package task

import (
	"context"
	"fmt"
)

type Task struct {
	Name   string
	Target string
	Guard  bool
	run    func(context.Context, string) (bool, error)
}

func (t Task) WithRunner(run func(context.Context, string) (bool, error)) Task {
	t.run = run
	return t
}

func (t Task) Apply(ctx context.Context) error {
	if t.run == nil {
		return fmt.Errorf("no runner configured for %s", t.Name)
	}
	applied, err := t.run(ctx, "guard")
	if err != nil {
		return err
	}
	if applied {
		return nil
	}
	_, err = t.run(ctx, "apply")
	return err
}
