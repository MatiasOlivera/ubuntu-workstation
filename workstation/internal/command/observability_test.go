package command

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
)

func TestPhaseCommandAndFetchEmitChildSpans(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		t.Fatal(err)
	}
	// #nosec G306 -- the stub must be executable on PATH
	if err := os.WriteFile(filepath.Join(binDir, "sudo"), []byte("#!/usr/bin/env sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OBSERVABILITY_RECORD_DIR", dir)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	rec := observability.New("install.sh")
	defer rec.Close()
	stepStart := time.Now()
	netBefore := rec.NetBytes()
	ctx, stepID := rec.StepBegin(t.Context(), "apt_update")

	if err := runPhaseCommand(ctx, Context{}, "sudo", "apt", "update"); err != nil {
		t.Fatalf("runPhaseCommand: %v", err)
	}
	if _, err := fetch(ctx, Context{}, srv.URL+"/asset.tar.gz"); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	rec.StepEnd("apt_update", stepID, stepStart, 0, netBefore)

	// #nosec G304 -- record dir is a temporary test directory
	raw, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("read spans.jsonl: %v", err)
	}
	var kinds []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var s struct {
			Kind         string `json:"kind"`
			ParentSpanID string `json:"parent_span_id"`
		}
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if s.Kind == "step" {
			continue
		}
		if s.ParentSpanID != stepID {
			t.Errorf("%s parent_span_id = %q, want %q", s.Kind, s.ParentSpanID, stepID)
		}
		kinds = append(kinds, s.Kind)
	}
	if len(kinds) != 2 {
		t.Fatalf("child span kinds = %v, want [package-manager download]\n%s", kinds, raw)
	}
}
