package task

import (
	"context"
	"testing"
)

func TestGuardReportsAllThreeStatesWithoutApplying(t *testing.T) {
	for _, want := range []GuardResult{GuardPresent, GuardMissing, GuardNotVerifiable} {
		var calls []string
		tk := Task{Name: "default login shell", Target: "zsh"}.WithRunner(func(_ context.Context, name string) (GuardResult, error) {
			calls = append(calls, name)
			return want, nil
		})
		got, err := tk.Guard(context.Background())
		if err != nil {
			t.Fatalf("guard failed for %s: %v", want, err)
		}
		if got != want {
			t.Fatalf("guard = %q, want %q", got, want)
		}
		if len(calls) != 1 || calls[0] != "guard" {
			t.Fatalf("calls = %v, want only guard", calls)
		}
	}
}

func TestGuardRejectsUnknownResult(t *testing.T) {
	tk := Task{Name: "default login shell", Target: "zsh"}.WithRunner(func(_ context.Context, _ string) (GuardResult, error) {
		return GuardResult("BOGUS"), nil
	})
	if _, err := tk.Guard(context.Background()); err == nil {
		t.Fatal("guard accepted unknown result")
	}
}

func TestApplySkipsWhenPresent(t *testing.T) {
	var calls []string
	tk := Task{Name: "default login shell", Target: "zsh"}.WithRunner(func(_ context.Context, name string) (GuardResult, error) {
		calls = append(calls, name)
		return GuardPresent, nil
	})
	if err := tk.Apply(context.Background()); err != nil {
		t.Fatalf("apply failed: %v", err)
	}
	if len(calls) != 1 || calls[0] != "guard" {
		t.Fatalf("calls = %v, want only guard", calls)
	}
}

func TestApplyRunsWhenMissingOrNotVerifiable(t *testing.T) {
	for _, state := range []GuardResult{GuardMissing, GuardNotVerifiable} {
		var calls []string
		tk := Task{Name: "default login shell", Target: "zsh"}.WithRunner(func(_ context.Context, name string) (GuardResult, error) {
			calls = append(calls, name)
			if name == "guard" {
				return state, nil
			}
			return GuardPresent, nil
		})
		if err := tk.Apply(context.Background()); err != nil {
			t.Fatalf("apply failed for %s: %v", state, err)
		}
		if len(calls) != 2 || calls[0] != "guard" || calls[1] != "apply" {
			t.Fatalf("calls for %s = %v, want guard then apply", state, calls)
		}
	}
}
