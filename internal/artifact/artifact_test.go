package artifact

import "testing"

func TestArtifactCarriesSelectionFacts(t *testing.T) {
	a := Artifact{
		FileName:     "bun-linux-x64.zip",
		Version:      "bun-v9.9.9",
		Architecture: "x86_64",
		DownloadURL:  "https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip",
		Format:       "zip",
	}
	if a.FileName == "" || a.DownloadURL == "" || a.Format == "" {
		t.Fatalf("artifact lost a selection fact: %+v", a)
	}
}
