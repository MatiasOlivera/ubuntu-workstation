package metadata

import (
	"fmt"
	"strings"
	"testing"
)

const sha256Digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestGitHubReleaseForm(t *testing.T) {
	raw := []byte(fmt.Sprintf(`{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip","digest":"sha256:%s"}]}`, sha256Digest))
	m, err := ParseGitHubRelease(raw, "bun-linux-x64.zip")
	if err != nil {
		t.Fatalf("valid release rejected: %v", err)
	}
	if m.Version != "bun-v9.9.9" || m.Digest != sha256Digest {
		t.Fatalf("release parsed incorrectly: %+v", m)
	}
}

func TestFormulaForm(t *testing.T) {
	raw := []byte(fmt.Sprintf("version \"1.2.3\"\nurl \"https://opencode.ai/files/bin/1.2.3/opencode-linux-x64.tar.gz\"\nsha256 \"%s\"\n", sha256Digest))
	m, err := ParseFormula(raw, "opencode-linux-x64.tar.gz")
	if err != nil {
		t.Fatalf("valid formula rejected: %v", err)
	}
	if m.Version != "1.2.3" || m.Digest != sha256Digest {
		t.Fatalf("formula parsed incorrectly: %+v", m)
	}
}

func TestFormulaSelectsAssetFromSeveralPairs(t *testing.T) {
	other := strings.Repeat("a", 64)
	raw := []byte(fmt.Sprintf(`version "2.6.4"
url "https://opencode.ai/files/bin/2.6.4/opencode-darwin-arm64.zip"
sha256 "%s"
url "https://opencode.ai/files/bin/2.6.4/opencode-linux-x64-baseline.tar.gz"
sha256 "%s"
`, other, sha256Digest))
	m, err := ParseFormula(raw, "opencode-linux-x64-baseline.tar.gz")
	if err != nil {
		t.Fatalf("valid multi-asset formula rejected: %v", err)
	}
	if m.Digest != sha256Digest {
		t.Errorf("digest = %q, want %q", m.Digest, sha256Digest)
	}
}

func TestPublisherManifestForm(t *testing.T) {
	digest := strings.Repeat("b", 128)
	raw := []byte(fmt.Sprintf(`{"version":"1.2.3","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/agy-linux-x64.zip","sha512":"%s"}`, digest))
	m, err := ParseManifest(raw, "agy-linux-x64.zip")
	if err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	if m.Algorithm != "sha512" || m.Digest != digest {
		t.Fatalf("manifest parsed incorrectly: %+v", m)
	}
}
