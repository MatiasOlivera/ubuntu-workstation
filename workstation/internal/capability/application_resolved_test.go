package capability

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/artifact"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/resolve"
	domaintask "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

const resolvedArtifactBytes = "verified artifact bytes"

func resolvedDigest(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

func resolvedSHA512(data string) string {
	sum := sha512.Sum512([]byte(data))
	return hex.EncodeToString(sum[:])
}

func resolvedRelease(owner, repo, tag, asset, digest string) []byte {
	base := releasePrefix(owner, repo, tag)
	return []byte(fmt.Sprintf(`{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":%q,"digest":"sha256:%s"}]}`, tag, asset, base+asset, digest))
}

// resolvedRunFake records commands and fakes the extract/install/version tools.
// Staged binaries are absolute paths; installed names only answer after install.
func resolvedRunFake(cmds *[]string, installed *bool) func(context.Context, Exec) (string, error) {
	return func(_ context.Context, e Exec) (string, error) {
		line := strings.Join(e.Args, " ")
		*cmds = append(*cmds, line)
		switch e.Args[0] {
		case "tar":
			dir := ""
			for i, a := range e.Args {
				if a == "-C" && i+1 < len(e.Args) {
					dir = e.Args[i+1]
				}
			}
			members := e.Args[5:]
			if len(members) == 0 {
				members = []string{"uv-x86_64-unknown-linux-gnu/uv", "uv-x86_64-unknown-linux-gnu/uvx"}
			}
			for _, m := range members {
				path := filepath.Join(dir, m)
				// #nosec G301 -- test extraction dir
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					return "", err
				}
				// #nosec G306 -- fake staged binary must be executable by the runner
				if err := os.WriteFile(path, []byte("#!/bin/sh\necho 1.2.3\n"), 0o755); err != nil {
					return "", err
				}
			}
			return "", nil
		case "unzip":
			if len(e.Args) > 1 && e.Args[1] == "-p" && e.Out != nil {
				_, err := io.WriteString(e.Out, "#!/bin/sh\necho 1.2.3\n")
				return "", err
			}
			return "", nil
		case "install", "sudo":
			if e.Args[0] == "install" || (len(e.Args) > 1 && e.Args[1] == "install") {
				*installed = true
				dest := e.Args[len(e.Args)-1]
				if !strings.HasPrefix(dest, "/usr/") && !strings.HasPrefix(dest, "/etc/") {
					// #nosec G306 -- fake installed binary must be executable
					if err := os.WriteFile(dest, []byte("#!/bin/sh\necho 1.2.3\n"), 0o755); err != nil {
						return "", err
					}
				}
			}
			if len(e.Args) > 1 && e.Args[1] == "ln" {
				*installed = true
			}
			return "", nil
		case "chmod":
			return "", nil
		case "apparmor_parser":
			return "apparmor_parser 4.0.0\n", nil
		default:
			if strings.HasPrefix(e.Args[0], "/") || *installed {
				if len(e.Args) > 1 && e.Args[1] == "default" {
					return "24\n", nil
				}
				return "1.2.3\n", nil
			}
			return "", errors.New("not installed")
		}
	}
}

type resolvedCase struct {
	name       string
	install    func(context.Context, Registry) error
	version    func(context.Context, Registry) (string, error)
	fetch      map[string][]byte
	wantOut    string
	wantSkip   string
	checkExtra func(t *testing.T, r Registry, cmds []string)
}

