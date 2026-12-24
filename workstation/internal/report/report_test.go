package report

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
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

func TestResultLineMarksEmptyMissingSet(t *testing.T) {
	result := Result{Area: "config", Present: 1, Total: 1, Informational: 2}
	checkOutput(t, "empty missing set", result.Line(), "config\t1\t1\t0\t2\t-\n")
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
				_, err := Versions(ctx, os.DirFS(fixtureRoot), fixtureChecks, out, results)
				return err
			},
		},
		{
			name: "config",
			file: "config.txt",
			run: func(out, results io.Writer) error {
				_, err := Config(ctx, os.DirFS(fixtureRoot), fixtureChecks, out, results)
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
	if _, err := Versions(t.Context(), os.DirFS(fixtureRoot), fixtureChecks, io.Discard, &results); err != nil {
		t.Fatalf("versions: %v", err)
	}
	if _, err := Config(t.Context(), os.DirFS(fixtureRoot), fixtureChecks, io.Discard, &results); err != nil {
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
	if err := From(t.Context(), os.DirFS(fixtureRoot), fixtureChecks, &out); err != nil {
		t.Fatalf("report: %v", err)
	}
	checkOutput(t, "report", out.String(), golden(t, "report.txt"))
}

func TestSummaryExcludesNotVerifiableFromMissing(t *testing.T) {
	tests := []struct {
		name    string
		results string
		want    string
	}{
		{
			name:    "not verifiable is not missing",
			results: "config\t1\t1\t1\t2\t\n",
			want: summaryHeader +
				"| Configuration | 1 | 1 | 0 | 1 |\n" +
				"Defined state: PRESENT (1/1 automated checks; 1 not verifiable; 2 informational)\n",
		},
		{
			name:    "wrong value is missing",
			results: "config\t0\t2\t1\t2\tghostty-default\n",
			want: summaryHeader +
				"| Configuration | 2 | 0 | 1 | 1 |\n" +
				"Defined state: INCOMPLETE: ghostty-default\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := Summary(&out, strings.NewReader(test.results)); err != nil {
				t.Fatalf("results=%s summary: %v", test.results, err)
			}
			checkOutput(t, test.results, out.String(), test.want)
		})
	}
}

func TestReportRejectsInvalidManifestRows(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
	}{
		{name: "too few columns", files: map[string]string{"data/application/alpha/report.tsv": "version\talpha\n"}},
		{name: "unknown kind", files: map[string]string{"data/application/alpha/report.tsv": "other\talpha\talpha_version\n"}},
		{name: "empty label", files: map[string]string{"data/application/alpha/report.tsv": "version\t \talpha_version\n"}},
		{name: "invalid checker", files: map[string]string{"data/application/alpha/report.tsv": "version\talpha\tbad-checker\n"}},
		{name: "duplicate label", files: map[string]string{
			"data/application/alpha/report.tsv": "version\talpha\talpha_version\n",
			"data/application/beta/report.tsv":  "version\talpha\tbeta_version\n",
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for name, content := range test.files {
				fsys[name] = &fstest.MapFile{Data: []byte(content)}
			}
			checks := Checkers{
				Version: func(context.Context, string, string) (string, error) { return "", nil },
				Guard:   func(context.Context, string, string) (string, error) { return "", nil },
			}
			var out bytes.Buffer
			err := From(t.Context(), fsys, checks, &out)
			if !errors.Is(err, errInvalidManifest) {
				t.Errorf("manifest=%v got error %v want invalid report manifest", fsys, err)
			}
		})
	}
}

func TestInformationalObservationsShowEveryOutcomeWithoutChangingVerdict(t *testing.T) {
	for _, result := range []string{"PRESENT", "MISSING", "NOT VERIFIABLE"} {
		t.Run(result, func(t *testing.T) {
			fsys := fstest.MapFS{
				"data/task/credential-sync/report.tsv": &fstest.MapFile{Data: []byte("informational\tcredential-sync\tsync_guard\n")},
				"data/task/required/report.tsv":        &fstest.MapFile{Data: []byte("config\trequired-setting\trequired_guard\n")},
			}
			checks := Checkers{
				Version: func(context.Context, string, string) (string, error) { return "", nil },
				Guard: func(_ context.Context, _, checker string) (string, error) {
					if checker == "required_guard" {
						return "PRESENT\n", nil
					}
					return result + "\n", nil
				},
			}
			var out bytes.Buffer
			if err := From(t.Context(), fsys, checks, &out); err != nil {
				t.Fatalf("report result=%q: %v", result, err)
			}
			if !strings.Contains(out.String(), "| credential-sync | "+result+" |") {
				t.Errorf("result=%q report does not show informational observation: %s", result, out.String())
			}
			if strings.Contains(out.String(), "manual-steps") {
				t.Errorf("result=%q report includes manual guidance that lives in its document", result)
			}
			if !strings.Contains(out.String(), "Defined state: PRESENT (1/1 automated checks; 0 not verifiable; 1 informational)") {
				t.Errorf("result=%q changed conformance verdict: %s", result, out.String())
			}
		})
	}
}
