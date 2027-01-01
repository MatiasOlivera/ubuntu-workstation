package command

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/app"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

func bunApplication(location string) app.Application {
	return app.Application{
		Name:            "bun",
		Method:          app.MethodVerifiedArtifact,
		Source:          "oven-sh/bun",
		TargetVersion:   "latest",
		InstallLocation: location,
		VersionCommand:  "bun --version",
	}
}

func TestBunApplicationWithMockedDownloads(t *testing.T) {
	artifactBytes := []byte("bun-linux-x64.zip bytes")
	sum := sha256.Sum256(artifactBytes)
	digest := hex.EncodeToString(sum[:])
	meta := filepath.Join(t.TempDir(), "release.json")
	raw := `{"tag_name":"bun-v9.9.9","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/bun-linux-x64.zip"},{"name":"SHASUMS256.txt","browser_download_url":"https://github.com/oven-sh/bun/releases/download/bun-v9.9.9/SHASUMS256.txt"}]}`
	if err := os.WriteFile(meta, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	entry := bunApplication(filepath.Join(t.TempDir(), "bun"))
	if entry.Name != "bun" || entry.Method != app.MethodVerifiedArtifact || entry.VersionCommand != "bun --version" {
		t.Fatalf("bun application entry is incomplete: %+v", entry)
	}

	location := filepath.Join(t.TempDir(), "bun")
	var fetches atomic.Int32
	var out, errOut bytes.Buffer
	c := Context{Exe: "uw", Stdout: &out, Stderr: &errOut, Fetch: func(_ context.Context, url string) ([]byte, error) {
		fetches.Add(1)
		if strings.HasSuffix(url, "SHASUMS256.txt") {
			return []byte(digest + "  bun-linux-x64.zip\n"), nil
		}
		return artifactBytes, nil
	}}
	var taskCalls []string
	installTask := task.Task{Name: "bun completions", Target: "completion script"}.WithRunner(func(_ context.Context, name string) (task.GuardResult, error) {
		taskCalls = append(taskCalls, name)
		if name == "guard" {
			return task.GuardMissing, nil
		}
		return task.GuardPresent, nil
	})
	c.Tasks = []task.Task{installTask}

	if code := v2Install(context.Background(), c, meta, "bun-linux-x64.zip", location, "false"); code != 0 {
		t.Fatalf("v2-install exit = %d", code)
	}
	if got := fetches.Load(); got != 2 {
		t.Fatalf("fetches = %d, want 2 mocked downloads", got)
	}
	installed, err := os.ReadFile(filepath.Clean(location))
	if err != nil {
		t.Fatalf("bun not installed: %v", err)
	}
	if !bytes.Equal(installed, artifactBytes) {
		t.Fatalf("installed bytes = %q", installed)
	}
	if len(taskCalls) != 2 || taskCalls[0] != "guard" || taskCalls[1] != "apply" {
		t.Fatalf("task calls = %v, want guard then apply", taskCalls)
	}
	if _, err := os.Stat(location + ".stage"); err == nil {
		t.Error("staged file was not replaced")
	}
}