func TestResolvedApplicationsInstallAndRerun(t *testing.T) {
	digest := resolvedDigest(resolvedArtifactBytes)
	cases := []resolvedCase{
		{
			name: "bun", install: installBun, version: bunVersion,
			fetch: map[string][]byte{
				"https://api.github.com/repos/oven-sh/bun/releases/latest":                  []byte(`{"tag_name":"v1.2.3","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/v1.2.3/bun-linux-x64.zip"},{"name":"SHASUMS256.txt","browser_download_url":"https://github.com/oven-sh/bun/releases/download/v1.2.3/SHASUMS256.txt"}]}`),
				"https://github.com/oven-sh/bun/releases/download/v1.2.3/SHASUMS256.txt":    []byte(digest + "  bun-linux-x64.zip\n"),
				"https://github.com/oven-sh/bun/releases/download/v1.2.3/bun-linux-x64.zip": []byte(resolvedArtifactBytes),
			},
			wantOut: "installed: bun 1.2.3\n", wantSkip: "skip: bun already installed",
		},
		{
			name: "pnpm", install: installPnpm, version: pnpmVersion,
			fetch: map[string][]byte{
				"https://api.github.com/repos/pnpm/pnpm/releases/latest":                       resolvedRelease("pnpm", "pnpm", "v10.1.2", "pnpm-linux-x64.tar.gz", digest),
				"https://github.com/pnpm/pnpm/releases/download/v10.1.2/pnpm-linux-x64.tar.gz": []byte(resolvedArtifactBytes),
			},
			wantOut: "installed: pnpm 1.2.3\n", wantSkip: "skip: pnpm already installed",
		},
		{
			name: "fnm", install: installFnm, version: fnmVersion,
			fetch: map[string][]byte{
				"https://api.github.com/repos/Schniz/fnm/releases/latest":              resolvedRelease("Schniz", "fnm", "v1.1.0", "fnm-linux.zip", digest),
				"https://github.com/Schniz/fnm/releases/download/v1.1.0/fnm-linux.zip": []byte(resolvedArtifactBytes),
			},
			wantOut: "installed: fnm 1.2.3 (verified with GitHub SHA-256)\n", wantSkip: "skip: fnm already installed",
			checkExtra: func(t *testing.T, r Registry, _ []string) {
				state, err := guardFnm(t.Context(), r)
				if err != nil || state != domaintask.GuardPresent {
					t.Errorf("guard fnm: got %q, %v; want PRESENT", state, err)
				}
			},
		},
		{
			name: "opencode", install: installOpencode, version: opencodeVersion,
			fetch: map[string][]byte{
				"https://raw.githubusercontent.com/anomalyco/homebrew-tap/master/opencode-v2.rb": []byte(fmt.Sprintf("version \"2.10.4\"\nurl \"https://opencode.ai/files/bin/2.10.4/opencode-linux-x64-baseline.tar.gz\"\nsha256 \"%s\"\n", digest)),
				"https://opencode.ai/files/bin/2.10.4/opencode-linux-x64-baseline.tar.gz":        []byte(resolvedArtifactBytes),
			},
			wantOut: "installed: opencode 1.2.3 to ", wantSkip: "skip: opencode already installed",
		},
		{
			name: "uv", install: installUV, version: uvVersion,
			fetch: map[string][]byte{
				"https://api.github.com/repos/astral-sh/uv/releases/latest":                                          []byte(`{"tag_name":"0.7.12","assets":[{"name":"uv-x86_64-unknown-linux-gnu.tar.gz"}]}`),
				"https://github.com/astral-sh/uv/releases/download/0.7.12/uv-x86_64-unknown-linux-gnu.tar.gz.sha256": []byte(digest + "  uv-x86_64-unknown-linux-gnu.tar.gz\n"),
				"https://github.com/astral-sh/uv/releases/download/0.7.12/uv-x86_64-unknown-linux-gnu.tar.gz":        []byte(resolvedArtifactBytes),
			},
			wantOut: "installed: uv 1.2.3 to ", wantSkip: "skip: uv already installed",
		},
		{
			name: "bitwarden-cli", install: installBitwardenCLI, version: bitwardenCLIVersion,
			fetch: map[string][]byte{
				"https://api.github.com/repos/bitwarden/clients/releases?per_page=100":                           []byte(fmt.Sprintf(`[{"tag_name":"cli-v2025.6.0","assets":[{"name":"bw-bit-linux-2025.6.0.zip","browser_download_url":"https://github.com/bitwarden/clients/releases/download/cli-v2025.6.0/bw-bit-linux-2025.6.0.zip","digest":"sha256:%s"}]}]`, digest)),
				"https://github.com/bitwarden/clients/releases/download/cli-v2025.6.0/bw-bit-linux-2025.6.0.zip": []byte(resolvedArtifactBytes),
			},
			wantOut: "installed: bitwarden-cli 1.2.3 to ", wantSkip: "skip: bitwarden-cli already installed",
		},
		{
			name: "chezmoi", install: installChezmoi, version: chezmoiVersion,
			fetch: map[string][]byte{
				"https://api.github.com/repos/twpayne/chezmoi/releases/latest":                                   []byte(`{"tag_name":"v2.50.0","assets":[{"name":"chezmoi_2.50.0_linux_amd64.tar.gz","browser_download_url":"https://github.com/twpayne/chezmoi/releases/download/v2.50.0/chezmoi_2.50.0_linux_amd64.tar.gz"},{"name":"chezmoi_2.50.0_checksums.txt","browser_download_url":"https://github.com/twpayne/chezmoi/releases/download/v2.50.0/chezmoi_2.50.0_checksums.txt"}]}`),
				"https://github.com/twpayne/chezmoi/releases/download/v2.50.0/chezmoi_2.50.0_checksums.txt":      []byte(digest + "  chezmoi_2.50.0_linux_amd64.tar.gz\n"),
				"https://github.com/twpayne/chezmoi/releases/download/v2.50.0/chezmoi_2.50.0_linux_amd64.tar.gz": []byte(resolvedArtifactBytes),
			},
			wantOut: "installed: chezmoi 1.2.3 (release v2.50.0)", wantSkip: "skip: chezmoi already installed",
		},
		{
			name: "antigravity-cli", install: installAntigravityCLI, version: antigravityCLIVersion,
			fetch: map[string][]byte{
				"https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests/linux_amd64.json": []byte(fmt.Sprintf(`{"version":"1.5.2","url":"https://storage.googleapis.com/antigravity-public/antigravity-cli/agy_cli_linux_x64.tar.gz","sha512":%q}`, resolvedSHA512(resolvedArtifactBytes))),
				"https://storage.googleapis.com/antigravity-public/antigravity-cli/agy_cli_linux_x64.tar.gz":       []byte(resolvedArtifactBytes),
			},
			wantOut: "installed: antigravity-cli 1.2.3 to ", wantSkip: "skip: antigravity already installed",
		},
		{
			name: "anythingllm", install: installAnythingLLM, version: anythingLLMVersion,
			fetch: map[string][]byte{
				"https://api.github.com/repos/Mintplex-Labs/anything-llm/releases/latest":                            []byte(fmt.Sprintf(`{"tag_name":"v1.9.0","assets":[{"name":"AnythingLLMDesktop.AppImage","browser_download_url":"https://github.com/Mintplex-Labs/anything-llm/releases/download/v1.9.0/AnythingLLMDesktop.AppImage","digest":"sha256:%s"}]}`, digest)),
				"https://github.com/Mintplex-Labs/anything-llm/releases/download/v1.9.0/AnythingLLMDesktop.AppImage": []byte(resolvedArtifactBytes),
			},
			wantOut: "", wantSkip: "skip: anythingllm already installed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cmds []string
			installed := false
			r, out := testAppRegistry(t, AppDeps{
				Fetch: func(_ context.Context, url string) ([]byte, error) {
					data, ok := tc.fetch[url]
					if !ok {
						return nil, fmt.Errorf("unexpected fetch %s", url)
					}
					return data, nil
				},
				Run: resolvedRunFake(&cmds, &installed),
				LookPath: func(name string) (string, error) {
					if !installed {
						return "", errors.New("not installed")
					}
					return "/usr/bin/" + name, nil
				},
			})

			if err := tc.install(t.Context(), r); err != nil {
				t.Fatalf("install: %v", err)
			}
			got := out.String()
			if tc.wantOut != "" && !strings.Contains(got, tc.wantOut) {
				t.Errorf("install output = %q, want %q", got, tc.wantOut)
			}
			if len(cmds) == 0 {
				t.Fatal("install recorded no commands")
			}
			if tc.checkExtra != nil {
				tc.checkExtra(t, r, cmds)
			}
			out.Reset()
			if err := tc.install(t.Context(), r); err != nil {
				t.Fatalf("rerun install: %v", err)
			}
			if got := out.String(); !strings.Contains(got, tc.wantSkip) {
				t.Errorf("rerun output = %q, want %q", got, tc.wantSkip)
			}
		})
	}
}

