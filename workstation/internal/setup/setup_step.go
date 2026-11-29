package setup

import (
	"context"
	"fmt"
)

type SetupStep struct {
	Name   string
	Target string
	Guard  bool
	run    func(context.Context, string) (bool, error)
}

func (s SetupStep) WithRunner(run func(context.Context, string) (bool, error)) SetupStep {
	s.run = run
	return s
}

func (s SetupStep) Apply(ctx context.Context) error {
	if s.run == nil {
		return fmt.Errorf("no runner configured for %s", s.Name)
	}
	applied, err := s.run(ctx, "guard")
	if err != nil {
		return err
	}
	if applied {
		return nil
	}
	_, err = s.run(ctx, "apply")
	return err
}
