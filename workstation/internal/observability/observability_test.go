package observability

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type recordedSpan struct {
	TraceID      string `json:"trace_id"`
	SpanID       string `json:"span_id"`
	ParentSpanID string `json:"parent_span_id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Phase        string `json:"phase"`
	Status       string `json:"status"`
	ExitCode     int    `json:"exit_code"`
	RunID        string `json:"run_id"`
	URLHost      string `json:"url_host"`
	Attributes   []struct {
		Key   string `json:"key"`
		Value struct {
			StringValue *string `json:"stringValue"`
			IntValue    *int64  `json:"intValue"`
		} `json:"value"`
	} `json:"attributes"`
}

func readSpans(t *testing.T, dir string) []recordedSpan {
	t.Helper()
	// #nosec G304 -- record dir is a temporary test directory
	raw, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("read spans.jsonl: %v", err)
	}
	var out []recordedSpan
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		var s recordedSpan
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatalf("unmarshal span %q: %v", line, err)
		}
		out = append(out, s)
	}
	return out
}

func attrString(s recordedSpan, key string) (string, bool) {
	for _, a := range s.Attributes {
		if a.Key == key && a.Value.StringValue != nil {
			return *a.Value.StringValue, true
		}
	}
	return "", false
}

func attrInt(s recordedSpan, key string) (int64, bool) {
	for _, a := range s.Attributes {
		if a.Key == key && a.Value.IntValue != nil {
			return *a.Value.IntValue, true
		}
	}
	return 0, false
}

func TestRecorderEmitsChildSpansWithStepParent(t *testing.T) {
	dir := t.TempDir()
	netDev := filepath.Join(dir, "netdev")
	if err := os.WriteFile(netDev, []byte(
		"Inter-|   Receive |  Transmit\n"+
			" face |bytes packets errs drop fifo frame compressed multicast|bytes packets\n"+
			" eth0: 1000 0 0 0 0 0 0 0 500 0 0 0 0 0 0 0\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OBSERVABILITY_RECORD_DIR", dir)
	t.Setenv("OBSERVABILITY_RUN_ID", "run-123")
	t.Setenv("OBSERVABILITY_E2E_NET_DEV", netDev)

	rec := New("install.sh")
	defer rec.Close()
	phaseStart := rec.PhaseBegin()

	stepStart := time.Now()
	netBefore := rec.NetBytes()
	ctx, stepID := rec.StepBegin(t.Context(), "install_uv")

	data, err := ObserveFetch(ctx, "http", "https://example.invalid/uv.tar.gz", func() ([]byte, error) {
		return []byte("payload-bytes"), nil
	})
	if err != nil || string(data) != "payload-bytes" {
		t.Fatalf("ObserveFetch = (%q, %v)", data, err)
	}

	if err := ObserveCommand(ctx, []string{"sudo", "apt", "install", "-y", "curl"}, func() error {
		return os.WriteFile(netDev, []byte(
			"Inter-|   Receive |  Transmit\n"+
				" face |bytes packets errs drop fifo frame compressed multicast|bytes packets\n"+
				" eth0: 5096 0 0 0 0 0 0 0 1524 0 0 0 0 0 0 0\n",
		), 0o600)
	}); err != nil {
		t.Fatalf("ObserveCommand apt: %v", err)
	}

	if err := ObserveCommand(ctx, []string{"sudo", "-n", "true"}, func() error {
		return nil
	}); err != nil {
		t.Fatalf("ObserveCommand keepalive: %v", err)
	}

	if err := ObserveCommand(ctx, []string{"git", "clone", "https://github.com/example/repo.git", "/tmp/repo"}, func() error {
		return errors.New("clone failed")
	}); err == nil {
		t.Fatal("expected error from failing git clone")
	}

	rec.StepEnd("install_uv", stepID, stepStart, 0, netBefore)
	rec.PhaseEnd(phaseStart, 0)

	spans := readSpans(t, dir)
	if len(spans) != 5 {
		t.Fatalf("got %d spans, want 5 (http download, apt, git, step, phase)", len(spans))
	}

	httpSpan := spans[0]
	if httpSpan.Kind != "download" || httpSpan.Name != "http" || httpSpan.ParentSpanID != stepID {
		t.Errorf("http span = %+v, want kind=download name=http parent=%s", httpSpan, stepID)
	}
	if httpSpan.URLHost != "example.invalid" {
		t.Errorf("http url_host = %q, want example.invalid", httpSpan.URLHost)
	}
	if got, ok := attrInt(httpSpan, "bytes_net_approx"); !ok || got != int64(len("payload-bytes")) {
		t.Errorf("http bytes_net_approx = (%d, %v), want %d", got, ok, len("payload-bytes"))
	}
	if got, ok := attrString(httpSpan, "download_and_install"); !ok || got != "direct" {
		t.Errorf("http download_and_install = (%q, %v), want direct", got, ok)
	}

	aptSpan := spans[1]
	if aptSpan.Kind != "package-manager" || aptSpan.Name != "apt" || aptSpan.ParentSpanID != stepID {
		t.Errorf("apt span = %+v, want kind=package-manager name=apt parent=%s", aptSpan, stepID)
	}
	if got, ok := attrInt(aptSpan, "bytes_net_approx"); !ok || got != 5120 {
		t.Errorf("apt bytes_net_approx = (%d, %v), want 5120", got, ok)
	}
	if got, ok := attrString(aptSpan, "download_and_install"); !ok || got != "bundled" {
		t.Errorf("apt download_and_install = (%q, %v), want bundled", got, ok)
	}

	gitSpan := spans[2]
	if gitSpan.Kind != "download" || gitSpan.Name != "git" || gitSpan.Status != "error" || gitSpan.ExitCode != 1 {
		t.Errorf("git span = %+v, want kind=download name=git status=error exit_code=1", gitSpan)
	}
	if gitSpan.URLHost != "github.com" {
		t.Errorf("git url_host = %q, want github.com", gitSpan.URLHost)
	}

	stepSpan := spans[3]
	if stepSpan.Kind != "step" || stepSpan.SpanID != stepID {
		t.Errorf("step span = %+v, want kind=step span_id=%s", stepSpan, stepID)
	}
}

func TestObserveNoopWithoutContextRecorder(t *testing.T) {
	called := false
	data, err := ObserveFetch(context.Background(), "http", "https://example.invalid/x", func() ([]byte, error) {
		called = true
		return []byte("ok"), nil
	})
	if err != nil || !called || string(data) != "ok" {
		t.Fatalf("ObserveFetch without recorder = (%q, %v, %v)", data, err, called)
	}
}

func TestCommandResource(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "apt", args: []string{"sudo", "apt", "install", "-y", "make"}, want: "apt"},
		{name: "apt get", args: []string{"sudo", "apt-get", "install", "-y", "git"}, want: "apt"},
		{name: "flatpak", args: []string{"sudo", "flatpak", "install", "flathub", "-y"}, want: "flatpak"},
		{name: "snap", args: []string{"sudo", "snap", "install", "gitkraken"}, want: "snap"},
		{name: "sudo curl is not serialized", args: []string{"sudo", "curl", "-fsSL", "https://example.invalid"}, want: ""},
		{name: "git is not serialized", args: []string{"git", "clone", "https://example.invalid"}, want: ""},
		{name: "sudo alone", args: []string{"sudo"}, want: ""},
		{name: "empty", args: nil, want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CommandResource(tc.args); got != tc.want {
				t.Errorf("CommandResource(%q) = %q, want %q", tc.args, got, tc.want)
			}
		})
	}
}
