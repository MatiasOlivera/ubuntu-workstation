package report

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var fixtureRoot = filepath.Join("testdata", "fixture")

var fixtureChecks = Checkers{
	Version: func(_ context.Context, _, checker string) (string, error) {
		switch checker {
		case "alpha_version":
			return "v1.2.3\n", nil
		case "beta_version":
			return "boom\n", errors.New("exit status 1")
		default:
			return "", nil
		}
	},
	Guard: func(_ context.Context, _, checker string) (string, error) {
		switch checker {
		case "alpha_guard":
			return "PRESENT\n", nil
		case "sync_guard":
			return "NOT VERIFIABLE\n", nil
		default:
			return "", nil
		}
	},
}

func golden(t *testing.T, name string) string {
	t.Helper()
	// #nosec G304 -- golden files are repository fixtures
	raw, err := os.ReadFile(filepath.Join("testdata", "golden", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(raw)
}

func checkOutput(t *testing.T, input, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("input=%s got=%q want=%q", input, got, want)
	}
}

func TestGoldenGenerators(t *testing.T) {
	ctx := t.Context()
	tests := []struct {
		name string
		run  func(out, results io.Writer) error
		file string
	}{
		{
			name: "versions",
			file: "versions.txt",
			run: func(out, results io.Writer) error {
				_, err := Versions(ctx, fixtureRoot, fixtureChecks, out, results)
				return err
			},
		},
		{
			name: "config",
			file: "config.txt",
			run: func(out, results io.Writer) error {
				_, err := Config(ctx, fixtureRoot, fixtureChecks, out, results)
				return err
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var out, results bytes.Buffer
			if err := test.run(&out, &results); err != nil {
				t.Fatalf("generate %s: %v", test.name, err)
			}
			checkOutput(t, test.name, out.String(), golden(t, test.file))
		})
	}
}

func TestGoldenAggregateAndVerdict(t *testing.T) {
	var results bytes.Buffer
	if _, err := Versions(t.Context(), fixtureRoot, fixtureChecks, io.Discard, &results); err != nil {
		t.Fatalf("versions: %v", err)
	}
	if _, err := Config(t.Context(), fixtureRoot, fixtureChecks, io.Discard, &results); err != nil {
		t.Fatalf("config: %v", err)
	}
	checkOutput(t, "results", results.String(), golden(t, "results.tsv"))

	var out bytes.Buffer
	if err := Summary(&out, strings.NewReader(golden(t, "results.tsv"))); err != nil {
		t.Fatalf("summary: %v", err)
	}
	checkOutput(t, "summary", out.String(), golden(t, "summary.txt"))
}

func TestReportMatchesCapturedOutput(t *testing.T) {
	var out bytes.Buffer
	if err := Report(t.Context(), fixtureRoot, fixtureChecks, &out); err != nil {
		t.Fatalf("report: %v", err)
	}
	checkOutput(t, "report", out.String(), golden(t, "report.txt"))
}

func TestLegacyParity(t *testing.T) {
	repoRoot := repositoryRoot(t)
	work := t.TempDir()
	copyTree(t, filepath.Join(repoRoot, "reports"), filepath.Join(work, "reports"))
	copyTree(t, fixtureRoot, work)

	legacy := runLegacyReport(t, work)
	var got bytes.Buffer
	checks := fixtureChecks
	checks.Version = func(ctx context.Context, capability, checker string) (string, error) {
		return sourceChecker(ctx, work, capability, checker)
	}
	checks.Guard = checks.Version
	if err := Report(t.Context(), work, checks, &got); err != nil {
		t.Fatalf("go report: %v", err)
	}
	checkOutput(t, "legacy parity", got.String(), legacy)
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test source")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	for _, entry := range entries {
		from := filepath.Join(src, entry.Name())
		to := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			copyTree(t, from, to)
			continue
		}
		// #nosec G304 -- copyTree only reads from the repository fixture tree
		raw, err := os.ReadFile(from)
		if err != nil {
			t.Fatalf("read %s: %v", from, err)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", to, err)
		}
		// #nosec G703 -- destination paths are built from fixture-relative names
		if err := os.WriteFile(to, raw, 0o600); err != nil {
			t.Fatalf("write %s: %v", to, err)
		}
	}
}

func runLegacyReport(t *testing.T, root string) string {
	t.Helper()
	// #nosec G204 -- the report script is copied from the repository under test
	cmd := exec.CommandContext(t.Context(), "/bin/bash", filepath.Join(root, "reports", "report.sh"))
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("legacy report: %v: %s", err, out)
	}
	return string(out)
}

func sourceChecker(ctx context.Context, root, capability, checker string) (string, error) {
	name := filepath.Base(capability) + ".sh"
	script := filepath.Join(root, "provision", capability, name)
	// #nosec G204 -- both arguments come from repository-owned manifests
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c", "source \"$1\"\n\"$2\"", "uw-check", script, checker)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	return string(out), err
}
