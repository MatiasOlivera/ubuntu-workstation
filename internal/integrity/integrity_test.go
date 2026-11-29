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

	if err := i.Verify(artifact, nil); err != nil {
		t.Fatalf("matching digest rejected: %v", err)
	}
	if err := i.Verify([]byte("tampered"), nil); err == nil {
		t.Error("tampered artifact accepted")
	}
}
