package capability

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type packageRecorder struct {
	installed  bool
	statusErr  error
	installErr error
	statuses   []string
	installs   [][]string
}

func (p *packageRecorder) deps() PackageDeps {
	return PackageDeps{
		Status: func(_ context.Context, apt string) (bool, error) {
			p.statuses = append(p.statuses, apt)
			return p.installed, p.statusErr
		},
		Install: func(_ context.Context, args ...string) error {
			p.installs = append(p.installs, slices.Clone(args))
			return p.installErr
		},
	}
}

func packageCatalogFixture(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "package", "catalog.txt"))
	if err != nil {
		t.Fatal(err)
	}
	catalog := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		name, apt, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("line=%q has no apt name", line)
		}
		catalog[name] = apt
	}
	return catalog
}

func TestInstallUsesCatalogAptNames(t *testing.T) {
	fixture := packageCatalogFixture(t)
	if len(packageByName) != len(fixture) {
		t.Fatalf("catalog=%d want=%d", len(packageByName), len(fixture))
	}
	for name, apt := range fixture {
		t.Run(name, func(t *testing.T) {
			recorder := &packageRecorder{}
			var out bytes.Buffer
			registry := New("/checkout").WithOutput(&out).WithPackageDeps(recorder.deps())
			if err := registry.Install(t.Context(), name); err != nil {
				t.Fatalf("name=%s got=%v want=no error", name, err)
			}
			want := []string{"sudo", "apt", "install", "-y", apt}
			if !slices.Equal(recorder.statuses, []string{apt}) || !slices.Equal(recorder.installs[0], want) {
				t.Errorf("name=%s statuses=%v installs=%v want=%v", name, recorder.statuses, recorder.installs, want)
			}
		})
	}
}

func TestInstallPackageOutcomes(t *testing.T) {
	boom := errors.New("boom")
	installArgs := []string{"sudo", "apt", "install", "-y", "unzip"}
	tests := []struct {
		name        string
		packageName string
		installed   bool
		statusErr   error
		installErr  error
		wantStatus  []string
		wantCalls   int
		wantArgs    []string
		wantOutput  string
		wantErr     error
	}{
		{name: "unknown name", packageName: "missing", wantErr: ErrUnknownPackage},
		{name: "installed is skipped", packageName: "unzip", installed: true,
			wantStatus: []string{"unzip"}, wantOutput: "skip: unzip already installed\n"},
		{name: "missing is installed", packageName: "unzip",
			wantStatus: []string{"unzip"}, wantCalls: 1, wantArgs: installArgs},
		{name: "status failure", packageName: "unzip", statusErr: boom,
			wantStatus: []string{"unzip"}, wantErr: boom},
		{name: "install failure", packageName: "unzip", installErr: boom,
			wantStatus: []string{"unzip"}, wantCalls: 1, wantArgs: installArgs, wantErr: boom},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := &packageRecorder{installed: test.installed, statusErr: test.statusErr, installErr: test.installErr}
			var out bytes.Buffer
			registry := New("/checkout").WithOutput(&out).WithPackageDeps(recorder.deps())
			err := registry.Install(t.Context(), test.packageName)
			if !slices.Equal(recorder.statuses, test.wantStatus) {
				t.Errorf("statuses=%v want=%v", recorder.statuses, test.wantStatus)
			}
			if len(recorder.installs) != test.wantCalls {
				t.Errorf("installs=%v want=%d calls", recorder.installs, test.wantCalls)
			}
			if test.wantCalls > 0 && !slices.Equal(recorder.installs[0], test.wantArgs) {
				t.Errorf("installs=%v want=%v", recorder.installs, test.wantArgs)
			}
			if out.String() != test.wantOutput {
				t.Errorf("output=%q want=%q", out.String(), test.wantOutput)
			}
			if !errors.Is(err, test.wantErr) {
				t.Errorf("err=%v want=%v", err, test.wantErr)
			}
		})
	}
}

func writePackageStub(t *testing.T, path, body string) {
	t.Helper()
	// #nosec G306 -- stub commands must be executable to run from PATH
	if err := os.WriteFile(path, []byte("#!/usr/bin/env bash\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestInstallMatchesLegacyLeafBehavior(t *testing.T) {
	tests := []struct {
		name       string
		status     string
		wantCalls  string
		wantOutput string
	}{
		{name: "installed package is skipped", status: "printf '%s' 'install ok installed'",
			wantOutput: "skip: unzip already installed\n"},
		{name: "missing package is installed", status: "printf '%s' 'deinstall ok config-files'",
			wantCalls: "apt install -y unzip\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			bin := t.TempDir()
			log := filepath.Join(bin, "calls")
			writePackageStub(t, filepath.Join(bin, "dpkg-query"), test.status)
			writePackageStub(t, filepath.Join(bin, "sudo"), fmt.Sprintf("printf '%%s\\n' \"$*\" >> %q\n", log))
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			var out bytes.Buffer
			registry := New("/checkout").WithOutput(&out)
			if err := registry.Install(t.Context(), "unzip"); err != nil {
				t.Fatalf("status=%q got=%v want=no error", test.status, err)
			}
			calls, err := os.ReadFile(filepath.Clean(log))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if string(calls) != test.wantCalls {
				t.Errorf("status=%q calls=%q want=%q", test.status, calls, test.wantCalls)
			}
			if out.String() != test.wantOutput {
				t.Errorf("status=%q output=%q want=%q", test.status, out.String(), test.wantOutput)
			}
		})
	}
}

func ExampleRegistry_Install() {
	var out bytes.Buffer
	registry := New("/checkout").WithOutput(&out).WithPackageDeps(PackageDeps{
		Status:  func(context.Context, string) (bool, error) { return true, nil },
		Install: func(context.Context, ...string) error { return nil },
	})
	if err := registry.Install(context.Background(), "unzip"); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(out.String())
	// Output: skip: unzip already installed
}
