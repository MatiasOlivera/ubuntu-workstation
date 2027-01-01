package capability

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
)

func TestCapabilitiesEmitChildSpans(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		t.Fatal(err)
	}
	sudoStub := filepath.Join(binDir, "sudo")
	// #nosec G306 -- the stub must be executable on PATH
	if err := os.WriteFile(sudoStub, []byte("#!/usr/bin/env sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OBSERVABILITY_RECORD_DIR", dir)
	t.Setenv("OBSERVABILITY_RUN_ID", "cap-run")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()

	rec := observability.New("install.sh")
	defer rec.Close()
	stepStart := time.Now()
	netBefore := rec.NetBytes()
	ctx, stepID := rec.StepBegin(t.Context(), "install_test")

	if _, err := appFetch(ctx, srv.URL+"/asset.tar.gz"); err != nil {
		t.Fatalf("appFetch: %v", err)
	}
	if _, err := repositoryFetch(ctx, srv.URL+"/key.asc"); err != nil {
		t.Fatalf("repositoryFetch: %v", err)
	}
	if _, err := appExec(ctx, Exec{Args: []string{"sudo", "apt", "install", "-y", "curl"}}); err != nil {
		t.Fatalf("appExec: %v", err)
	}
	if err := packageInstall(ctx, "sudo", "apt", "install", "-y", "file"); err != nil {
		t.Fatalf("packageInstall: %v", err)
	}
	if _, err := repositoryRun(ctx, "", "sudo", "curl", "-fsSL", srv.URL+"/docker.asc"); err != nil {
		t.Fatalf("repositoryRun: %v", err)
	}

	rec.StepEnd("install_test", stepID, stepStart, 0, netBefore)

	// #nosec G304 -- record dir is a temporary test directory
	raw, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("read spans.jsonl: %v", err)
	}
	var downloads, pkgManagers int
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var s struct {
			Kind         string `json:"kind"`
			ParentSpanID string `json:"parent_span_id"`
		}
		if err := json.Unmarshal([]byte(line), &s); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		switch s.Kind {
		case "download":
			if s.ParentSpanID != stepID {
				t.Errorf("download parent_span_id = %q, want %q", s.ParentSpanID, stepID)
			}
			downloads++
		case "package-manager":
			if s.ParentSpanID != stepID {
				t.Errorf("package-manager parent_span_id = %q, want %q", s.ParentSpanID, stepID)
			}
			pkgManagers++
		}
	}
	if downloads != 3 || pkgManagers != 2 {
		t.Fatalf("got downloads=%d pkgManagers=%d, want 3 and 2\n%s", downloads, pkgManagers, raw)
	}
}

func TestRegistryWithCommandLock(t *testing.T) {
	wantErr := errors.New("boom")
	tests := []struct {
		name      string
		args      []string
		lockErr   error
		runErr    error
		wantLocks []string
		wantRuns  int
		wantErr   error
	}{
		{
			name:      "apt acquires apt",
			args:      []string{"sudo", "apt", "install", "-y", "make"},
			wantLocks: []string{"acquire:apt", "release:apt"},
			wantRuns:  1,
		},
		{
			name:      "apt-get shares apt",
			args:      []string{"sudo", "apt-get", "install", "-y", "git"},
			wantLocks: []string{"acquire:apt", "release:apt"},
			wantRuns:  1,
		},
		{
			name:      "flatpak acquires flatpak",
			args:      []string{"sudo", "flatpak", "install", "flathub", "-y"},
			wantLocks: []string{"acquire:flatpak", "release:flatpak"},
			wantRuns:  1,
		},
		{
			name:      "snap acquires snap",
			args:      []string{"sudo", "snap", "install", "gitkraken"},
			wantLocks: []string{"acquire:snap", "release:snap"},
			wantRuns:  1,
		},
		{
			name:     "download runs without a lock",
			args:     []string{"curl", "-fsSL", "https://example.invalid"},
			wantRuns: 1,
		},
		{
			name:      "lock error stops the command",
			args:      []string{"sudo", "apt", "install", "-y", "make"},
			lockErr:   wantErr,
			wantLocks: []string{"acquire:apt"},
			wantRuns:  0,
			wantErr:   wantErr,
		},
		{
			name:      "release happens on command error",
			args:      []string{"sudo", "apt", "install", "-y", "make"},
			runErr:    wantErr,
			wantLocks: []string{"acquire:apt", "release:apt"},
			wantRuns:  1,
			wantErr:   wantErr,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var locks, runs []string
			r := New("").WithAppDeps(AppDeps{
				Run: func(_ context.Context, spec Exec) (string, error) {
					runs = append(runs, strings.Join(spec.Args, " "))
					return "", tc.runErr
				},
			}).WithCommandLock(func(_ context.Context, resource string) (func(), error) {
				locks = append(locks, "acquire:"+resource)
				if tc.lockErr != nil {
					return nil, tc.lockErr
				}
				return func() { locks = append(locks, "release:"+resource) }, nil
			})
			_, err := r.appDeps.Run(t.Context(), Exec{Args: tc.args})
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("Run(%q) error = %v, want %v", tc.args, err, tc.wantErr)
			}
			if !reflect.DeepEqual(locks, tc.wantLocks) {
				t.Errorf("Run(%q) locks = %q, want %q", tc.args, locks, tc.wantLocks)
			}
			if len(runs) != tc.wantRuns {
				t.Errorf("Run(%q) command calls = %d, want %d", tc.args, len(runs), tc.wantRuns)
			}
		})
	}
}
