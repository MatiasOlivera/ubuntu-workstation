package gaps

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testDeps(t *testing.T, home string, commands map[string]string) Deps {
	t.Helper()
	return Deps{
		Run: func(_ context.Context, args ...string) (string, error) {
			return commands[strings.Join(args, " ")], nil
		},
		Getenv: func(key string) string {
			if key == "HOME" {
				return home
			}
			return ""
		},
		ReadDir: func(dir string) ([]string, error) {
			if !strings.HasPrefix(dir, home) {
				return nil, os.ErrNotExist
			}
			return readDirNames(dir)
		},
		ReadFile: func(path string) ([]byte, error) {
			if !strings.HasPrefix(path, home) {
				return nil, os.ErrNotExist
			}
			// #nosec G304 -- fixture paths are confined to the temporary HOME
			return os.ReadFile(path)
		},
		Stat: os.Stat,
	}
}

func TestFromParity(t *testing.T) {
	home := t.TempDir()
	mustMkdir(t, filepath.Join(home, "Applications"))
	mustMkdir(t, filepath.Join(home, ".local", "bin"))
	mustMkdir(t, filepath.Join(home, ".local", "share", "applications"))
	mustWrite(t, filepath.Join(home, "Applications", "My Tool.AppImage"), "x")
	mustWrite(t, filepath.Join(home, "Applications", "AnythingLLMDesktop.AppImage"), "x")
	mustWrite(t, filepath.Join(home, "Applications", "plain.AppImage"), "x")
	mustWrite(t, filepath.Join(home, ".local", "share", "applications", "spaced.desktop"),
		"[Desktop Entry]\nExec=\""+filepath.Join(home, "Applications")+"/My Tool.AppImage\" %U\n")
	mustWrite(t, filepath.Join(home, ".local", "share", "applications", "escaped.desktop"),
		"[Desktop Entry]\nExec=\""+home+"/My\\\"Apps/Weird Name.AppImage\"\n")
	mustWrite(t, filepath.Join(home, ".local", "share", "applications", "plain.desktop"),
		"[Desktop Entry]\nExec="+filepath.Join(home, "Applications")+"/plain.AppImage --flag\n")

	commands := map[string]string{
		"apt-mark showmanual":                          "curl\nan-unmanaged-pkg\n3cpio\n",
		"dpkg-query -W -f=${Version} an-unmanaged-pkg": "1.2\n",
		"snap list":         "Name Version Rev Tracking Notes\ngitkraken 12.4 1 latest/stable -\ngnome-42-2204 0+git 1 latest/stable -\nfirefox 161 1 latest/stable -\n",
		"snap list firefox": "Name Version Rev Tracking Notes\nfirefox 161 1 latest/stable -\n",
		"flatpak list --app --columns=application": "com.obsproject.Studio\norg.example.Untracked\n",
		"flatpak info org.example.Untracked":       "Version: 3.0\n",
	}
	var out bytes.Buffer
	if err := From(t.Context(), testDeps(t, home, commands), &out); err != nil {
		t.Fatalf("From(): unexpected error: %v", err)
	}
	want := `
apt
| candidate | version |
| an-unmanaged-pkg | 1.2 |

snap
| candidate | version |
| firefox | 161 |

flatpak
| candidate | version |
| org.example.Untracked | 3.0 |

AppImage
| candidate | version |
| My Tool.AppImage | My Tool.AppImage |
| plain.AppImage | plain.AppImage |
| Weird Name.AppImage | Weird Name.AppImage |
`
	if got := out.String(); got != want {
		t.Errorf("From() output:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestFromEmpty(t *testing.T) {
	var out bytes.Buffer
	if err := From(t.Context(), testDeps(t, t.TempDir(), nil), &out); err != nil {
		t.Fatalf("From(): unexpected error: %v", err)
	}
	want := "\napt\n| candidate | version |\nnone\n\nsnap\n| candidate | version |\nnone\n\nflatpak\n| candidate | version |\nnone\n\nAppImage\n| candidate | version |\nnone\n"
	if got := out.String(); got != want {
		t.Errorf("From() output:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestAppImageExecPath(t *testing.T) {
	cases := []struct {
		name string
		line string
		want string
	}{
		{
			name: "quoted path with spaces and arguments",
			line: `Exec="/home/me/My Tool.AppImage" %U`,
			want: "/home/me/My Tool.AppImage",
		},
		{
			name: "escaped quote in quoted path",
			line: `Exec="/home/me/My\"Apps/Weird Name.AppImage"`,
			want: `/home/me/My"Apps/Weird Name.AppImage`,
		},
		{
			name: "unquoted path with arguments",
			line: `Exec=/home/me/Applications/plain.AppImage --flag`,
			want: "/home/me/Applications/plain.AppImage",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := appimageExecPath(tc.line); got != tc.want {
				t.Errorf("appimageExecPath(%q): got %q, want %q", tc.line, got, tc.want)
			}
		})
	}
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("MkdirAll(%q): %v", dir, err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%q): %v", path, err)
	}
}
