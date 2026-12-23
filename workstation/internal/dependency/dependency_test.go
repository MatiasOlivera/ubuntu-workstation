package dependency

import (
	"strings"
	"testing"
	"testing/fstest"
)

func declJSON(packages, applications string) string {
	return "{\"dependsOn\":{\"package\":[" + packages + "],\"application\":[" + applications + "]}}"
}

func manifestFS(files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, content := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

func TestResolveReadsDeclarationsFromAllTrees(t *testing.T) {
	fsys := manifestFS(map[string]string{
		"data/application/bun/dependencies.json":      declJSON(`"unzip"`, ""),
		"data/repository/docker/dependencies.json":    declJSON(`"ca-certificates"`, ""),
		"data/task/credential-sync/dependencies.json": declJSON(`"curl"`, ""),
		"data/application/bun/report.tsv":             "",
		"data/repository/docker/report.tsv":           "",
		"data/task/credential-sync/report.tsv":        "",
		"data/application/unzip/report.tsv":           "",
		"data/application/ca-certificates/report.tsv": "",
		"data/application/curl/report.tsv":            "",
	})

	targets, err := Resolve(fsys)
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
	fsys := manifestFS(map[string]string{
		"data/application/bun/dependencies.json": declJSON(`"unzip"`, ""),
		"data/application/fnm/dependencies.json": declJSON(`"unzip"`, ""),
	})

	targets, err := Resolve(fsys)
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
	fsys := manifestFS(map[string]string{
		"data/application/obs-plugins/dependencies.json": declJSON("", `"obs"`),
		"data/application/obs/dependencies.json":         declJSON("", `"flatpak"`),
		"data/application/flatpak/report.tsv":            "",
	})

	targets, err := Resolve(fsys)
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
	fsys := manifestFS(map[string]string{
		"data/repository/flathub/dependencies.json":      declJSON("", `"flatpak"`),
		"data/application/obs/dependencies.json":         `{"dependsOn":{"repository":["flathub"]}}`,
		"data/application/obs-plugins/dependencies.json": declJSON("", `"obs"`),
		"data/application/flatpak/report.tsv":            "",
	})

	targets, err := Resolve(fsys)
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
	fsys := manifestFS(map[string]string{
		"data/application/bun/dependencies.json": declJSON("", `"missing"`),
	})

	_, err := Resolve(fsys)
	if err == nil {
		t.Fatal("Resolve accepted an unknown application")
	}
	if !strings.Contains(err.Error(), "bun") || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("error should name owner and target: %v", err)
	}
}

func TestResolveRejectsCycle(t *testing.T) {
	fsys := manifestFS(map[string]string{
		"data/application/a/dependencies.json": declJSON("", `"b"`),
		"data/application/b/dependencies.json": declJSON("", `"a"`),
	})

	_, err := Resolve(fsys)
	if err == nil {
		t.Fatal("Resolve accepted a dependency cycle")
	}
	if !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("error should report a cycle: %v", err)
	}
}

func TestResolveAcceptsNoDeclarations(t *testing.T) {
	targets, err := Resolve(fstest.MapFS{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(targets) != 0 {
		t.Fatalf("want no targets, got %v", targets)
	}
}

func TestResolveRejectsMalformedDeclaration(t *testing.T) {
	fsys := manifestFS(map[string]string{
		"data/application/bun/dependencies.json": "{not json",
	})

	_, err := Resolve(fsys)
	if err == nil {
		t.Fatal("Resolve accepted malformed JSON")
	}
	if !strings.Contains(err.Error(), "bun") {
		t.Fatalf("error should name the owner: %v", err)
	}
}

func TestResolveRejectsUnknownKind(t *testing.T) {
	fsys := manifestFS(map[string]string{
		"data/application/bun/dependencies.json": `{"dependsOn":{"binary":["unzip"]}}`,
	})

	_, err := Resolve(fsys)
	if err == nil || !strings.Contains(err.Error(), "binary") {
		t.Fatalf("error should name the unknown kind: %v", err)
	}
}
