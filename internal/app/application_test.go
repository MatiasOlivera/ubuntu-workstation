package app

import "testing"

func TestApplicationCarriesDesiredState(t *testing.T) {
	a := Application{
		Name:           "bun",
		Method:         MethodVerifiedArtifact,
		Source:         "oven-sh/bun",
		TargetVersion:  "latest",
		InstallLocation: "~/.bun/bin",
		VersionCommand: "bun --version",
	}
	if a.Name != "bun" || a.Method != MethodVerifiedArtifact {
		t.Fatalf("application lost its identity or method: %+v", a)
	}
	if a.VersionCommand == "" {
		t.Error("application must declare how to read its installed version")
	}
}
