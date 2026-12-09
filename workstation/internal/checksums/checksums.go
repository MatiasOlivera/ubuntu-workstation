// Package checksums owns the checksums-file model: a published file of
// expected digests, separate from the integrity that consumes one digest.
package checksums

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
)

// ChecksumsFile is a file published alongside a release that holds the
// expected digests for its files.
type ChecksumsFile struct {
	FileName    string
	DownloadURL string
	Format      string
	fetch       func(context.Context, string) ([]byte, error)
}

// WithFetch returns a copy of c whose download uses fetch.
func (c ChecksumsFile) WithFetch(fetch func(context.Context, string) ([]byte, error)) ChecksumsFile {
	c.fetch = fetch
	return c
}

// Download returns the checksums file's bytes.
func (c ChecksumsFile) Download(ctx context.Context) ([]byte, error) {
	if c.fetch == nil {
		return nil, fmt.Errorf("no fetch configured for %s", c.FileName)
	}
	return c.fetch(ctx, c.DownloadURL)
}

// ResolveDigest returns the digest in the file that belongs to asset.
func (c ChecksumsFile) ResolveDigest(raw []byte, asset string) (string, error) {
	var found string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r")
		fields := strings.SplitN(line, "  ", 2)
		if len(fields) != 2 || fields[1] != asset {
			continue
		}
		digest := strings.ToLower(fields[0])
		if len(digest) != 64 && len(digest) != 128 {
			return "", fmt.Errorf("invalid digest for %s", asset)
		}
		if _, err := hex.DecodeString(digest); err != nil {
			return "", fmt.Errorf("invalid digest for %s", asset)
		}
		if found != "" {
			return "", fmt.Errorf("multiple digests for %s", asset)
		}
		found = digest
	}
	if found == "" {
		return "", fmt.Errorf("no digest for %s", asset)
	}
	return found, nil
}
