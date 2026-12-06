package repository

import (
	"context"
	"testing"
)

func TestRepositoryCarriesPropertiesAndRegisters(t *testing.T) {
	var calls []string
	repo := Repository{
		Name:          "flathub",
		Source:        "https://dl.flathub.org/repo/flathub.flatpakrepo",
		TrustMaterial: "flathub.flatpakrepo",
	}.WithRunner(func(_ context.Context, verb string) error {
		calls = append(calls, verb)
		return nil
	})
	if repo.Name == "" || repo.Source == "" || repo.TrustMaterial == "" {
		t.Fatalf("repository lost properties: %+v", repo)
	}
	if err := repo.Register(context.Background()); err != nil {
		t.Fatalf("first register failed: %v", err)
	}
	if err := repo.Register(context.Background()); err != nil {
		t.Fatalf("rerun register failed: %v", err)
	}
	if len(calls) != 2 || calls[0] != "register" || calls[1] != "register" {
		t.Fatalf("calls = %v, want two register calls", calls)
	}
}

func TestRegisterRequiresRunner(t *testing.T) {
	repo := Repository{Name: "flathub"}
	if err := repo.Register(context.Background()); err == nil {
		t.Fatal("register without runner succeeded")
	}
}
