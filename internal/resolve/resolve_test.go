package resolve

import "testing"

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

func TestResolveFailsClosedOnMalformedMetadata(t *testing.T) {
	if _, _, err := FromGitHubRelease([]byte("not json"), "bun-linux-x64.zip"); err == nil {
		t.Error("malformed metadata accepted")
	}
}
