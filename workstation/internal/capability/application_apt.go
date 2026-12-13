package capability

import (
	"context"
	"fmt"
	"strings"
)

type aptAppConfig struct {
	name       string
	aptPkgs    []string
	dpkgPkg    string
	rawDpkgVer bool
	bin        string
	verArgs    []string
	altBin     string
	post       func(context.Context, Registry) error
}

func init() {
	configs := []aptAppConfig{
		{name: "beekeeper-studio", aptPkgs: []string{"beekeeper-studio"}, dpkgPkg: "beekeeper-studio"},
		{name: "chrome", aptPkgs: []string{"google-chrome-stable"}, bin: "google-chrome", verArgs: []string{"--version"}, altBin: "google-chrome-stable"},
		{name: "curl", aptPkgs: []string{"curl"}, bin: "curl", verArgs: []string{"--version"}},
		{name: "cursor-ide", aptPkgs: []string{"cursor"}, dpkgPkg: "cursor"},
		{
			name:    "docker",
			aptPkgs: []string{"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin"},
			bin:     "docker",
			verArgs: []string{"--version"},
			post:    addUserToGroup("docker"),
		},
		{name: "docker-compose", aptPkgs: []string{"docker-compose-plugin"}, bin: "docker", verArgs: []string{"compose", "version"}},
		{name: "flatpak", aptPkgs: []string{"flatpak"}, bin: "flatpak", verArgs: []string{"--version"}},
		{name: "fsearch", aptPkgs: []string{"fsearch"}, dpkgPkg: "fsearch"},
		{name: "fuse", aptPkgs: []string{"libfuse2t64"}, dpkgPkg: "libfuse2t64"},
		{name: "git", aptPkgs: []string{"git"}, bin: "git", verArgs: []string{"--version"}},
		{name: "github-cli", aptPkgs: []string{"gh"}, bin: "gh", verArgs: []string{"--version"}},
		{name: "gnome-browser-connector", aptPkgs: []string{"gnome-browser-connector"}, dpkgPkg: "gnome-browser-connector"},
		{name: "keyring", aptPkgs: []string{"libsecret-tools"}, dpkgPkg: "libsecret-tools", rawDpkgVer: true},
		{name: "make", aptPkgs: []string{"make"}, bin: "make", verArgs: []string{"--version"}},
		{name: "pip", aptPkgs: []string{"python3-pip"}, bin: "pip3", verArgs: []string{"--version"}},
		{
			name:    "pipx",
			aptPkgs: []string{"pipx"},
			bin:     "pipx",
			verArgs: []string{"--version"},
			post: func(ctx context.Context, r Registry) error {
				return r.runAppStream(ctx, "pipx", "ensurepath")
			},
		},
		{name: "pulseaudio-utils", aptPkgs: []string{"pulseaudio-utils"}, bin: "pactl", verArgs: []string{"--version"}},
		{
			name:    "sbx",
			aptPkgs: []string{"docker-sbx"},
			bin:     "sbx",
			verArgs: []string{"--version"},
			post:    installSBXPost,
		},
		{name: "spotify", aptPkgs: []string{"spotify-client"}, dpkgPkg: "spotify-client"},
		{name: "synaptic", aptPkgs: []string{"synaptic"}, dpkgPkg: "synaptic"},
		{name: "timeshift", aptPkgs: []string{"timeshift"}, bin: "timeshift", verArgs: []string{"--version"}},
		{name: "vscode", aptPkgs: []string{"code"}, bin: "code", verArgs: []string{"--version"}},
		{name: "zoxide", aptPkgs: []string{"zoxide"}, bin: "zoxide", verArgs: []string{"--version"}},
	}

	for _, cfg := range configs {
		registerApplications(cfg.spec())
	}
}

func (c aptAppConfig) spec() applicationSpec {
	return applicationSpec{
		name:    c.name,
		version: c.version,
		install: c.install,
	}
}

func (c aptAppConfig) version(ctx context.Context, r Registry) (string, error) {
	if c.dpkgPkg != "" {
		v, err := dpkgVersion(ctx, r, c.dpkgPkg)
		if err != nil {
			return "", err
		}
		if c.rawDpkgVer {
			return strings.TrimPrefix(v, "Version: "), nil
		}
		return v, nil
	}
	v, err := commandVersion(ctx, r, c.bin, c.verArgs...)
	if err == nil {
		return v, nil
	}
	if c.altBin != "" {
		return commandVersion(ctx, r, c.altBin, c.verArgs...)
	}
	return "", err
}

func (c aptAppConfig) install(ctx context.Context, r Registry) error {
	if ver, err := c.version(ctx, r); err == nil && ver != "" {
		return r.writeAppSkip(c.name, ver)
	}
	args := append([]string{"sudo", "apt", "install", "-y"}, c.aptPkgs...)
	if err := r.runAppStream(ctx, args...); err != nil {
		return fmt.Errorf("apt install %s: %w", c.name, err)
	}
	if c.post != nil {
		return c.post(ctx, r)
	}
	return nil
}

func addUserToGroup(group string) func(context.Context, Registry) error {
	return func(ctx context.Context, r Registry) error {
		if err := r.runAppStream(ctx, "sudo", "groupadd", "-f", group); err != nil {
			return err
		}
		user := ""
		if r.appDeps.Getenv != nil {
			user = r.appDeps.Getenv("USER")
		}
		if user == "" {
			return nil
		}
		return r.runAppStream(ctx, "sudo", "usermod", "-aG", group, user)
	}
}

func installSBXPost(ctx context.Context, r Registry) error {
	if err := addUserToGroup("kvm")(ctx, r); err != nil {
		return err
	}
	_, err := fmt.Fprintln(r.appOut(), "next: sign in with sbx login (browser OAuth), re-login for the kvm group")
	return err
}
