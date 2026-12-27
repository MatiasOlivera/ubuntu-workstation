package capability

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domaintask "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

func testAppRegistry(t *testing.T, deps AppDeps) (Registry, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	home := t.TempDir()
	if deps.Getenv == nil {
		deps.Getenv = func(k string) string {
			if k == "HOME" {
				return home
			}
			return ""
		}
	}
	if deps.Stat == nil {
		deps.Stat = os.Stat
	}
	if deps.ReadFile == nil {
		deps.ReadFile = os.ReadFile
	}
	if deps.Arch == nil {
		deps.Arch = func() string { return "amd64" }
	}
	if deps.OS == nil {
		deps.OS = func() string { return "linux" }
	}
	r := New(repositoryRoot(t)).WithOutput(&out).WithErrorOutput(&out).WithAppDeps(deps)
	return r, &out
}

func TestGitCloneRetriesInFreshStagingDirectory(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "plugin")
	var attempts []string
	r, _ := testAppRegistry(t, AppDeps{
		Run: func(_ context.Context, cmd Exec) (string, error) {
			cloneDest := cmd.Args[len(cmd.Args)-1]
			attempts = append(attempts, cloneDest)
			if err := os.MkdirAll(cloneDest, 0o750); err != nil {
				return "", err
			}
			if len(attempts) == 1 {
				if err := os.WriteFile(filepath.Join(cloneDest, "partial"), []byte("incomplete"), 0o600); err != nil {
					return "", err
				}
				return "", errors.New("transient clone failure")
			}
			return "", os.WriteFile(filepath.Join(cloneDest, "complete"), []byte("ready"), 0o600)
		},
	})

	if err := r.gitClone(context.Background(), "https://example.com/plugin.git", dest, "--depth=1"); err != nil {
		t.Fatalf("gitClone() error = %v", err)
	}
	if len(attempts) != 2 {
		t.Fatalf("clone attempts = %d, want 2", len(attempts))
	}
	if attempts[0] == attempts[1] {
		t.Errorf("retry reused staging directory %q", attempts[0])
	}
	if _, err := os.Stat(filepath.Join(attempts[0], "partial")); !os.IsNotExist(err) {
		t.Errorf("partial checkout remains at %q: %v", attempts[0], err)
	}
	if got, err := os.ReadFile(filepath.Clean(filepath.Join(dest, "complete"))); err != nil || string(got) != "ready" {
		t.Errorf("completed checkout = %q, %v; want ready", got, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "partial")); !os.IsNotExist(err) {
		t.Errorf("partial checkout published at destination: %v", err)
	}
}

