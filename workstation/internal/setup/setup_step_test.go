package setup

import (
	"context"
	"testing"
)

func TestSetupStepCarriesTargetAndGuard(t *testing.T) {
	step := SetupStep{Name: "default login shell", Target: "zsh", Guard: true}
	if step.Name == "" || step.Target == "" {
		t.Fatalf("setup step lost its identity or target: %+v", step)
	}
	if !step.Guard {
		t.Error("setup step must know whether it is already applied")
	}
}

func TestApplySkipsWhenAlreadyApplied(t *testing.T) {
	var calls []string
	step := SetupStep{Name: "default login shell", Target: "zsh"}.WithRunner(func(_ context.Context, name string) (bool, error) {
		calls = append(calls, name)
		return true, nil
	})
	if err := step.Apply(context.Background()); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if len(calls) != 1 || calls[0] != "guard" {
		t.Fatalf("calls = %v, want only guard", calls)
	}
}

func TestApplyRunsWhenNotApplied(t *testing.T) {
	var calls []string
	step := SetupStep{Name: "default login shell", Target: "zsh"}.WithRunner(func(_ context.Context, name string) (bool, error) {
		calls = append(calls, name)
		return name == "apply", nil
	})
	if err := step.Apply(context.Background()); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if len(calls) != 2 || calls[0] != "guard" || calls[1] != "apply" {
		t.Fatalf("calls = %v, want guard then apply", calls)
	}
}
