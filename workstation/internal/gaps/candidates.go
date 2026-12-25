package gaps

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
)

var appImageExec = regexp.MustCompile(`(?i)^Exec=.*\.appimage`)

func aptCandidates(ctx context.Context, deps Deps) []string {
	out, err := deps.Run(ctx, "apt-mark", "showmanual")
	if err != nil {
		return nil
	}
	return uniqueLines(out)
}

func snapCandidates(ctx context.Context, deps Deps) []string {
	out, err := deps.Run(ctx, "snap", "list")
	if err != nil {
		return nil
	}
	var names []string
	for i, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if i == 0 {
			continue
		}
		if fields := strings.Fields(line); len(fields) > 0 {
			names = append(names, fields[0])
		}
	}
	return uniqueSorted(names)
}

func flatpakCandidates(ctx context.Context, deps Deps) []string {
	out, err := deps.Run(ctx, "flatpak", "list", "--app", "--columns=application")
	if err != nil {
		return nil
	}
	return uniqueLines(out)
}

func appimageCandidates(_ context.Context, deps Deps) []string {
	home := deps.Getenv("HOME")
	var candidates []string
	if home != "" {
		candidates = append(candidates, appimageFiles(deps, filepath.Join(home, "Applications"), 2)...)
		candidates = append(candidates, appimageFiles(deps, filepath.Join(home, ".local", "bin"), 2)...)
		candidates = append(candidates, appimageExecs(deps, filepath.Join(home, ".local", "share", "applications"))...)
	}
	candidates = append(candidates, appimageFiles(deps, "/opt", 2)...)
	candidates = append(candidates, appimageFiles(deps, "/usr/local/bin", 2)...)
	candidates = append(candidates, appimageExecs(deps, "/usr/share/applications")...)
	return uniqueBasenames(candidates)
}

func appimageFiles(deps Deps, dir string, depth int) []string {
	if depth < 0 {
		return nil
	}
	entries, err := deps.ReadDir(dir)
	if err != nil {
		return nil
	}
	var found []string
	for _, name := range entries {
		found = append(found, appimageEntry(deps, dir, name, depth)...)
	}
	return found
}

func appimageEntry(deps Deps, dir, name string, depth int) []string {
	path := filepath.Join(dir, name)
	info, err := deps.Stat(path)
	if err != nil {
		return nil
	}
	if info.IsDir() {
		return appimageFiles(deps, path, depth-1)
	}
	if isAppImage(name) {
		return []string{path}
	}
	return nil
}

func appimageExecs(deps Deps, dir string) []string {
	entries, err := deps.ReadDir(dir)
	if err != nil {
		return nil
	}
	var found []string
	for _, name := range entries {
		data, err := deps.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		found = append(found, appimageExecLines(data)...)
	}
	return found
}

func appimageExecLines(data []byte) []string {
	var found []string
	for _, line := range strings.Split(string(data), "\n") {
		if appImageExec.MatchString(line) {
			found = append(found, appimageExecPath(line))
		}
	}
	return found
}

func isAppImage(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".appimage")
}

// appimageExecPath stops a quoted desktop-entry path at its first unescaped
// quote and unescapes the characters desktop-entry quoting protects.
func appimageExecPath(line string) string {
	value, ok := strings.CutPrefix(line, "Exec=")
	if !ok {
		return ""
	}
	if !strings.HasPrefix(value, `"`) {
		field, _, _ := strings.Cut(value, " ")
		return field
	}
	return unquoteExec(value[1:])
}

func unquoteExec(value string) string {
	out := make([]rune, 0, len(value))
	escaped := false
	for _, char := range value {
		if escaped {
			out = append(out, escapedExecChar(char)...)
			escaped = false
			continue
		}
		if char == '\\' {
			escaped = true
			continue
		}
		if char == '"' {
			break
		}
		out = append(out, char)
	}
	return string(out)
}

func escapedExecChar(char rune) []rune {
	if char == '\\' || char == '"' || char == '$' || char == '`' {
		return []rune{char}
	}
	return []rune{'\\', char}
}

func uniqueBasenames(paths []string) []string {
	names := make([]string, 0, len(paths))
	for _, path := range paths {
		names = append(names, filepath.Base(path))
	}
	return uniqueSorted(names)
}

func aptVersion(ctx context.Context, deps Deps, pkg string) string {
	out, err := deps.Run(ctx, "dpkg-query", "-W", "-f=${Version}", pkg)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

func snapVersion(ctx context.Context, deps Deps, name string) string {
	out, err := deps.Run(ctx, "snap", "list", name)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) < 2 {
		return ""
	}
	fields := strings.Fields(lines[1])
	if len(fields) < 2 {
		return ""
	}
	return fields[1]
}

func flatpakVersion(ctx context.Context, deps Deps, ref string) string {
	out, err := deps.Run(ctx, "flatpak", "info", ref)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		if version, ok := strings.CutPrefix(line, "Version: "); ok {
			return version
		}
	}
	return ""
}

func appimageVersion(_ context.Context, _ Deps, name string) string {
	return name
}