func TestAPTApplicationsInstallAndVersion(t *testing.T) {
	tests := []struct {
		name        string
		wantInstall string
		wantVersion string
	}{
		{name: "beekeeper-studio", wantInstall: "sudo apt install -y beekeeper-studio", wantVersion: "Version: 1.0"},
		{name: "chrome", wantInstall: "sudo apt install -y google-chrome-stable", wantVersion: "1.0"},
		{name: "curl", wantInstall: "sudo apt install -y curl", wantVersion: "1.0"},
		{name: "cursor-ide", wantInstall: "sudo apt install -y cursor", wantVersion: "Version: 1.0"},
		{name: "docker", wantInstall: "sudo apt install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin", wantVersion: "1.0"},
		{name: "docker-compose", wantInstall: "sudo apt install -y docker-compose-plugin", wantVersion: "1.0"},
		{name: "flatpak", wantInstall: "sudo apt install -y flatpak", wantVersion: "1.0"},
		{name: "fsearch", wantInstall: "sudo apt install -y fsearch", wantVersion: "Version: 1.0"},
		{name: "fuse", wantInstall: "sudo apt install -y libfuse2t64", wantVersion: "Version: 1.0"},
		{name: "git", wantInstall: "sudo apt install -y git", wantVersion: "1.0"},
		{name: "github-cli", wantInstall: "sudo apt install -y gh", wantVersion: "1.0"},
		{name: "gnome-browser-connector", wantInstall: "sudo apt install -y gnome-browser-connector", wantVersion: "Version: 1.0"},
		{name: "keyring", wantInstall: "sudo apt install -y libsecret-tools", wantVersion: "1.0"},
		{name: "make", wantInstall: "sudo apt install -y make", wantVersion: "1.0"},
		{name: "pip", wantInstall: "sudo apt install -y python3-pip", wantVersion: "1.0"},
		{name: "pipx", wantInstall: "sudo apt install -y pipx", wantVersion: "1.0"},
		{name: "pulseaudio-utils", wantInstall: "sudo apt install -y pulseaudio-utils", wantVersion: "1.0"},
		{name: "sbx", wantInstall: "sudo apt install -y docker-sbx", wantVersion: "1.0"},
		{name: "spotify", wantInstall: "sudo apt install -y spotify-client", wantVersion: "Version: 1.0"},
		{name: "synaptic", wantInstall: "sudo apt install -y synaptic", wantVersion: "Version: 1.0"},
		{name: "timeshift", wantInstall: "sudo apt install -y timeshift", wantVersion: "1.0"},
		{name: "vscode", wantInstall: "sudo apt install -y code", wantVersion: "1.0"},
		{name: "zoxide", wantInstall: "sudo apt install -y zoxide", wantVersion: "1.0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var cmds []string
			installed := false
			r, out := testAppRegistry(t, AppDeps{
				LookPath: func(string) (string, error) {
					if installed {
						return "/usr/bin/tool", nil
					}
					return "", errors.New("not found")
				},
				Run: func(_ context.Context, e Exec) (string, error) {
					line := strings.Join(e.Args, " ")
					cmds = append(cmds, line)
					if e.Args[0] == "dpkg-query" {
						if !installed {
							return "", errors.New("not installed")
						}
						return "1.0\n", nil
					}
					if e.Args[0] == "sudo" && len(e.Args) > 1 && e.Args[1] == "apt" {
						installed = true
						return "", nil
					}
					return "1.0\n", nil
				},
			})

			if err := r.InstallApp(t.Context(), tc.name); err != nil {
				t.Fatalf("install %s: %v", tc.name, err)
			}
			if !slices.Contains(cmds, tc.wantInstall) {
				t.Errorf("install %s: cmds=%v want %q", tc.name, cmds, tc.wantInstall)
			}
			ver, err := r.VersionApp(t.Context(), tc.name)
			if err != nil {
				t.Fatalf("version %s: %v", tc.name, err)
			}
			if ver != tc.wantVersion {
				t.Errorf("version %s: got=%q want=%q", tc.name, ver, tc.wantVersion)
			}
			if err := r.InstallApp(t.Context(), tc.name); err != nil {
				t.Fatalf("rerun %s: %v", tc.name, err)
			}
			if !strings.Contains(out.String(), "skip:") {
				t.Errorf("rerun %s: out=%q want skip", tc.name, out.String())
			}
		})
	}
}

func TestFlatpakApplicationsInstallAndSkip(t *testing.T) {
	for _, name := range []string{"discord", "obs", "obs-plugins", "obsidian", "postman"} {
		t.Run(name, func(t *testing.T) {
			installed := false
			r, out := testAppRegistry(t, AppDeps{
				Run: func(_ context.Context, e Exec) (string, error) {
					if e.Args[0] == "flatpak" && e.Args[1] == "info" {
						if !installed {
							return "", errors.New("not installed")
						}
						return "Version: 2.0\n", nil
					}
					if e.Args[0] == "flatpak" && e.Args[1] == "list" {
						if !installed {
							return "", nil
						}
						return "com.obsproject.Studio.Plugin.SceneSwitcher\n", nil
					}
					if e.Args[0] == "sudo" && e.Args[1] == "flatpak" {
						installed = true
						return "", nil
					}
					return "", nil
				},
			})
			if err := r.InstallApp(t.Context(), name); err != nil {
				t.Fatalf("install %s: %v", name, err)
			}
			ver, err := r.VersionApp(t.Context(), name)
			if err != nil || ver == "" {
				t.Fatalf("version %s: ver=%q err=%v", name, ver, err)
			}
			if err := r.InstallApp(t.Context(), name); err != nil {
				t.Fatalf("rerun %s: %v", name, err)
			}
			if !strings.Contains(out.String(), "skip:") {
				t.Errorf("rerun %s: out=%q want skip", name, out.String())
			}
		})
	}
}

