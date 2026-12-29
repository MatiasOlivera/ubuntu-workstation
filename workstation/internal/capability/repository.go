package capability

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
	domainrepo "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/repository"
)

// ErrUnknownRepository signals a repository name that has no implementation.
var ErrUnknownRepository = errors.New("unknown repository")

// RepositoryDeps carries the external operations used to register a repository.
// Tests replace them to assert the commands and bytes a registration produces.
type RepositoryDeps struct {
	Run   func(context.Context, string, ...string) (string, error)
	Fetch func(context.Context, string) ([]byte, error)
	Facts func(context.Context) (string, string, error)
}

const sourceDir = "/etc/apt/sources.list.d/"

type keyKind uint8

const (
	dearmorSudo keyKind = iota
	dearmorTee
	downloadKey
)

type repositorySpec struct {
	name       string
	source     string
	trust      string
	keyURL     string
	keyPath    string
	kind       keyKind
	gpgOutput  string
	keyMode    string
	sourceFile string
	sourceBody string
	prune      []string
}

var repositoryCatalog = []repositorySpec{
	{
		name:       "chrome",
		source:     "https://dl.google.com/linux/chrome-stable/deb/",
		trust:      "https://dl.google.com/linux/linux_signing_key.pub",
		keyURL:     "https://dl.google.com/linux/linux_signing_key.pub",
		keyPath:    "/usr/share/keyrings/google-chrome.gpg",
		kind:       dearmorSudo,
		gpgOutput:  "-o",
		sourceFile: "google-chrome.sources",
		sourceBody: "Types: deb\nURIs: https://dl.google.com/linux/chrome-stable/deb/\n" +
			"Suites: stable\nComponents: main\nArchitectures: amd64\n" +
			"Signed-By: /usr/share/keyrings/google-chrome.gpg\n",
	},
	{
		name:       "cursor",
		source:     "https://downloads.cursor.com/aptrepo",
		trust:      "https://downloads.cursor.com/keys/anysphere.asc",
		keyURL:     "https://downloads.cursor.com/keys/anysphere.asc",
		keyPath:    "/usr/share/keyrings/anysphere.gpg",
		kind:       dearmorTee,
		sourceFile: "cursor.sources",
		sourceBody: "Types: deb\nURIs: https://downloads.cursor.com/aptrepo\n" +
			"Suites: stable\nComponents: main\nArchitectures: amd64,arm64\n" +
			"Signed-By: /usr/share/keyrings/anysphere.gpg\n",
		prune: []string{"/etc/apt/keyrings/cursor.gpg"},
	},
	{
		name:       "docker",
		source:     "https://download.docker.com/linux/ubuntu",
		trust:      "https://download.docker.com/linux/ubuntu/gpg",
		keyURL:     "https://download.docker.com/linux/ubuntu/gpg",
		keyPath:    "/etc/apt/keyrings/docker.asc",
		kind:       downloadKey,
		keyMode:    "a+r",
		sourceFile: "docker.sources",
		sourceBody: "Types: deb\nURIs: https://download.docker.com/linux/ubuntu\n" +
			"Suites: {codename}\nComponents: stable\nArchitectures: {arch}\n" +
			"Signed-By: /etc/apt/keyrings/docker.asc\n",
	},
	{
		name:       "fsearch",
		source:     "https://ppa.launchpadcontent.net/christian-boxdoerfer/fsearch-stable/ubuntu",
		trust:      "https://keyserver.ubuntu.com/pks/lookup?op=get&search=0x75555AFF5215AD9DBFD8CDB952B2FFB2DC496F40",
		keyURL:     "https://keyserver.ubuntu.com/pks/lookup?op=get&search=0x75555AFF5215AD9DBFD8CDB952B2FFB2DC496F40",
		keyPath:    "/usr/share/keyrings/fsearch.gpg",
		kind:       dearmorSudo,
		gpgOutput:  "-o",
		sourceFile: "fsearch.sources",
		sourceBody: "Types: deb\nURIs: https://ppa.launchpadcontent.net/christian-boxdoerfer/fsearch-stable/ubuntu\n" +
			"Suites: {codename}\nComponents: main\n" +
			"Signed-By: /usr/share/keyrings/fsearch.gpg\n",
	},
	{
		name:       "github-cli",
		source:     "https://cli.github.com/packages",
		trust:      "https://cli.github.com/packages/githubcli-archive-keyring.gpg",
		keyURL:     "https://cli.github.com/packages/githubcli-archive-keyring.gpg",
		keyPath:    "/etc/apt/keyrings/githubcli-archive-keyring.gpg",
		kind:       downloadKey,
		keyMode:    "go+r",
		sourceFile: "github-cli.sources",
		sourceBody: "Types: deb\nURIs: https://cli.github.com/packages\n" +
			"Suites: stable\nComponents: main\nArchitectures: {arch}\n" +
			"Signed-By: /etc/apt/keyrings/githubcli-archive-keyring.gpg\n",
	},
	{
		name:       "spotify",
		source:     "https://repository.spotify.com",
		trust:      "https://download.spotify.com/debian/pubkey_5384CE82BA52C83A.asc",
		keyURL:     "https://download.spotify.com/debian/pubkey_5384CE82BA52C83A.asc",
		keyPath:    "/etc/apt/trusted.gpg.d/spotify.gpg",
		kind:       dearmorSudo,
		gpgOutput:  "-o",
		sourceFile: "spotify.list",
		sourceBody: "deb https://repository.spotify.com stable non-free\n",
	},
	{
		name:       "vscode",
		source:     "https://packages.microsoft.com/repos/code",
		trust:      "https://packages.microsoft.com/keys/microsoft.asc",
		keyURL:     "https://packages.microsoft.com/keys/microsoft.asc",
		keyPath:    "/usr/share/keyrings/microsoft.gpg",
		kind:       dearmorSudo,
		gpgOutput:  "-o",
		sourceFile: "vscode.sources",
		sourceBody: "Types: deb\nURIs: https://packages.microsoft.com/repos/code\n" +
			"Suites: stable\nComponents: main\nArchitectures: amd64,arm64,armhf\n" +
			"Signed-By: /usr/share/keyrings/microsoft.gpg\n",
	},
	{
		name:       "beekeeper-studio",
		source:     "https://deb.beekeeperstudio.io",
		trust:      "https://deb.beekeeperstudio.io/beekeeper.key",
		keyURL:     "https://deb.beekeeperstudio.io/beekeeper.key",
		keyPath:    "/usr/share/keyrings/beekeeper.gpg",
		kind:       dearmorSudo,
		gpgOutput:  "--output",
		keyMode:    "go+r",
		sourceFile: "beekeeper-studio-app.list",
		sourceBody: "deb [signed-by=/usr/share/keyrings/beekeeper.gpg] " +
			"https://deb.beekeeperstudio.io stable main\n",
	},
	{
		name:       "flathub",
		source:     "https://dl.flathub.org/repo/flathub.flatpakrepo",
		trust:      "https://dl.flathub.org/repo/flathub.flatpakrepo",
		keyURL:     "https://dl.flathub.org/repo/flathub.flatpakrepo",
		sourceFile: "flathub",
	},
}

