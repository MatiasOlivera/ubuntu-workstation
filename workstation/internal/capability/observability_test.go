package capability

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

func TestCapabilitiesEmitChildSpans(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		t.Fatal(err)
	}
	sudoStub := filepath.Join(binDir, "sudo")
	// #nosec G306 -- the stub must be executable on PATH
	if err := os.WriteFile(sudoStub, []byte("#!/usr/bin/env sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OBSERVABILITY_RECORD_DIR", dir)
	t.Setenv("OBSERVABILITY_RUN_ID", "cap-run")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	rec := observability.New("install.sh")
	defer rec.Close()
	stepStart := time.Now()
	netBefore := rec.NetBytes()
	ctx, stepID := rec.StepBegin(t.Context(), "install_test")

	if _, err := appFetch(ctx, srv.URL+"/asset.tar.gz"); err != nil {
		t.Fatalf("appFetch: %v", err)
	}
	if _, err := repositoryFetch(ctx, srv.URL+"/key.asc"); err != nil {
		t.Fatalf("repositoryFetch: %v", err)
	}
	if _, err := appExec(ctx, Exec{Args: []string{"sudo", "apt", "install", "-y", "curl"}}); err != nil {
		t.Fatalf("appExec: %v", err)
	}
	if err := packageInstall(ctx, "sudo", "apt", "install", "-y", "file"); err != nil {
		t.Fatalf("packageInstall: %v", err)
	}
	if _, err := repositoryRun(ctx, "", "sudo", "curl", "-fsSL", srv.URL+"/docker.asc"); err != nil {
		t.Fatalf("repositoryRun: %v", err)
	}

	rec.StepEnd("install_test", stepID, stepStart, 0, netBefore)

	// #nosec G304 -- record dir is a temporary test directory
	raw, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("read spans.jsonl: %v", err)
	}
	var downloads, pkgManagers int
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var s struct {
			Kind         string `json:"kind"`
			ParentSpanID string `json:"parent_span_id"`
		}
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		switch s.Kind {
		case "download":
			if s.ParentSpanID != stepID {
				t.Errorf("download parent_span_id = %q, want %q", s.ParentSpanID, stepID)
			}
			downloads++
		case "package-manager":
			if s.ParentSpanID != stepID {
				t.Errorf("package-manager parent_span_id = %q, want %q", s.ParentSpanID, stepID)
			}
			pkgManagers++
		}
	}
	if downloads != 3 || pkgManagers != 2 {
		t.Fatalf("got downloads=%d pkgManagers=%d, want 3 and 2\n%s", downloads, pkgManagers, raw)
	}
}