func TestInstallerApplications(t *testing.T) {
	for _, name := range []string{
		"oh-my-zsh", "oh-my-zsh-plugins", "powerlevel10k",
		"cursor-cli", "fonts", "gitkraken", "homebrew", "node", "ollama",
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			installed := false
			r, _ := testAppRegistry(t, AppDeps{
				Getenv: func(k string) string {
					if k == "HOME" {
						return home
					}
					return ""
				},
				Fetch: func(_ context.Context, _ string) ([]byte, error) {
					return []byte("mock-bytes"), nil
				},
				LookPath: func(string) (string, error) {
					if installed {
						return "/usr/local/bin/tool", nil
					}
					return "", errors.New("not found")
				},
				Run: func(_ context.Context, e Exec) (string, error) {
					if e.Args[0] == "git" {
						return "", os.MkdirAll(e.Args[len(e.Args)-1], 0o750)
					}
					if e.Args[0] == "fc-list" {
						if !installed {
							return "", nil
						}
						return "FiraCode\nIosevka\nMeslo\n", nil
					}
					if e.Args[0] == "snap" {
						if !installed {
							return "", errors.New("not installed")
						}
						return "Name  Version\ngitkraken 10.0\n", nil
					}
					if e.Args[0] == "brew" && !installed {
						return "", errors.New("not installed")
					}
					installed = true
					if name == "oh-my-zsh" {
						_ = os.MkdirAll(filepath.Join(home, ".oh-my-zsh"), 0o750)
					}
					if name == "oh-my-zsh-plugins" {
						_ = os.MkdirAll(filepath.Join(home, ".oh-my-zsh", "custom", "plugins", "zsh-autosuggestions"), 0o750)
						_ = os.MkdirAll(filepath.Join(home, ".oh-my-zsh", "custom", "plugins", "zsh-syntax-highlighting"), 0o750)
					}
					if name == "powerlevel10k" {
						_ = os.MkdirAll(filepath.Join(home, ".oh-my-zsh", "custom", "themes", "powerlevel10k"), 0o750)
					}
					return "1.0.0\n", nil
				},
			})

			if err := r.InstallApp(t.Context(), name); err != nil {
				t.Fatalf("install %s: %v", name, err)
			}
			ver, err := r.VersionApp(t.Context(), name)
			if err != nil || ver == "" {
				t.Fatalf("version %s: ver=%q err=%v", name, ver, err)
			}
		})
	}
}

func TestVerifiedApplicationsRejectTamperedArtifact(t *testing.T) {
	t.Run("copilot", func(t *testing.T) {
		sums, err := os.ReadFile(filepath.Join("testdata", "application", "copilot_sha256sums.txt"))
		if err != nil {
			t.Fatal(err)
		}
		var installedCmd bool
		r, _ := testAppRegistry(t, AppDeps{
			LookPath: func(string) (string, error) { return "", errors.New("missing") },
			Fetch: func(_ context.Context, url string) ([]byte, error) {
				if strings.HasSuffix(url, "/releases/latest") {
					return []byte("https://github.com/github/copilot-cli/releases/tag/v1.0.0"), nil
				}
				if strings.HasSuffix(url, "SHA256SUMS.txt") {
					return sums, nil
				}
				return []byte("tampered-tarball"), nil
			},
			Run: func(_ context.Context, e Exec) (string, error) {
				if e.Args[0] == "install" || e.Args[0] == "sudo" {
					installedCmd = true
				}
				return "", nil
			},
		})
		if err := r.InstallApp(t.Context(), "copilot"); err == nil {
			t.Fatal("expected checksum failure for tampered copilot tarball")
		}
		if installedCmd {
			t.Fatal("tampered copilot tarball reached install")
		}
	})

	t.Run("orca", func(t *testing.T) {
		var installedCmd bool
		r, _ := testAppRegistry(t, AppDeps{
			Run: func(_ context.Context, e Exec) (string, error) {
				if e.Args[0] == "dpkg-query" {
					return "", errors.New("not installed")
				}
				if e.Args[0] == "sudo" {
					installedCmd = true
				}
				return "", nil
			},
			Fetch: func(_ context.Context, _ string) ([]byte, error) {
				return []byte("tampered-deb"), nil
			},
		})
		if err := r.InstallApp(t.Context(), "orca"); err == nil {
			t.Fatal("expected checksum failure for tampered orca deb")
		}
		if installedCmd {
			t.Fatal("tampered orca deb reached apt install")
		}
	})

	t.Run("handy", func(t *testing.T) {
		var installedCmd bool
		r, _ := testAppRegistry(t, AppDeps{
			Run: func(_ context.Context, e Exec) (string, error) {
				if e.Args[0] == "dpkg-query" {
					return "", errors.New("not installed")
				}
				if e.Args[0] == "minisign" {
					return "", errors.New("signature verification failed")
				}
				if e.Args[0] == "sudo" {
					installedCmd = true
				}
				return "", nil
			},
			Fetch: func(_ context.Context, url string) ([]byte, error) {
				if strings.HasSuffix(url, ".sig") {
					return []byte("dW50cnVzdGVk"), nil
				}
				return []byte("tampered-deb"), nil
			},
		})
		if err := r.InstallApp(t.Context(), "handy"); err == nil {
			t.Fatal("expected minisign failure for tampered handy deb")
		}
		if installedCmd {
			t.Fatal("tampered handy deb reached apt install")
		}
	})
}

