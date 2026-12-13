package capability

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// goRoutes records checkers with a Go implementation; a stage flips a checker
// by adding it here and deleting its legacy script in the same change.
var goRoutes = map[string]bool{
	"task/credential-sync/credential_sync_guard": true,
	"task/dotfiles/dotfiles_guard":               true,
	"task/git-identity/git_identity_guard":       true,
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test source")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func TestVerbsUseInjectedRunner(t *testing.T) {
	var calls []string
	runner := func(_ context.Context, capability, checker string) (string, error) {
		calls = append(calls, capability+"/"+checker)
		return "value", nil
	}
	registry := New("/checkout").WithRunner(runner)
	ctx := t.Context()
	if _, err := registry.Version(ctx, "application/alpha", "alpha_version"); err != nil {
		t.Fatalf("version: %v", err)
	}
	if _, err := registry.Guard(ctx, "task/sync", "sync_guard"); err != nil {
		t.Fatalf("guard: %v", err)
	}
	want := []string{"application/alpha/alpha_version", "task/sync/sync_guard"}
	if !slices.Equal(calls, want) {
		t.Errorf("calls=%v want=%v", calls, want)
	}
}

func TestLegacyBridge(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "workstation", "internal", "report", "testdata", "fixture")
	tests := []struct {
		name       string
		capability string
		checker    string
		guard      bool
		want       string
		wantErr    bool
	}{
		{name: "present version", capability: "application/alpha", checker: "alpha_version", want: "v1.2.3\n"},
		{name: "failed version", capability: "application/beta", checker: "beta_version", want: "boom\n", wantErr: true},
		{name: "empty version", capability: "application/gamma", checker: "gamma_version", want: ""},
		{name: "present guard", capability: "application/alpha", checker: "alpha_guard", guard: true, want: "PRESENT\n"},
		{name: "unverifiable guard", capability: "task/sync", checker: "sync_guard", guard: true, want: "NOT VERIFIABLE\n"},
	}
	registry := New(root)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got string
			var err error
			if test.guard {
				got, err = registry.Guard(t.Context(), test.capability, test.checker)
			} else {
				got, err = registry.Version(t.Context(), test.capability, test.checker)
			}
			if got != test.want {
				t.Errorf("checker=%s got=%q want=%q", test.checker, got, test.want)
			}
			if (err != nil) != test.wantErr {
				t.Errorf("checker=%s err=%v wantErr=%t", test.checker, err, test.wantErr)
			}
		})
	}
}

func TestInvalidCheckerIsRejected(t *testing.T) {
	registry := New("/checkout")
	_, err := registry.Version(t.Context(), "application/alpha", "alpha_version; true")
	if !errors.Is(err, ErrInvalidChecker) {
		t.Errorf("err=%v want %v", err, ErrInvalidChecker)
	}
}

func TestEachCheckerHasOneImplementation(t *testing.T) {
	root := repositoryRoot(t)
	checkers, err := declaredCheckers(filepath.Join(root, "provision"))
	if err != nil {
		t.Fatalf("read declared checkers: %v", err)
	}
	if len(checkers) == 0 {
		t.Fatal("no checkers declared")
	}
	for _, key := range checkers {
		parts := strings.SplitN(key, "/", 3)
		_, statErr := os.Stat(scriptPath(root, parts[0]+"/"+parts[1]))
		hasLegacy := statErr == nil
		hasGo := goRoutes[key]
		if hasLegacy && hasGo {
			t.Errorf("checker=%s has both a Go route and a legacy script", key)
		}
		if !hasLegacy && !hasGo {
			t.Errorf("checker=%s has no implementation", key)
		}
	}
}

func declaredCheckers(provision string) ([]string, error) {
	var keys []string
	for _, tree := range []string{"application", "task"} {
		matches, err := filepath.Glob(filepath.Join(provision, tree, "*", "report.tsv"))
		if err != nil {
			return nil, err
		}
		for _, path := range matches {
			found, err := readCheckerNames(path, tree)
			if err != nil {
				return nil, err
			}
			keys = append(keys, found...)
		}
	}
	return keys, nil
}

