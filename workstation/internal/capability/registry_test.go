package capability

import (
	"bufio"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// goRoutes records checkers with a Go implementation; a stage flips a checker
// by adding it here and deleting its legacy script in the same change.
var goRoutes = map[string]bool{
	"application/antigravity-cli/antigravity_cli_version":                 true,
	"application/anythingllm/anythingllm_version":                         true,
	"application/beekeeper-studio/beekeeper_studio_version":               true,
	"application/bitwarden-cli/bitwarden_cli_version":                     true,
	"application/bun/bun_version":                                         true,
	"application/chezmoi/chezmoi_version":                                 true,
	"application/fnm/fnm_guard":                                           true,
	"application/fnm/fnm_version":                                         true,
	"application/chrome/chrome_version":                                   true,
	"application/copilot/copilot_version":                                 true,
	"application/curl/curl_version":                                       true,
	"application/cursor-cli/cursor_cli_version":                           true,
	"application/cursor-ide/cursor_ide_version":                           true,
	"application/deja-vu/deja_vu_guard":                                   true,
	"application/deja-vu/deja_vu_version":                                 true,
	"application/discord/discord_version":                                 true,
	"application/docker-compose/docker_compose_version":                   true,
	"application/docker/docker_version":                                   true,
	"application/flatpak/flatpak_version":                                 true,
	"application/fonts/fonts_version":                                     true,
	"application/fsearch/fsearch_version":                                 true,
	"application/fuse/fuse_version":                                       true,
	"application/ghostty/ghostty_guard":                                   true,
	"application/ghostty/ghostty_version":                                 true,
	"application/git/git_version":                                         true,
	"application/github-cli/github_cli_version":                           true,
	"application/gitkraken/gitkraken_version":                             true,
	"application/gnome-browser-connector/gnome_browser_connector_version": true,
	"application/handy/handy_guard":                                       true,
	"application/handy/handy_version":                                     true,
	"application/homebrew/homebrew_version":                               true,
	"application/keyring/keyring_version":                                 true,
	"application/make/make_version":                                       true,
	"application/node/node_version":                                       true,
	"application/obs-plugins/obs_plugins_version":                         true,
	"application/obs/obs_version":                                         true,
	"application/obsidian/obsidian_version":                               true,
	"application/oh-my-zsh-plugins/oh_my_zsh_plugins_version":             true,
	"application/oh-my-zsh/oh_my_zsh_version":                             true,
	"application/ollama/ollama_version":                                   true,
	"application/opencode/opencode_version":                               true,
	"application/orca/orca_version":                                       true,
	"application/pip/pip_version":                                         true,
	"application/pipx/pipx_version":                                       true,
	"application/pnpm/pnpm_version":                                       true,
	"application/postman/postman_version":                                 true,
	"application/powerlevel10k/powerlevel10k_version":                     true,
	"application/pulseaudio-utils/pulseaudio_utils_version":               true,
	"application/sbx/sbx_version":                                         true,
	"application/spotify/spotify_version":                                 true,
	"application/synaptic/synaptic_version":                               true,
	"application/timeshift/timeshift_version":                             true,
	"application/uv/uv_version":                                           true,
	"application/vscode/vscode_version":                                   true,
	"application/zoxide/zoxide_version":                                   true,
	"application/zsh/zsh_guard":                                           true,
	"application/zsh/zsh_version":                                         true,
	"task/credential-sync/credential_sync_guard":                          true,
	"task/dotfiles/dotfiles_guard":                                        true,
	"task/git-identity/git_identity_guard":                                true,
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test source")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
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
		if !goRoutes[key] {
			t.Errorf("checker=%s has no Go implementation", key)
		}
	}
	for _, tree := range []string{"application", "task"} {
		scripts, err := filepath.Glob(filepath.Join(root, "provision", tree, "*", "*.sh"))
		if err != nil {
			t.Fatalf("glob legacy scripts: %v", err)
		}
		if len(scripts) != 0 {
			t.Errorf("legacy %s scripts remain: %v", tree, scripts)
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
