package capability

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type recordedCall struct {
	stdin string
	args  []string
}

type repositoryRecorder struct {
	calls   []recordedCall
	fetches []string
	refs    string
}

func (r *repositoryRecorder) deps() RepositoryDeps {
	return RepositoryDeps{
		Run: func(_ context.Context, stdin string, args ...string) (string, error) {
			r.calls = append(r.calls, recordedCall{stdin: stdin, args: slices.Clone(args)})
			if slices.Contains(args, "remote-ls") {
				return r.refs, nil
			}
			if slices.Contains(args, "--dearmor") && !slices.Contains(args, "-o") && !slices.Contains(args, "--output") {
				return "dearmored fixture\n", nil
			}
			return "", nil
		},
		Fetch: func(_ context.Context, rawURL string) ([]byte, error) {
			r.fetches = append(r.fetches, rawURL)
			return []byte("fixture key\n"), nil
		},
		Facts: func(context.Context) (string, string, error) {
			return "noble", "amd64", nil
		},
	}
}

const (
	keyData      = "fixture key\n"
	dearmoredKey = "dearmored fixture\n"
	sourceDir    = "/etc/apt/sources.list.d/"
)

func withoutSourceBytes(calls []recordedCall) []recordedCall {
	out := slices.Clone(calls)
	for i := range out {
		if isSourceWrite(out[i]) {
			out[i].stdin = ""
		}
	}
	return out
}

func isSourceWrite(call recordedCall) bool {
	return len(call.args) == 3 && call.args[0] == "sudo" && call.args[1] == "tee" &&
		strings.HasPrefix(call.args[2], sourceDir)
}

func TestRegisterRepository(t *testing.T) {
	tests := []struct {
		name     string
		golden   string
		fetchURL string
		want     []recordedCall
	}{
		{
			name:     "chrome",
			golden:   "google-chrome.sources",
			fetchURL: "https://dl.google.com/linux/linux_signing_key.pub",
			want: []recordedCall{
				{keyData, []string{"sudo", "gpg", "--dearmor", "--yes", "-o", "/usr/share/keyrings/google-chrome.gpg"}},
				{"", []string{"sudo", "tee", sourceDir + "google-chrome.sources"}},
				{"", []string{"sudo", "rm", "-f", sourceDir + "google-chrome.list"}},
			},
		},
		{
			name:     "cursor",
			golden:   "cursor.sources",
			fetchURL: "https://downloads.cursor.com/keys/anysphere.asc",
			want: []recordedCall{
				{keyData, []string{"gpg", "--dearmor"}},
				{dearmoredKey, []string{"sudo", "tee", "/usr/share/keyrings/anysphere.gpg"}},
				{"", []string{"sudo", "tee", sourceDir + "cursor.sources"}},
				{"", []string{"sudo", "rm", "-f", sourceDir + "cursor.list"}},
				{"", []string{"sudo", "rm", "-f", "/etc/apt/keyrings/cursor.gpg"}},
			},
		},
		{
			name:   "docker",
			golden: "docker.sources",
			want: []recordedCall{
				{"", []string{"sudo", "install", "-m", "0755", "-d", "/etc/apt/keyrings"}},
				{"", []string{"sudo", "curl", "-fsSL", "https://download.docker.com/linux/ubuntu/gpg", "-o", "/etc/apt/keyrings/docker.asc"}},
				{"", []string{"sudo", "chmod", "a+r", "/etc/apt/keyrings/docker.asc"}},
				{"", []string{"sudo", "tee", sourceDir + "docker.sources"}},
				{"", []string{"sudo", "rm", "-f", sourceDir + "docker.list"}},
			},
		},
		{
			name:     "fsearch",
			golden:   "fsearch.sources",
			fetchURL: "https://keyserver.ubuntu.com/pks/lookup?op=get&search=0x75555AFF5215AD9DBFD8CDB952B2FFB2DC496F40",
			want: []recordedCall{
				{keyData, []string{"sudo", "gpg", "--dearmor", "--yes", "-o", "/usr/share/keyrings/fsearch.gpg"}},
				{"", []string{"sudo", "tee", sourceDir + "fsearch.sources"}},
				{"", []string{"sudo", "rm", "-f", sourceDir + "fsearch.list"}},
			},
		},
		{
			name:   "github-cli",
			golden: "github-cli.sources",
			want: []recordedCall{
				{"", []string{"sudo", "install", "-m", "0755", "-d", "/etc/apt/keyrings"}},
				{"", []string{"sudo", "curl", "-fsSL", "https://cli.github.com/packages/githubcli-archive-keyring.gpg", "-o", "/etc/apt/keyrings/githubcli-archive-keyring.gpg"}},
				{"", []string{"sudo", "chmod", "go+r", "/etc/apt/keyrings/githubcli-archive-keyring.gpg"}},
				{"", []string{"sudo", "tee", sourceDir + "github-cli.sources"}},
				{"", []string{"sudo", "rm", "-f", sourceDir + "github-cli.list"}},
			},
		},
		{
			name:     "spotify",
			golden:   "spotify.list",
			fetchURL: "https://download.spotify.com/debian/pubkey_5384CE82BA52C83A.asc",
			want: []recordedCall{
				{keyData, []string{"sudo", "gpg", "--dearmor", "--yes", "-o", "/etc/apt/trusted.gpg.d/spotify.gpg"}},
				{"", []string{"sudo", "tee", sourceDir + "spotify.list"}},
				{"", []string{"sudo", "rm", "-f", sourceDir + "spotify.sources"}},
			},
		},
		{
			name:     "vscode",
			golden:   "vscode.sources",
			fetchURL: "https://packages.microsoft.com/keys/microsoft.asc",
			want: []recordedCall{
				{keyData, []string{"sudo", "gpg", "--dearmor", "--yes", "-o", "/usr/share/keyrings/microsoft.gpg"}},
				{"", []string{"sudo", "tee", sourceDir + "vscode.sources"}},
				{"", []string{"sudo", "rm", "-f", sourceDir + "vscode.list"}},
			},
		},
		{
			name:     "beekeeper-studio",
			golden:   "beekeeper-studio-app.list",
			fetchURL: "https://deb.beekeeperstudio.io/beekeeper.key",
			want: []recordedCall{
				{keyData, []string{"sudo", "gpg", "--dearmor", "--yes", "--output", "/usr/share/keyrings/beekeeper.gpg"}},
				{"", []string{"sudo", "chmod", "go+r", "/usr/share/keyrings/beekeeper.gpg"}},
				{"", []string{"sudo", "tee", sourceDir + "beekeeper-studio-app.list"}},
				{"", []string{"sudo", "rm", "-f", sourceDir + "beekeeper-studio-app.sources"}},
			},
		},
	}

	fixtures := filepath.Join("testdata", "repository")
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := &repositoryRecorder{}
			var status strings.Builder
			registry := New("/checkout").WithRepositoryDeps(recorder.deps()).WithOutput(&status)
			if err := registry.Register(t.Context(), test.name); err != nil {
				t.Fatalf("name=%s err=%v", test.name, err)
			}
			if got := withoutSourceBytes(recorder.calls); !reflect.DeepEqual(got, test.want) {
				t.Errorf("name=%s calls=%v want=%v", test.name, got, test.want)
			}
			wantFetches := []string{}
			if test.fetchURL != "" {
				wantFetches = append(wantFetches, test.fetchURL)
			}
			if !slices.Equal(recorder.fetches, wantFetches) {
				t.Errorf("name=%s fetches=%v want=%v", test.name, recorder.fetches, wantFetches)
			}
			wantBytes, err := os.ReadFile(filepath.Join(fixtures, test.golden))
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}
			var written bool
			for _, call := range recorder.calls {
				if isSourceWrite(call) {
					if call.stdin != string(wantBytes) {
						t.Errorf("name=%s source=%q want=%q", test.name, call.stdin, wantBytes)
					}
					written = true
				}
			}
			if !written {
				t.Errorf("name=%s wrote no apt source", test.name)
			}
			if status.Len() != 0 {
				t.Errorf("name=%s status=%q want empty", test.name, status.String())
			}
		})
	}
}

