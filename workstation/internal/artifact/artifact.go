// Package artifact models a concrete downloadable file published for an
// application version and architecture.
package artifact

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
)

// Artifact is a concrete downloadable file published for an application
// version and architecture.
type Artifact struct {
	FileName     string
	Version      string
	Architecture string
	DownloadURL  string
	Format       string
	fetch        func(context.Context, string) ([]byte, error)
}

// WithFetch returns a copy of a whose download uses fetch instead of the network.
func (a Artifact) WithFetch(fetch func(context.Context, string) ([]byte, error)) Artifact {
	a.fetch = fetch
	return a
}

// Download returns the artifact's bytes.
func (a Artifact) Download(ctx context.Context) ([]byte, error) {
	if a.fetch != nil {
		return a.fetch(ctx, a.DownloadURL)
	}
	if a.DownloadURL == "" {
		return nil, fmt.Errorf("artifact %s has no download URL", a.FileName)
	}
	return observability.ObserveFetch(ctx, "http", a.DownloadURL, func() ([]byte, error) {
		return downloadHTTP(ctx, a.DownloadURL)
	})
}

func downloadHTTP(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: status %d", rawURL, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