func readCheckerNames(path, tree string) ([]string, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	capability := tree + "/" + filepath.Base(filepath.Dir(path))
	var keys []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) == 3 {
			keys = append(keys, capability+"/"+fields[2])
		}
	}
	return keys, scanner.Err()
}

func TestRepositoryRoutesHaveOneImplementation(t *testing.T) {
	root := repositoryRoot(t)
	matches, err := filepath.Glob(filepath.Join(root, "provision", "repository", "*"))
	if err != nil {
		t.Fatalf("glob repositories: %v", err)
	}
	if len(matches) == 0 {
		t.Fatal("no repositories declared")
	}
	for _, path := range matches {
		name := filepath.Base(path)
		_, hasGo := repositoryByName[name]
		_, statErr := os.Stat(filepath.Join(path, name+".sh"))
		hasLegacy := statErr == nil
		if hasLegacy && hasGo {
			t.Errorf("repository=%s has both a Go route and a legacy script", name)
		}
		if !hasLegacy && !hasGo {
			t.Errorf("repository=%s has no implementation", name)
		}
	}
	for name := range repositoryByName {
		path := filepath.Join(root, "provision", "repository", name, name+".sh")
		if _, err := os.Stat(path); err == nil {
			t.Errorf("repository=%s still has a legacy script", name)
		}
	}
	scripts, err := filepath.Glob(filepath.Join(root, "provision", "repository", "*", "*.sh"))
	if err != nil {
		t.Fatalf("glob legacy scripts: %v", err)
	}
	if len(scripts) != 0 {
		t.Errorf("legacy repository scripts remain: %v", scripts)
	}
}

func TestPackageRoutesHaveOneImplementation(t *testing.T) {
	root := repositoryRoot(t)
	scripts, err := filepath.Glob(filepath.Join(root, "provision", "package", "*", "*.sh"))
	if err != nil {
		t.Fatalf("glob package scripts: %v", err)
	}
	if len(scripts) != 0 {
		t.Errorf("legacy package scripts remain: %v", scripts)
	}
	for name := range packageCatalogFixture(t) {
		if _, ok := packageByName[name]; !ok {
			t.Errorf("package=%s has no Go route", name)
		}
	}
}

func TestTaskRoutesHaveOneImplementation(t *testing.T) {
	root := repositoryRoot(t)
	scripts, err := filepath.Glob(filepath.Join(root, "provision", "task", "*", "*.sh"))
	if err != nil {
		t.Fatalf("glob task scripts: %v", err)
	}
	if len(scripts) != 0 {
		t.Errorf("legacy task scripts remain: %v", scripts)
	}
	for name := range taskByName {
		manifest := filepath.Join(root, "provision", "task", name, "report.tsv")
		if _, err := os.Stat(manifest); err != nil {
			t.Errorf("task=%s has no report manifest: %v", name, err)
		}
	}
}

func TestDomainPackagesDoNotImportBridge(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "workstation", "internal")
	domain := []string{"app", "artifact", "checksums", "dependency", "integrity", "metadata", "pkg", "repository", "resolve", "task"}
	for _, name := range domain {
		dir := filepath.Join(root, name)
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, entry.Name()), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", entry.Name(), err)
			}
			for _, spec := range file.Imports {
				if strings.Contains(spec.Path.Value, "/internal/capability") {
					t.Errorf("domain package %s imports the capability bridge", name)
				}
			}
		}
	}
}

func ExampleRegistry_Version() {
	registry := New("/checkout").WithRunner(func(context.Context, string, string) (string, error) {
		return "v1.2.3", nil
	})
	version, err := registry.Version(context.Background(), "application/alpha", "alpha_version")
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(version)
	// Output: v1.2.3
}