func TestRegisterFlathub(t *testing.T) {
	tests := []struct {
		name    string
		refs    string
		failAdd bool
		want    string
		state   string
	}{
		{name: "reachable", refs: "app/org.obs\n", want: "", state: "1"},
		{name: "no refs", refs: "", want: "skip: flathub unreachable (no remote refs)\n", state: "0"},
		{name: "remote add failed", failAdd: true, want: "skip: flathub unreachable (remote-add failed)\n", state: "0"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := &repositoryRecorder{refs: test.refs}
			deps := recorder.deps()
			if test.failAdd {
				deps.Run = func(ctx context.Context, stdin string, args ...string) (string, error) {
					recorder.calls = append(recorder.calls, recordedCall{stdin, slices.Clone(args)})
					if slices.Contains(args, "remote-add") {
						return "", errors.New("unreachable")
					}
					return test.refs, nil
				}
			}
			stateFile := filepath.Join(t.TempDir(), "flathub.state")
			t.Setenv("UW_FLATHUB_STATE_FILE", stateFile)
			var status strings.Builder
			registry := New("/checkout").WithRepositoryDeps(deps).WithOutput(&status)
			if err := registry.Register(t.Context(), "flathub"); err != nil {
				t.Fatalf("flathub err=%v", err)
			}
			if status.String() != test.want {
				t.Errorf("status=%q want=%q", status.String(), test.want)
			}
			got, err := os.ReadFile(stateFile)
			if err != nil {
				t.Fatalf("read state: %v", err)
			}
			if string(got) != test.state {
				t.Errorf("state=%q want=%q", got, test.state)
			}
			if len(recorder.fetches) != 0 {
				t.Errorf("flathub fetched %v, want none", recorder.fetches)
			}
		})
	}
}

func TestRegisterRejectsUnknownRepository(t *testing.T) {
	registry := New("/checkout")
	err := registry.Register(t.Context(), "missing")
	if !errors.Is(err, ErrUnknownRepository) {
		t.Errorf("err=%v want %v", err, ErrUnknownRepository)
	}
}

func TestCatalogCoversDeclaredRepositories(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join(repositoryRoot(t), "provision", "repository", "*"))
	if err != nil {
		t.Fatalf("glob repositories: %v", err)
	}
	if len(matches) != len(repositoryCatalog) {
		t.Errorf("declared=%d catalog=%d", len(matches), len(repositoryCatalog))
	}
	for _, path := range matches {
		name := filepath.Base(path)
		if _, ok := repositoryByName[name]; !ok {
			t.Errorf("name=%s has no Go catalog entry", name)
		}
	}
}

func ExampleRegistry_Register() {
	registry := New("/checkout").WithRepositoryDeps(RepositoryDeps{
		Run:   func(context.Context, string, ...string) (string, error) { return "", nil },
		Fetch: func(context.Context, string) ([]byte, error) { return []byte("key\n"), nil },
		Facts: func(context.Context) (string, string, error) { return "noble", "amd64", nil },
	}).WithOutput(os.Stdout)
	if err := registry.Register(context.Background(), "spotify"); err != nil {
		fmt.Println(err)
	}
	// Output:
}
