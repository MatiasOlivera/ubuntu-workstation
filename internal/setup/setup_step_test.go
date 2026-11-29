package setup

import "testing"

func TestSetupStepCarriesTargetAndGuard(t *testing.T) {
	step := SetupStep{Name: "default login shell", Target: "zsh", Guard: true}
	if step.Name == "" || step.Target == "" {
		t.Fatalf("setup step lost its identity or target: %+v", step)
	}
	if !step.Guard {
		t.Error("setup step must know whether it is already applied")
	}
}
