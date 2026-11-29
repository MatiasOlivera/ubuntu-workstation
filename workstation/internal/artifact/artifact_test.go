package artifact

import (
	"context"
	"errors"
	"testing"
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