func TestConfigApplicationsApplyAndGuard(t *testing.T) {
	metaBytes, err := os.ReadFile(filepath.Join("testdata", "application", "deja_vu_metadata.json"))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		setupHome func(string)
		lookPath  func(string) (string, error)
		run       func(context.Context, Exec) (string, error)
		wantGuard domaintask.GuardResult
		wantVer   string
	}{
		{
			name: "deja-vu",
			setupHome: func(home string) {
				dir := filepath.Join(home, ".local", "share", "gnome-shell", "extensions", "deja-window@mcast.gnomext.com")
				_ = os.MkdirAll(dir, 0o750)
				_ = os.WriteFile(filepath.Clean(filepath.Join(dir, "metadata.json")), metaBytes, 0o600) // #nosec G703 -- test temp dir
			},
			lookPath: func(string) (string, error) { return "/usr/bin/gsettings", nil },
			run: func(_ context.Context, e Exec) (string, error) {
				if e.Args[0] == "gsettings" && e.Args[1] == "get" {
					return "['deja-window@mcast.gnomext.com']\n", nil
				}
				return "", nil
			},
			wantGuard: domaintask.GuardPresent,
			wantVer:   "17",
		},
		{
			name:     "ghostty",
			lookPath: func(string) (string, error) { return "/usr/bin/ghostty", nil },
			run: func(_ context.Context, e Exec) (string, error) {
				if e.Args[0] == "ghostty" {
					return "Ghostty 1.1.0\n", nil
				}
				if e.Args[0] == "gsettings" && e.Args[1] == "get" {
					return "'ghostty'\n", nil
				}
				return "", nil
			},
			wantGuard: domaintask.GuardPresent,
			wantVer:   "Ghostty 1.1.0",
		},
		{
			name:     "handy",
			lookPath: func(string) (string, error) { return "/usr/bin/systemctl", nil },
			run: func(_ context.Context, e Exec) (string, error) {
				if e.Args[0] == "dpkg-query" {
					return "0.10.2\n", nil
				}
				if e.Args[0] == "id" {
					return "matias input\n", nil
				}
				if e.Args[0] == "systemctl" {
					return "enabled\n", nil
				}
				return "", nil
			},
			wantGuard: domaintask.GuardPresent,
			wantVer:   "Version: 0.10.2",
		},
		{
			name:     "zsh",
			lookPath: func(string) (string, error) { return "/usr/bin/zsh", nil },
			run: func(_ context.Context, e Exec) (string, error) {
				if e.Args[0] == "zsh" {
					return "zsh 5.9\n", nil
				}
				if e.Args[0] == "getent" {
					return "matias:x:1000:1000::/home/matias:/usr/bin/zsh\n", nil
				}
				return "", nil
			},
			wantGuard: domaintask.GuardPresent,
			wantVer:   "zsh 5.9",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			if tc.setupHome != nil {
				tc.setupHome(home)
			}
			r, _ := testAppRegistry(t, AppDeps{
				Getenv: func(k string) string {
					switch k {
					case "HOME":
						return home
					case "USER":
						return "matias"
					case "XDG_RUNTIME_DIR":
						return "/run/user/1000"
					default:
						return ""
					}
				},
				LookPath: tc.lookPath,
				Run:      tc.run,
			})

			ver, err := r.VersionApp(t.Context(), tc.name)
			if err != nil {
				t.Fatalf("version %s: %v", tc.name, err)
			}
			if ver != tc.wantVer {
				t.Errorf("version %s: got=%q want=%q", tc.name, ver, tc.wantVer)
			}
			if err := r.ApplyApp(t.Context(), tc.name); err != nil {
				t.Fatalf("apply %s: %v", tc.name, err)
			}
			guard, err := r.GuardApp(t.Context(), tc.name)
			if err != nil {
				t.Fatalf("guard %s: %v", tc.name, err)
			}
			if guard != tc.wantGuard {
				t.Errorf("guard %s: got=%q want=%q", tc.name, guard, tc.wantGuard)
			}
		})
	}
}

func TestUnknownAndUnsupportedApplicationErrors(t *testing.T) {
	r, _ := testAppRegistry(t, AppDeps{})
	if err := r.InstallApp(t.Context(), "no-such-app"); !errors.Is(err, ErrUnknownApplication) {
		t.Errorf("install unknown: got=%v want %v", err, ErrUnknownApplication)
	}
	if err := r.ApplyApp(t.Context(), "curl"); !errors.Is(err, ErrUnsupportedAppVerb) {
		t.Errorf("apply unsupported: got=%v want %v", err, ErrUnsupportedAppVerb)
	}
	if _, err := r.GuardApp(t.Context(), "curl"); !errors.Is(err, ErrUnsupportedAppVerb) {
		t.Errorf("guard unsupported: got=%v want %v", err, ErrUnsupportedAppVerb)
	}
	sum := sha256.Sum256([]byte("ok"))
	if got := hex.EncodeToString(sum[:]); len(got) != 64 {
		t.Fatalf("unexpected digest len: %s", fmt.Sprintf("%d", len(got)))
	}
}
