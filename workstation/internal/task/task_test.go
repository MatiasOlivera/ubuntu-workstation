package task

import (
	"context"
	"errors"
	"testing"
)

func TestObservationPairsGuardResultWithConformanceRole(t *testing.T) {
	tests := []struct {
		name       string
		result     GuardResult
		role       ConformanceRole
		wantAffect bool
	}{
		{"required present", GuardPresent, RoleConformance, true},
		{"required missing", GuardMissing, RoleConformance, true},
		{"required not verifiable", GuardNotVerifiable, RoleConformance, true},
		{"informational present", GuardPresent, RoleInformational, false},
		{"informational missing", GuardMissing, RoleInformational, false},
		{"informational not verifiable", GuardNotVerifiable, RoleInformational, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			observation, err := NewObservation(test.result, test.role)
			if err != nil {
				t.Fatalf("new observation result=%q role=%q: %v", test.result, test.role, err)
			}
			if got := observation.Result(); got != test.result {
				t.Errorf("result=%q want=%q", got, test.result)
			}
			if got := observation.Role(); got != test.role {
				t.Errorf("role=%q want=%q", got, test.role)
			}
			if got := observation.AffectsConformance(); got != test.wantAffect {
				t.Errorf("affects conformance=%t want=%t", got, test.wantAffect)
			}
		})
	}
}

func TestNewObservationRejectsUnknownValues(t *testing.T) {
	tests := []struct {
		name   string
		result GuardResult
		role   ConformanceRole
	}{
		{"unknown result", GuardResult("BOGUS"), RoleConformance},
		{"unknown role", GuardPresent, ConformanceRole("BOGUS")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewObservation(test.result, test.role); !errors.Is(err, ErrInvalidObservation) {
				t.Errorf("result=%q role=%q error=%v want %v", test.result, test.role, err, ErrInvalidObservation)
			}
		})
	}
}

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
