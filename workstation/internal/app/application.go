// Package app models software the workstation definition manages.
package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// InstallMethod says how an application gets onto the machine.
type InstallMethod uint8

const (
	// MethodScript installs an application by running its provision script.
	MethodScript InstallMethod = iota
	// MethodVerifiedArtifact installs an application from an integrity-checked download.
	MethodVerifiedArtifact
)

// Application is a piece of software the workstation definition manages.
type Application struct {
	Name            string
	Method          InstallMethod
	Source          string
	TargetVersion   string
	InstallLocation string
	VersionCommand  string
	run             func(context.Context, string, ...string) (string, error)
}

// ErrNotInstalled reports that the application has no current version.
var ErrNotInstalled = errors.New("not installed")

// WithRunner returns a copy of a whose operations use run.
func (a Application) WithRunner(run func(context.Context, string, ...string) (string, error)) Application {
	a.run = run
	return a
}

// Version reports the installed version right now.
func (a Application) Version(ctx context.Context) (string, error) {
	v, err := a.exec(ctx, "version", a.VersionCommand)
	v = strings.TrimSpace(v)
	if err != nil || v == "" {
		return "", fmt.Errorf("%w: %s", ErrNotInstalled, a.Name)
	}
	return v, nil
}

// Install makes the application's desired state true.
func (a Application) Install(ctx context.Context, verified []byte) error {
	if version, err := a.Version(ctx); err == nil && version != "" {
		return nil
	}
	if _, err := a.exec(ctx, "stage", string(verified)); err != nil {
		return err
	}
	_, err := a.exec(ctx, "replace", a.InstallLocation)
	return err
}

func (a Application) exec(ctx context.Context, name string, args ...string) (string, error) {
	if a.run != nil {
		return a.run(ctx, name, args...)
	}
	if name != "version" {
		return "", fmt.Errorf("no runner configured for %s", name)
	}
	// #nosec G204 -- the version command is declared in the workstation definition
	cmd := exec.CommandContext(ctx, "sh", "-c", a.VersionCommand)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