func TestResolvedApplicationFailsClosed(t *testing.T) {
	digest := resolvedDigest(resolvedArtifactBytes)
	cases := []struct {
		name  string
		fetch map[string][]byte
		verb  func(context.Context, Registry) error
	}{
		{
			name: "tampered archive",
			fetch: map[string][]byte{
				"https://api.github.com/repos/pnpm/pnpm/releases/latest":                       resolvedRelease("pnpm", "pnpm", "v10.1.2", "pnpm-linux-x64.tar.gz", digest),
				"https://github.com/pnpm/pnpm/releases/download/v10.1.2/pnpm-linux-x64.tar.gz": []byte("tampered bytes"),
			},
			verb: installPnpm,
		},
		{
			name: "missing checksum line",
			fetch: map[string][]byte{
				"https://api.github.com/repos/oven-sh/bun/releases/latest":               []byte(`{"tag_name":"v1.2.3","assets":[{"name":"bun-linux-x64.zip","browser_download_url":"https://github.com/oven-sh/bun/releases/download/v1.2.3/bun-linux-x64.zip"},{"name":"SHASUMS256.txt","browser_download_url":"https://github.com/oven-sh/bun/releases/download/v1.2.3/SHASUMS256.txt"}]}`),
				"https://github.com/oven-sh/bun/releases/download/v1.2.3/SHASUMS256.txt": []byte(digest + "  other.zip\n"),
			},
			verb: installBun,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cmds []string
			installed := false
			r, _ := testAppRegistry(t, AppDeps{
				Fetch: func(_ context.Context, url string) ([]byte, error) {
					data, ok := tc.fetch[url]
					if !ok {
						return nil, fmt.Errorf("unexpected fetch %s", url)
					}
					return data, nil
				},
				Run:      resolvedRunFake(&cmds, &installed),
				LookPath: func(string) (string, error) { return "", errors.New("not installed") },
			})
			if err := tc.verb(t.Context(), r); err == nil {
				t.Fatal("invalid artifact accepted")
			}
			for _, cmd := range cmds {
				if strings.HasPrefix(cmd, "install ") || strings.HasPrefix(cmd, "sudo install") {
					t.Fatalf("installed after failed verification: %q", cmd)
				}
			}
		})
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	// #nosec G304 -- fixture name comes from the test table
	data, err := os.ReadFile(filepath.Join("testdata", "application", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

// TestResolvedParserFixtures ports the eight Python unittest bodies and the
// fnm bats metadata cases: each case asserts the same accept/reject verdict.
func TestResolvedParserFixtures(t *testing.T) {
	tests := []struct {
		name    string
		resolve func([]byte) (resolved, error)
		data    []byte
		wantErr bool
		wantVer string
	}{
		{
			name: "bun release with checksums",
			resolve: func(raw []byte) (resolved, error) {
				return resolveGitHubRaw(raw, "bun-linux-x64.zip", func(a artifact.Artifact) error {
					return resolvedURL(a, releasePrefix("oven-sh", "bun", a.Version)+"bun-linux-x64.zip")
				})
			},
			data: readFixture(t, "bun_release.json"), wantVer: "bun-v1.2.3",
		},
		{
			name: "pnpm inline digest",
			resolve: func(raw []byte) (resolved, error) {
				return resolveGitHubRaw(raw, "pnpm-linux-x64.tar.gz", nil)
			},
			data: readFixture(t, "pnpm_release.json"), wantVer: "v10.1.2",
		},
		{
			name: "fnm inline digest",
			resolve: func(raw []byte) (resolved, error) {
				return resolveGitHubRaw(raw, "fnm-linux.zip", nil)
			},
			data: readFixture(t, "fnm_release.json"), wantVer: "v1.1.0",
		},
		{
			name: "anythingllm inline digest",
			resolve: func(raw []byte) (resolved, error) {
				return resolveGitHubRaw(raw, "AnythingLLMDesktop.AppImage", nil)
			},
			data: readFixture(t, "anythingllm_release.json"), wantVer: "v1.9.0",
		},
		{
			name: "fnm duplicate asset rejected",
			resolve: func(raw []byte) (resolved, error) {
				return resolveGitHubRaw(raw, "fnm-linux.zip", nil)
			},
			data:    []byte(strings.Replace(string(readFixture(t, "fnm_release.json")), "}]}", `,{"name":"fnm-linux.zip","browser_download_url":"https://github.com/Schniz/fnm/releases/download/v1.1.0/fnm-linux.zip"}]}`, 1)),
			wantErr: true,
		},
		{
			name: "fnm non-github asset rejected",
			resolve: func(raw []byte) (resolved, error) {
				return resolveGitHubRaw(raw, "fnm-linux.zip", nil)
			},
			data:    []byte(strings.Replace(string(readFixture(t, "fnm_release.json")), "github.com/Schniz", "evil.example/Schniz", 1)),
			wantErr: true,
		},
		{
			name: "fnm missing digest rejected",
			resolve: func(raw []byte) (resolved, error) {
				return resolveGitHubRaw(raw, "fnm-linux.zip", nil)
			},
			data:    []byte(strings.Replace(string(readFixture(t, "fnm_release.json")), `,"digest":"sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"`, "", 1)),
			wantErr: true,
		},
		{
			name: "malformed release rejected",
			resolve: func(raw []byte) (resolved, error) {
				return resolveGitHubRaw(raw, "fnm-linux.zip", nil)
			},
			data: []byte("not json"), wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.resolve(tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("invalid fixture accepted: %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("valid fixture rejected: %v", err)
			}
			if got.artifact.Version != tc.wantVer {
				t.Errorf("version = %q, want %q", got.artifact.Version, tc.wantVer)
			}
		})
	}
}

func TestResolvedFormulaAndManifestFixtures(t *testing.T) {
	formula := readFixture(t, "opencode_formula.rb")
	a, i, _, err := resolve.FromFormula(formula, "opencode-linux-x64-baseline.tar.gz")
	if err != nil {
		t.Fatalf("valid formula rejected: %v", err)
	}
	if a.Version != "2.10.4" || i.Algorithm != "sha256" {
		t.Errorf("formula parsed incorrectly: %+v %+v", a, i)
	}
	modified := strings.NewReplacer(`version "2.10.4"`, `version "1.9.0"`, `files/bin/2.10.4`, `files/bin/1.9.0`).Replace(string(formula))
	old, _, _, err := resolve.FromFormula([]byte(modified), "opencode-linux-x64-baseline.tar.gz")
	if err != nil {
		t.Fatalf("modified formula rejected by resolver: %v", err)
	}
	if err := checkOpencode(old); err == nil {
		t.Error("formula with non-V2 version accepted")
	}

	manifestURL := "https://storage.googleapis.com/antigravity-public/antigravity-cli/agy_cli_linux_x64.tar.gz"
	if err := hostPath(manifestURL, "https", "storage.googleapis.com", "/antigravity-public/antigravity-cli/"); err != nil {
		t.Errorf("valid manifest URL rejected: %v", err)
	}
	if err := hostPath(strings.Replace(manifestURL, "storage.googleapis.com", "evil.example", 1), "https", "storage.googleapis.com", "/antigravity-public/antigravity-cli/"); err == nil {
		t.Error("manifest with wrong host accepted")
	}
	if _, err := os.Stat(filepath.Join("testdata", "application", "antigravity_manifest.json")); err != nil {
		t.Fatalf("manifest fixture missing: %v", err)
	}
}

func TestResolvedBitwardenSelectionFixtures(t *testing.T) {
	raw := readFixture(t, "bitwarden_releases.json")
	var releases []json.RawMessage
	if err := json.Unmarshal(raw, &releases); err != nil {
		t.Fatalf("parse releases: %v", err)
	}
	var selected resolved
	var err error
	for i := range releases {
		var head struct {
			TagName string `json:"tag_name"`
		}
		if json.Unmarshal(releases[i], &head) != nil || !cliTag.MatchString(head.TagName) {
			continue
		}
		selected, err = resolveGitHubRaw(releases[i], "bw-bit-linux-2025.6.0.zip", nil)
		break
	}
	if err != nil {
		t.Fatalf("select bitwarden release: %v", err)
	}
	if selected.artifact.Version != "cli-v2025.6.0" {
		t.Errorf("selected tag = %q, want cli-v2025.6.0", selected.artifact.Version)
	}
	if _, err := resolveGitHubRaw([]byte(`{"tag_name":"browser-v1.0","assets":[]}`), "bw-bit-linux.zip", nil); err == nil {
		t.Error("releases array without CLI release accepted")
	}
}
