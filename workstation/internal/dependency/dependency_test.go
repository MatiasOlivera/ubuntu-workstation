package dependency

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func declJSON(packages, applications string) string {
	return "{\"dependsOn\":{\"package\":[" + packages + "],\"application\":[" + applications + "]}}"
}

func TestResolveReadsDeclarationsFromAllTrees(t *testing.T) {
	root := t.TempDir()
	write(t, root, "provision/application/bun/dependencies.json", declJSON(`"unzip"`, ""))
	write(t, root, "provision/repository/docker/dependencies.json", declJSON(`"ca-certificates"`, ""))
	write(t, root, "provision/task/credential-sync/dependencies.json", declJSON(`"curl"`, ""))
	for _, rel := range []string{
		"provision/application/bun/bun.sh",
		"provision/repository/docker/docker.sh",
		"provision/task/credential-sync/credential-sync.sh",
		"provision/package/unzip/unzip.sh",
		"provision/package/ca-certificates/ca-certificates.sh",
		"provision/package/curl/curl.sh",
	} {
		write(t, root, rel, "")
	}

	targets, err := Resolve(root)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	want := map[string]bool{"/package/unzip": false, "/package/ca-certificates": false, "/package/curl": false}
	for _, target := range targets {
		key := "/" + string(target.Kind) + "/" + target.Name
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for key, found := range want {
		if !found {
			t.Errorf("missing target %s in %v", key, targets)
		}
	}
}

func TestResolveDeduplicatesSharedPackage(t *testing.T) {
	root := t.TempDir()
	write(t, root, "provision/application/bun/dependencies.json", declJSON(`"unzip"`, ""))
	write(t, root, "provision/application/fnm/dependencies.json", declJSON(`"unzip"`, ""))
	for _, rel := range []string{
		"provision/application/bun/bun.sh",
		"provision/application/fnm/fnm.sh",
		"provision/package/unzip/unzip.sh",
	} {
		write(t, root, rel, "")
	}

	targets, err := Resolve(root)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	count := 0
	for _, target := range targets {
		if target.Kind == PackageKind && target.Name == "unzip" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("unzip resolved %d times, want 1: %v", count, targets)
	}
}

func TestResolveOrdersApplicationDependenciesFirst(t *testing.T) {
	root := t.TempDir()
	write(t, root, "provision/application/obs-plugins/dependencies.json", declJSON("", `"obs"`))
	write(t, root, "provision/application/obs/dependencies.json", declJSON("", `"flatpak"`))
	write(t, root, "provision/application/obs-plugins/obs-plugins.sh", "")
	write(t, root, "provision/application/obs/obs.sh", "")
	write(t, root, "provision/application/flatpak/flatpak.sh", "")

	targets, err := Resolve(root)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	flatpak, obs, plugins := -1, -1, -1
	for i, target := range targets {
		if target.Kind != ApplicationKind {
			continue
		}
		switch target.Name {
		case "flatpak":
			flatpak = i
		case "obs":
			obs = i
		case "obs-plugins":
			plugins = i
		}
	}
	if flatpak < 0 || obs < 0 || plugins < 0 || flatpak >= obs || obs >= plugins {
		t.Fatalf("want flatpak before obs before obs-plugins, got %v", targets)
	}
}

func TestResolveOrdersRepositoryDependencies(t *testing.T) {
	root := t.TempDir()
	write(t, root, "provision/repository/flathub/dependencies.json", declJSON("", `"flatpak"`))
	write(t, root, "provision/application/obs/dependencies.json", `{"dependsOn":{"repository":["flathub"]}}`)
	write(t, root, "provision/application/obs-plugins/dependencies.json", declJSON("", `"obs"`))
	write(t, root, "provision/application/flatpak/flatpak.sh", "")
	write(t, root, "provision/repository/flathub/flathub.sh", "")
	write(t, root, "provision/application/obs/obs.sh", "")
	write(t, root, "provision/application/obs-plugins/obs-plugins.sh", "")

	targets, err := Resolve(root)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	flatpak, flathub, obs, plugins := -1, -1, -1, -1
	for i, target := range targets {
		switch {
		case target.Kind == ApplicationKind && target.Name == "flatpak":
			flatpak = i
		case target.Kind == RepositoryKind && target.Name == "flathub":
			flathub = i
		case target.Kind == ApplicationKind && target.Name == "obs":
			obs = i
		case target.Kind == ApplicationKind && target.Name == "obs-plugins":
			plugins = i
		}
	}
	if flatpak < 0 || flathub < 0 || obs < 0 || plugins < 0 || flatpak >= flathub || flathub >= obs || obs >= plugins {
		t.Fatalf("want flatpak before flathub before obs before obs-plugins, got %v", targets)
	}
}

func TestResolveRejectsUnknownTarget(t *testing.T) {
	root := t.TempDir()
	write(t, root, "provision/application/bun/dependencies.json", declJSON("", `"missing"`))
	write(t, root, "provision/application/bun/bun.sh", "")

	_, err := Resolve(root)
	if err == nil {
		t.Fatal("Resolve accepted an unknown application")
	}
	if !strings.Contains(err.Error(), "bun") || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("error should name owner and target: %v", err)
	}
}

func TestResolveRejectsCycle(t *testing.T) {
	root := t.TempDir()
	write(t, root, "provision/application/a/dependencies.json", declJSON("", `"b"`))
	write(t, root, "provision/application/b/dependencies.json", declJSON("", `"a"`))
	write(t, root, "provision/application/a/a.sh", "")
	write(t, root, "provision/application/b/b.sh", "")

	_, err := Resolve(root)
	if err == nil {
		t.Fatal("Resolve accepted a dependency cycle")
	}
	if !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("error should report a cycle: %v", err)
	}
}

func TestResolveAcceptsNoDeclarations(t *testing.T) {
	targets, err := Resolve(t.TempDir())
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(targets) != 0 {
		t.Fatalf("want no targets, got %v", targets)
	}
}

func TestResolveRejectsMalformedDeclaration(t *testing.T) {
	root := t.TempDir()
	write(t, root, "provision/application/bun/dependencies.json", "{not json")

	_, err := Resolve(root)
	if err == nil {
		t.Fatal("Resolve accepted malformed JSON")
	}
	if !strings.Contains(err.Error(), "bun") {
		t.Fatalf("error should name the owner: %v", err)
	}
}

func TestResolveRejectsUnknownKind(t *testing.T) {
	root := t.TempDir()
	write(t, root, "provision/application/bun/dependencies.json", `{"dependsOn":{"binary":["unzip"]}}`)

	_, err := Resolve(root)
	if err == nil || !strings.Contains(err.Error(), "binary") {
		t.Fatalf("error should name the unknown kind: %v", err)
	}
}
