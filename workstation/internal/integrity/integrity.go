// Package integrity models the evidence that an artifact's bytes are authentic.
package integrity

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
)

// Integrity is the evidence that an artifact's bytes are authentic.
type Integrity struct {
	Algorithm      string
	Digest         string
	MaterialSource string
	MaterialURL    string
	AssetName      string
}

// Verify reports whether the artifact's bytes are authentic.
func (i Integrity) Verify(artifact []byte) error {
	expected, err := hex.DecodeString(i.Digest)
	if err != nil {
		return fmt.Errorf("invalid digest: %w", err)
	}
	if len(expected) == 0 {
		return fmt.Errorf("no digest for %s", i.AssetName)
	}
	actual, err := i.hash(artifact)
	if err != nil {
		return err
	}
	if !bytes.Equal(expected, actual) {
		return fmt.Errorf("checksum mismatch")
	}
	return nil
}

func (i Integrity) hash(artifact []byte) ([]byte, error) {
	switch i.Algorithm {
	case "sha256":
		sum := sha256.Sum256(artifact)
		return sum[:], nil
	case "sha512":
		sum := sha512.Sum512(artifact)
		return sum[:], nil
	default:
		return nil, fmt.Errorf("unsupported algorithm %q", i.Algorithm)
	}
}
