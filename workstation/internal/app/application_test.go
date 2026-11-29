package app

import (
	"context"
	"errors"
	"testing"
)

func baseApplication() Application {
	return Application{
		Name:            "bun",
		Method:          MethodVerifiedArtifact,
		Source:          "oven-sh/bun",
		TargetVersion:   "latest",
		InstallLocation: "~/.bun/bin",
		VersionCommand:  "bun --version",
	}
}

func TestApplicationCarriesDesiredState(t *testing.T) {
	a := baseApplication()
	if a.Name != "bun" || a.Method != MethodVerifiedArtifact {
		t.Fatalf("application lost its identity or method: %+v", a)
	}
	if a.VersionCommand == "" {
		t.Error("application must declare how to read its installed version")
	}
}

func TestVersionReturnsSentinelWhenNotInstalled(t *testing.T) {
	a := baseApplication().WithRunner(func(context.Context, string, ...string) (string, error) {
		return "", nil
	})
	_, err := a.Version(context.Background())
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("error = %v, want ErrNotInstalled", err)
	}
}

func TestInstallSkipsWhenAlreadyInstalled(t *testing.T) {
	var calls []string
	a := baseApplication().WithRunner(func(_ context.Context, name string, _ ...string) (string, error) {
		calls = append(calls, name)
		if name == "version" {
			return "1.2.3", nil
		}
		return "", nil
	})
	if err := a.Install(context.Background(), []byte("verified")); err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if len(calls) != 1 || calls[0] != "version" {
		t.Fatalf("calls = %v, want only version", calls)
	}
}

func TestInstallStagesBeforeReplacing(t *testing.T) {
	var calls []string
	a := baseApplication().WithRunner(func(_ context.Context, name string, _ ...string) (string, error) {
		calls = append(calls, name)
		return "", nil
	})
	if err := a.Install(context.Background(), []byte("verified")); err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if len(calls) != 3 || calls[0] != "version" || calls[1] != "stage" || calls[2] != "replace" {
		t.Fatalf("calls = %v, want version, stage, replace", calls)
	}
}
