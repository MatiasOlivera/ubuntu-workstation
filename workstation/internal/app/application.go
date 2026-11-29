package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type InstallMethod uint8

const (
	MethodScript InstallMethod = iota
	MethodVerifiedArtifact
)

type Application struct {
	Name            string
	Method          InstallMethod
	Source          string
	TargetVersion   string
	InstallLocation string
	VersionCommand  string
	run             func(context.Context, string, ...string) (string, error)
}

var ErrNotInstalled = errors.New("not installed")

func (a Application) WithRunner(run func(context.Context, string, ...string) (string, error)) Application {
	a.run = run
	return a
}

func (a Application) Version(ctx context.Context) (string, error) {
	v, err := a.exec(ctx, "version", a.VersionCommand)
	v = strings.TrimSpace(v)
	if err != nil || v == "" {
		return "", fmt.Errorf("%w: %s", ErrNotInstalled, a.Name)
	}
	return v, nil
}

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
	cmd := exec.CommandContext(ctx, "sh", "-c", a.VersionCommand)
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
