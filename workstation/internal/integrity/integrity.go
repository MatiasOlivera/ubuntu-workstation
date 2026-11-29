package integrity

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"strings"
)

type Integrity struct {
	Algorithm      string
	Digest         string
	MaterialSource string
	MaterialURL    string
	AssetName      string
}

type ChecksumsFile struct {
	Name   string
	URL    string
	Format string
}

func (c ChecksumsFile) Resolve(raw []byte, asset string) (string, error) {
	return ResolveDigest(raw, asset)
}

func ResolveDigest(raw []byte, asset string) (string, error) {
	var found []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r")
		fields := strings.SplitN(line, "  ", 2)
		if len(fields) != 2 || fields[1] != asset {
			continue
		}
		digest := strings.ToLower(fields[0])
		if !validHex(digest) {
			return "", fmt.Errorf("invalid digest for %s", asset)
		}
		found = append(found, digest)
	}
	if len(found) != 1 {
		return "", fmt.Errorf("expected one usable digest for %s, found %d", asset, len(found))
	}
	return found[0], nil
}

func (i Integrity) Verify(artifact, material []byte) error {
	digest := i.Digest
	if i.MaterialSource == "checksums" {
		var err error
		digest, err = ResolveDigest(material, i.AssetName)
		if err != nil {
			return err
		}
	}
	expected, err := hex.DecodeString(digest)
	if err != nil {
		return fmt.Errorf("invalid digest: %w", err)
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

func validHex(digest string) bool {
	if len(digest) != 64 && len(digest) != 128 {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}
