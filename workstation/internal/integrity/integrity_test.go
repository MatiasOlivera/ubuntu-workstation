package integrity

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestVerifyAcceptsMatchingDigestAndRejectsTampering(t *testing.T) {
	artifact := []byte("verified artifact")
	sum := sha256.Sum256(artifact)
	i := Integrity{Algorithm: "sha256", Digest: hex.EncodeToString(sum[:]), MaterialSource: "publisher"}

	if err := i.Verify(artifact); err != nil {
		t.Fatalf("matching digest rejected: %v", err)
	}
	if err := i.Verify([]byte("tampered")); err == nil {
		t.Error("tampered artifact accepted")
	}
}

func TestVerifyRejectsMissingDigest(t *testing.T) {
	i := Integrity{Algorithm: "sha256", MaterialSource: "checksums"}
	if err := i.Verify([]byte("verified artifact")); err == nil {
		t.Error("empty digest accepted")
	}
}