var repositoryByName = func() map[string]repositorySpec {
	byName := make(map[string]repositorySpec, len(repositoryCatalog))
	for _, spec := range repositoryCatalog {
		byName[spec.name] = spec
	}
	return byName
}()

// Register makes the named package source available for installs.
func (r Registry) Register(ctx context.Context, name string) error {
	spec, ok := repositoryByName[name]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownRepository, name)
	}
	model := domainrepo.Repository{Name: spec.name, Source: spec.source, TrustMaterial: spec.trust}
	model = model.WithRunner(func(ctx context.Context, _ string) error {
		return spec.register(ctx, r.repoDeps, r.out)
	})
	if err := model.Register(ctx); err != nil {
		return fmt.Errorf("register %s: %w", name, err)
	}
	return nil
}

func (s repositorySpec) register(ctx context.Context, deps RepositoryDeps, out io.Writer) error {
	if s.name == "flathub" {
		return registerFlathub(ctx, deps, out)
	}
	if err := s.installKey(ctx, deps); err != nil {
		return err
	}
	body, err := s.sourceBytes(ctx, deps)
	if err != nil {
		return err
	}
	return s.writeSource(ctx, deps, body)
}

func (s repositorySpec) sourceBytes(ctx context.Context, deps RepositoryDeps) (string, error) {
	codename, arch := "", ""
	if strings.Contains(s.sourceBody, "{codename}") || strings.Contains(s.sourceBody, "{arch}") {
		var err error
		codename, arch, err = deps.Facts(ctx)
		if err != nil {
			return "", fmt.Errorf("read environment facts: %w", err)
		}
	}
	return strings.NewReplacer("{codename}", codename, "{arch}", arch).Replace(s.sourceBody), nil
}

func (s repositorySpec) writeSource(ctx context.Context, deps RepositoryDeps, body string) error {
	path := sourceDir + s.sourceFile
	if _, err := deps.Run(ctx, body, "sudo", "tee", path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	for _, stale := range s.stalePaths() {
		if _, err := deps.Run(ctx, "", "sudo", "rm", "-f", stale); err != nil {
			return fmt.Errorf("prune %s: %w", stale, err)
		}
	}
	return nil
}

func (s repositorySpec) stalePaths() []string {
	sibling := strings.TrimSuffix(s.sourceFile, ".sources") + ".list"
	if strings.HasSuffix(s.sourceFile, ".list") {
		sibling = strings.TrimSuffix(s.sourceFile, ".list") + ".sources"
	}
	return append([]string{sourceDir + sibling}, s.prune...)
}

func (s repositorySpec) installKey(ctx context.Context, deps RepositoryDeps) error {
	switch s.kind {
	case dearmorSudo:
		return s.installKeyWithMode(ctx, deps, s.dearmorWithSudo)
	case dearmorTee:
		return s.installKeyWithMode(ctx, deps, s.dearmorWithTee)
	case downloadKey:
		return s.installKeyWithMode(ctx, deps, s.downloadKeyFile)
	}
	return nil
}

func (s repositorySpec) installKeyWithMode(ctx context.Context, deps RepositoryDeps,
	install func(context.Context, RepositoryDeps) error) error {
	if err := install(ctx, deps); err != nil {
		return err
	}
	if s.keyMode == "" {
		return nil
	}
	if _, err := deps.Run(ctx, "", "sudo", "chmod", s.keyMode, s.keyPath); err != nil {
		return fmt.Errorf("chmod %s: %w", s.keyPath, err)
	}
	return nil
}

func (s repositorySpec) dearmorWithSudo(ctx context.Context, deps RepositoryDeps) error {
	key, err := deps.Fetch(ctx, s.keyURL)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", s.keyURL, err)
	}
	if _, err := deps.Run(ctx, string(key), "sudo", "gpg", "--dearmor", "--yes", s.gpgOutput, s.keyPath); err != nil {
		return fmt.Errorf("install key %s: %w", s.keyPath, err)
	}
	return nil
}

