// Package gaps reports host-installed applications not declared by capabilities.
package gaps

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/capability"
)

//go:embed data/ubuntu-26.04.1-desktop-manifest.txt
var baseline string

var snapBase = regexp.MustCompile(`^(bare|core[0-9]*|gnome-[0-9-]+|gtk-common-themes|mesa-[0-9]+|snapd.*|firmware-updater|prompting-client|desktop-security-center|snap-store)$`)

// Deps carries the external operations used to collect a gaps inventory.
type Deps struct {
	Run      func(context.Context, ...string) (string, error)
	Getenv   func(string) string
	ReadDir  func(string) ([]string, error)
	ReadFile func(string) ([]byte, error)
	Stat     func(string) (os.FileInfo, error)
}

// Report writes the unmanaged-app inventory to out using host package managers.
func Report(ctx context.Context, out io.Writer) error {
	return From(ctx, defaultDeps(), out)
}

// From writes the unmanaged-app inventory to out using deps.
func From(ctx context.Context, deps Deps, out io.Writer) error {
	managed := capability.Managed()
	sections := []struct {
		name       string
		candidates []string
		excluded   []string
		version    func(context.Context, Deps, string) string
	}{
		{"apt", aptCandidates(ctx, deps), union(managed.Apt, strings.Fields(baseline)), aptVersion},
		{"snap", filterSnap(snapCandidates(ctx, deps)), managed.Snap, snapVersion},
		{"flatpak", flatpakCandidates(ctx, deps), managed.Flatpak, flatpakVersion},
		{"AppImage", appimageCandidates(ctx, deps), managed.AppImage, appimageVersion},
	}
	for _, section := range sections {
		if err := writeSection(ctx, out, section.name, filter(section.candidates, section.excluded), section.version, deps); err != nil {
			return err
		}
	}
	return nil
}

func defaultDeps() Deps {
	return Deps{
		Run:      runCommand,
		Getenv:   os.Getenv,
		ReadDir:  readDirNames,
		ReadFile: os.ReadFile,
		Stat:     os.Stat,
	}
}

func runCommand(ctx context.Context, args ...string) (string, error) {
	// #nosec G204 -- command and arguments are declared by the inventory
	out, err := exec.CommandContext(ctx, args[0], args[1:]...).Output()
	return string(out), err
}

func readDirNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, nil
}

func writeSection(ctx context.Context, out io.Writer, name string, candidates []string,
	version func(context.Context, Deps, string) string, deps Deps) error {
	if _, err := fmt.Fprintf(out, "\n%s\n| candidate | version |\n", name); err != nil {
		return err
	}
	if len(candidates) == 0 {
		_, err := io.WriteString(out, "none\n")
		return err
	}
	for _, candidate := range candidates {
		if _, err := fmt.Fprintf(out, "| %s | %s |\n", candidate, version(ctx, deps, candidate)); err != nil {
			return err
		}
	}
	return nil
}

func filter(candidates, excluded []string) []string {
	deny := make(map[string]struct{}, len(excluded))
	for _, name := range excluded {
		deny[name] = struct{}{}
	}
	kept := make([]string, 0, len(candidates))
	for _, name := range candidates {
		if _, ok := deny[name]; !ok {
			kept = append(kept, name)
		}
	}
	return uniqueSorted(kept)
}

func filterSnap(candidates []string) []string {
	kept := make([]string, 0, len(candidates))
	for _, name := range candidates {
		if !snapBase.MatchString(name) {
			kept = append(kept, name)
		}
	}
	return uniqueSorted(kept)
}

func union(lists ...[]string) []string {
	var all []string
	for _, list := range lists {
		all = append(all, list...)
	}
	return uniqueSorted(all)
}

// uniqueSorted mirrors the punctuation- and case-insensitive primary order of
// sort -u under the desktop locale, keeping exact bytes as a tiebreaker.
func uniqueSorted(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	sorted := slices.Clone(values)
	slices.SortFunc(sorted, compareNames)
	return slices.Compact(sorted)
}

func compareNames(a, b string) int {
	keyA, keyB := collationKey(a), collationKey(b)
	if keyA != keyB {
		return strings.Compare(keyA, keyB)
	}
	return strings.Compare(a, b)
}

func collationKey(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, value)
}

func uniqueLines(out string) []string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	var result []string
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return uniqueSorted(result)
}
