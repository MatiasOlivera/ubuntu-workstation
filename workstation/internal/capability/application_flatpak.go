package capability

import (
	"context"
	"fmt"
	"strings"
)

type flatpakAppConfig struct {
	name   string
	refs   []string
	prefix string
}

func init() {
	configs := []flatpakAppConfig{
		{name: "discord", refs: []string{"com.discordapp.Discord"}},
		{name: "obs", refs: []string{"com.obsproject.Studio"}},
		{
			name: "obs-plugins",
			refs: []string{
				"com.obsproject.Studio.Plugin.SceneSwitcher",
				"com.obsproject.Studio.Plugin.AdvancedMasks",
				"com.obsproject.Studio.Plugin.MoveTransition",
				"com.obsproject.Studio.Plugin.PipeWireAudioCapture",
				"com.obsproject.Studio.Plugin.SourceClone",
				"com.obsproject.Studio.Plugin.StrokeGlowShadow",
				"com.obsproject.Studio.Plugin.SourceCopy",
			},
			prefix: "com.obsproject.studio.plugin",
		},
		{name: "obsidian", refs: []string{"md.obsidian.Obsidian"}},
		{name: "postman", refs: []string{"com.getpostman.Postman"}},
	}

	for _, cfg := range configs {
		registerApplications(cfg.spec())
	}
}

func (c flatpakAppConfig) spec() applicationSpec {
	return applicationSpec{
		name:    c.name,
		version: c.version,
		install: c.install,
	}
}

func (c flatpakAppConfig) version(ctx context.Context, r Registry) (string, error) {
	if c.prefix != "" {
		out, err := r.runApp(ctx, "flatpak", "list")
		if err != nil {
			return "", err
		}
		return firstMatchingLine(out, c.prefix, c.name)
	}
	out, err := r.runApp(ctx, "flatpak", "info", c.refs[0])
	if err != nil {
		return "", err
	}
	return firstMatchingLine(out, "version:", c.name)
}

func firstMatchingLine(out, substr, name string) (string, error) {
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(strings.ToLower(line), substr) {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				return trimmed, nil
			}
		}
	}
	return "", fmt.Errorf("%s not installed", name)
}

func (c flatpakAppConfig) install(ctx context.Context, r Registry) error {
	if ver, err := c.version(ctx, r); err == nil && ver != "" {
		return r.writeAppSkip(c.name, ver)
	}
	if r.appDeps.Getenv != nil && r.appDeps.Getenv("FLATHUB_AVAILABLE") == "0" {
		_, err := fmt.Fprintln(r.appOut(), "skip: flathub unreachable")
		return err
	}
	args := append([]string{"sudo", "flatpak", "install", "flathub", "-y"}, c.refs...)
	if err := r.runAppStream(ctx, args...); err != nil {
		_, writeErr := fmt.Fprintln(r.appOut(), "skip: flathub unreachable")
		return writeErr
	}
	return nil
}
