package checksums

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestChecksumsFileCarriesPropertiesAndDownloads(t *testing.T) {
	want := []byte("abc  asset.zip\n")
	cf := ChecksumsFile{
		FileName:    "SHASUMS256.txt",
		DownloadURL: "https://example.invalid/SHASUMS256.txt",
		Format:      "sha256sum",
	}.WithFetch(func(_ context.Context, url string) ([]byte, error) {
		if url != "https://example.invalid/SHASUMS256.txt" {
			t.Fatalf("unexpected url: %s", url)
		}
		return want, nil
	})
	got, err := cf.Download(context.Background())
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveDigestFindsUniqueChecksumLine(t *testing.T) {
	asset := []byte("verified artifact")
	sum := hex.EncodeToString(func() []byte { s := sha256.Sum256(asset); return s[:] }())
	material := []byte("deadbeef  other.zip\n" + sum + "  asset.zip\n")
	cf := ChecksumsFile{FileName: "SHASUMS256.txt", Format: "sha256sum"}
	got, err := cf.ResolveDigest(material, "asset.zip")
	if err != nil {
		t.Fatalf("resolve digest failed: %v", err)
	}
	if got != sum {
		t.Fatalf("digest = %q, want %q", got, sum)
	}
}

func TestResolveDigestRejectsMissingDuplicateOrInvalidLine(t *testing.T) {
	asset := []byte("verified artifact")
	sum := hex.EncodeToString(func() []byte { s := sha256.Sum256(asset); return s[:] }())
	cf := ChecksumsFile{FileName: "SHASUMS256.txt", Format: "sha256sum"}
	for _, material := range []string{
		"deadbeef  other.zip\n",
		sum + "  asset.zip\n" + strings.Repeat("a", 64) + "  asset.zip\n",
		"nothex  asset.zip\n",
	} {
		if _, err := cf.ResolveDigest([]byte(material), "asset.zip"); err == nil {
			t.Errorf("invalid checksums material accepted: %q", material)
		}
	}
}
