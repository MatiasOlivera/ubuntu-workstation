package main

import (
	"strings"
	"testing"
)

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
