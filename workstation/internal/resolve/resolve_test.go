package resolve

import (
	"fmt"
	"strings"
	"testing"
)

const digest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestResolveGitHubRelease(t *testing.T) {
	raw := []byte(`{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip","digest":"sha256:` + digest + `"}]}`)
	a, i, err := FromGitHubRelease(raw, "bun-linux-x64.zip")
	if err != nil {
		t.Fatalf("valid release rejected: %v", err)
	}
	if a.FileName != "bun-linux-x64.zip" || a.Version != "bun-v9.9.9" {
		t.Fatalf("wrong artifact: %+v", a)
	}
	if i.Algorithm != "sha256" || i.Digest != digest {
		t.Fatalf("wrong integrity: %+v", i)
	}
}

func TestResolveFormula(t *testing.T) {
	raw := []byte(fmt.Sprintf("version \"1.2.3\"\nurl \"https://opencode.ai/files/bin/1.2.3/opencode-linux-x64.tar.gz\"\nsha256 \"%s\"\n", digest))
	a, i, err := FromFormula(raw, "opencode-linux-x64.tar.gz")
	if err != nil {
		t.Fatalf("valid formula rejected: %v", err)
	}
	if a.Version != "1.2.3" || i.Algorithm != "sha256" || i.Digest != digest {
		t.Fatalf("wrong result: %+v %+v", a, i)
	}
}

func TestResolveManifest(t *testing.T) {
	sha512 := strings.Repeat("b", 128)
	raw := []byte(fmt.Sprintf(`{"version":"1.2.3","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/agy-linux-x64.zip","sha512":"%s"}`, sha512))
	a, i, err := FromManifest(raw, "agy-linux-x64.zip")
	if err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	if a.Version != "1.2.3" || i.Algorithm != "sha512" || i.Digest != sha512 {
		t.Fatalf("wrong result: %+v %+v", a, i)
	}
}

func TestResolveGitHubChecksums(t *testing.T) {
	raw := []byte(`{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip"},{"name":"SHASUMS256.txt","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/SHASUMS256.txt"}]}`)
	_, i, err := FromGitHubRelease(raw, "bun-linux-x64.zip")
	if err != nil {
		t.Fatalf("valid release rejected: %v", err)
	}
	if i.MaterialSource != "checksums" || i.MaterialURL == "" {
		t.Fatalf("checksums material not resolved: %+v", i)
	}
}

func TestResolveFailsClosed(t *testing.T) {
	good := `{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip","digest":"sha256:` + digest + `"}]}`
	cases := []string{
		"not json",
		strings.Replace(good, `"tag_name":`, "", 1),
		strings.Replace(good, "github.com", "evil.example", 1),
		good[:len(good)-1] + `,{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip"}]}`,
	}
	for _, raw := range cases {
		if _, _, err := FromGitHubRelease([]byte(raw), "bun-linux-x64.zip"); err == nil {
			t.Errorf("invalid metadata accepted: %q", raw)
		}
	}
}
