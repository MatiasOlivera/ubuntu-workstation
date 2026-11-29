package integrity

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestVerifyAcceptsMatchingDigestAndRejectsTampering(t *testing.T) {
	artifact := []byte("verified artifact")
	sum := sha256.Sum256(artifact)
	i := Integrity{Algorithm: "sha256", Digest: hex.EncodeToString(sum[:]), MaterialSource: "publisher"}

	if err := i.Verify(artifact, nil); err != nil {
		t.Fatalf("matching digest rejected: %v", err)
	}
	if err := i.Verify([]byte("tampered"), nil); err == nil {
		t.Error("tampered artifact accepted")
	}
}

func TestResolveDigestFindsUniqueChecksumLine(t *testing.T) {
	asset := []byte("verified artifact")
	sum := hex.EncodeToString(func() []byte { s := sha256.Sum256(asset); return s[:] }())
	material := []byte("deadbeef  other.zip\n" + sum + "  asset.zip\n")
	got, err := ResolveDigest(material, "asset.zip")
	if err != nil {
		t.Fatalf("resolve digest failed: %v", err)
	}
	if got != sum {
		t.Fatalf("digest = %q, want %q", got, sum)
	}
}

func TestVerifyRejectsMissingOrDuplicateChecksumLine(t *testing.T) {
	asset := []byte("verified artifact")
	sum := hex.EncodeToString(func() []byte { s := sha256.Sum256(asset); return s[:] }())
	for _, material := range []string{
		"deadbeef  other.zip\n",
		sum + "  asset.zip\n" + strings.Repeat("a", 64) + "  asset.zip\n",
	} {
		i := Integrity{Algorithm: "sha256", MaterialSource: "checksums", AssetName: "asset.zip"}
		if err := i.Verify(asset, []byte(material)); err == nil {
			t.Errorf("invalid checksums material accepted: %q", material)
		}
	}
}
