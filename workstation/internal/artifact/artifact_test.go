package artifact

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
)

func TestArtifactCarriesSelectionFacts(t *testing.T) {
	a := Artifact{
		FileName:     "bun-linux-x64.zip",
		Version:      "bun-v9.9.9",
		Architecture: "x86_64",
		DownloadURL:  "https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip",
		Format:       "zip",
	}
	if a.FileName == "" || a.DownloadURL == "" || a.Format == "" {
		t.Fatalf("artifact lost a selection fact: %+v", a)
	}
}

func TestDownloadReturnsBytesFromFetch(t *testing.T) {
	wantURL := "https://example.test/asset.zip"
	a := Artifact{DownloadURL: wantURL}.WithFetch(func(_ context.Context, url string) ([]byte, error) {
		if url != wantURL {
			t.Errorf("fetch url = %q", url)
		}
		return []byte("asset bytes"), nil
	})
	got, err := a.Download(context.Background())
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	if string(got) != "asset bytes" {
		t.Fatalf("bytes = %q", got)
	}
}

func TestDownloadPropagatesFetchError(t *testing.T) {
	want := errors.New("download failed")
	a := Artifact{DownloadURL: "https://example.test/asset.zip"}.WithFetch(func(context.Context, string) ([]byte, error) {
		return nil, want
	})
	if _, err := a.Download(context.Background()); !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func TestDownloadEmitsChildSpan(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBSERVABILITY_RECORD_DIR", dir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("asset"))
	}))
	defer srv.Close()

	rec := observability.New("install.sh")
	defer rec.Close()
	stepStart := time.Now()
	netBefore := rec.NetBytes()
	ctx, stepID := rec.StepBegin(t.Context(), "install_bun")
	if _, err := (Artifact{DownloadURL: srv.URL + "/bun.zip"}).Download(ctx); err != nil {
		t.Fatalf("download: %v", err)
	}
	rec.StepEnd("install_bun", stepID, stepStart, 0, netBefore)

	// #nosec G304 -- record dir is a temporary test directory
	raw, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("read spans.jsonl: %v", err)
	}
	var parent string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var s struct {
			Kind         string `json:"kind"`
			ParentSpanID string `json:"parent_span_id"`
		}
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if s.Kind == "download" {
			parent = s.ParentSpanID
		}
	}
	if parent != stepID {
		t.Fatalf("download parent_span_id = %q, want %q\n%s", parent, stepID, raw)
	}
}