func (s repositorySpec) dearmorWithTee(ctx context.Context, deps RepositoryDeps) error {
	key, err := deps.Fetch(ctx, s.keyURL)
	if err != nil {
		return fmt.Errorf("fetch %s: %w", s.keyURL, err)
	}
	dearmored, err := deps.Run(ctx, string(key), "gpg", "--dearmor")
	if err != nil {
		return fmt.Errorf("dearmor key %s: %w", s.keyURL, err)
	}
	if _, err := deps.Run(ctx, dearmored, "sudo", "tee", s.keyPath); err != nil {
		return fmt.Errorf("install key %s: %w", s.keyPath, err)
	}
	return nil
}

func (s repositorySpec) downloadKeyFile(ctx context.Context, deps RepositoryDeps) error {
	dir := s.keyPath[:strings.LastIndex(s.keyPath, "/")]
	if _, err := deps.Run(ctx, "", "sudo", "install", "-m", "0755", "-d", dir); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	if _, err := deps.Run(ctx, "", "sudo", "curl", "-fsSL", s.keyURL, "-o", s.keyPath); err != nil {
		return fmt.Errorf("download key %s: %w", s.keyURL, err)
	}
	return nil
}

func registerFlathub(ctx context.Context, deps RepositoryDeps, out io.Writer) error {
	const remote = "https://dl.flathub.org/repo/flathub.flatpakrepo"
	if _, err := deps.Run(ctx, "", "sudo", "flatpak", "remote-add", "--if-not-exists", "flathub", remote); err != nil {
		return writeFlathubState(out, 0, "skip: flathub unreachable (remote-add failed)\n")
	}
	refs, err := deps.Run(ctx, "", "flatpak", "remote-ls", "flathub")
	if err != nil || strings.TrimSpace(refs) == "" {
		return writeFlathubState(out, 0, "skip: flathub unreachable (no remote refs)\n")
	}
	return writeFlathubState(out, 1, "")
}

func writeFlathubState(out io.Writer, available int, message string) error {
	if message != "" {
		if _, err := io.WriteString(out, message); err != nil {
			return fmt.Errorf("write status: %w", err)
		}
	}
	path := os.Getenv("UW_FLATHUB_STATE_FILE")
	if path == "" {
		return nil
	}
	// #nosec G703 -- the state file path is supplied by the install phase
	if err := os.WriteFile(path, []byte(strconv.Itoa(available)), 0o600); err != nil {
		return fmt.Errorf("write flathub state: %w", err)
	}
	return nil
}

func repositoryRun(ctx context.Context, stdin string, args ...string) (string, error) {
	var out []byte
	err := observability.ObserveCommand(ctx, args, func() error {
		// #nosec G204 -- command arguments come from the repository catalog
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Stdin = strings.NewReader(stdin)
		var runErr error
		out, runErr = cmd.Output()
		return runErr
	})
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return string(out), fmt.Errorf("%s: %w: %s", args[0], err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return string(out), fmt.Errorf("%s: %w", args[0], err)
	}
	return string(out), nil
}

func repositoryFetch(ctx context.Context, rawURL string) ([]byte, error) {
	return observability.ObserveFetch(ctx, "http", rawURL, func() ([]byte, error) {
		return repositoryFetchOnce(ctx, rawURL)
	})
}

func repositoryFetchOnce(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", rawURL, err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: status %d", rawURL, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", rawURL, err)
	}
	return data, nil
}

func repositoryFacts(ctx context.Context, run func(context.Context, string, ...string) (string, error)) (string, string, error) {
	// #nosec G304 -- the OS release file is a fixed system path
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "", "", fmt.Errorf("read os-release: %w", err)
	}
	release := string(data)
	codename := osReleaseValue(release, "UBUNTU_CODENAME")
	if codename == "" {
		codename = osReleaseValue(release, "VERSION_CODENAME")
	}
	arch, err := run(ctx, "", "dpkg", "--print-architecture")
	if err != nil {
		return "", "", fmt.Errorf("print architecture: %w", err)
	}
	return codename, strings.TrimSpace(arch), nil
}

func osReleaseValue(release, key string) string {
	for _, line := range strings.Split(release, "\n") {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			return strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	return ""
}
