package artifact

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

type Artifact struct {
	FileName     string
	Version      string
	Architecture string
	DownloadURL  string
	Format       string
	fetch        func(context.Context, string) ([]byte, error)
}

func (a Artifact) WithFetch(fetch func(context.Context, string) ([]byte, error)) Artifact {
	a.fetch = fetch
	return a
}

func (a Artifact) Download(ctx context.Context) ([]byte, error) {
	if a.fetch != nil {
		return a.fetch(ctx, a.DownloadURL)
	}
	if a.DownloadURL == "" {
		return nil, fmt.Errorf("artifact %s has no download URL", a.FileName)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.DownloadURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: status %d", a.DownloadURL, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}
