package integrity

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
)

type Integrity struct {
	Algorithm      string
	Digest         string
	MaterialSource string
	MaterialURL    string
	AssetName      string
}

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
