package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func reportFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	fixture := filepath.Join("..", "..", "internal", "report", "testdata", "fixture")
	if err := os.CopyFS(dir, os.DirFS(fixture)); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}
	golden := filepath.Join("..", "..", "internal", "report", "testdata", "golden", "report.txt")
	// #nosec G304 -- golden files are repository fixtures
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	return dir, string(want)
}

func TestReportCommandMatchesGoldenOutput(t *testing.T) {
	dir, want := reportFixture(t)
	code, stdout, stderr := invoke([]string{"report"}, filepath.Join(dir, "uw"), "")
	if code != 0 {
		t.Fatalf("report exit = %d, stderr = %q", code, stderr)
	}
	if stdout != want {
		t.Errorf("report got=%q want=%q", stdout, want)
	}
}

func TestReportCommandRejectsExtraArguments(t *testing.T) {
	exe, _ := cliAt(t)
	code, stdout, stderr := invoke([]string{"report", "extra"}, exe, "")
	if code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if stdout != "" || !strings.Contains(stderr, "Usage:") {
		t.Errorf("stdout=%q stderr=%q, want usage", stdout, stderr)
	}
}

func TestHelpListsReport(t *testing.T) {
	exe, _ := cliAt(t)
	_, stdout, _ := invoke([]string{"help"}, exe, "")
	if !strings.Contains(stdout, "report") {
		t.Errorf("help output missing report: %q", stdout)
	}
}
