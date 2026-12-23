package capability

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/manifest"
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
	checkers, err := declaredCheckers(manifest.Files)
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
}

func declaredCheckers(fsys fs.FS) ([]string, error) {
	var keys []string
	for _, tree := range []string{"application", "task"} {
		matches, err := fs.Glob(fsys, "data/"+tree+"/*/report.tsv")
		if err != nil {
			return nil, err
		}
		for _, file := range matches {
			found, err := readCheckerNames(fsys, file, tree)
			if err != nil {
				return nil, err
			}
			keys = append(keys, found...)
		}
	}
	return keys, nil
}

func readCheckerNames(fsys fs.FS, file, tree string) ([]string, error) {
	raw, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	capability := tree + "/" + path.Base(path.Dir(file))
	var keys []string
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) == 3 {
			keys = append(keys, capability+"/"+fields[2])
		}
	}
	return keys, nil
}

func TestTaskRoutesHaveOneImplementation(t *testing.T) {
	for name := range taskByName {
		file := "data/task/" + name + "/report.tsv"
		if _, err := fs.Stat(manifest.Files, file); err != nil {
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
