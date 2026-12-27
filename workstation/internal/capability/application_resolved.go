package capability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/artifact"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/checksums"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/integrity"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/resolve"
	domaintask "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

// ErrResolvedMetadata signals release metadata that fails an application's
// stricter published-name, tag or URL contract.
var ErrResolvedMetadata = errors.New("invalid resolved metadata")

var (
	semverTag    = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?$`)
	plainVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?$`)
	cliTag       = regexp.MustCompile(`^cli-v[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?$`)
)

func init() {
	registerApplications(
		applicationSpec{name: "antigravity-cli", version: antigravityCLIVersion, install: installAntigravityCLI},
		applicationSpec{name: "anythingllm", version: anythingLLMVersion, install: installAnythingLLM},
		applicationSpec{name: "bitwarden-cli", version: bitwardenCLIVersion, install: installBitwardenCLI},
		applicationSpec{name: "bun", version: bunVersion, install: installBun},
		applicationSpec{name: "chezmoi", version: chezmoiVersion, install: installChezmoi},
		applicationSpec{name: "fnm", version: fnmVersion, install: installFnm, apply: applyFnm, guard: guardFnm},
		applicationSpec{name: "opencode", version: opencodeVersion, install: installOpencode},
		applicationSpec{name: "pnpm", version: pnpmVersion, install: installPnpm},
		applicationSpec{name: "uv", version: uvVersion, install: installUV},
	)
}

// resolved carries the domain models produced by the resolver for one asset.
type resolved struct {
	artifact  artifact.Artifact
	integrity integrity.Integrity
	checksums checksums.File
}

// resolvedURL checks that a resolved asset still matches the publisher's
// published download location, which is stricter than the generic resolver.
func resolvedURL(a artifact.Artifact, want string) error {
	if a.DownloadURL != want {
		return fmt.Errorf("%w: download URL %q, want %q", ErrResolvedMetadata, a.DownloadURL, want)
	}
	return nil
}

// releasePrefix builds the canonical GitHub release download prefix.
func releasePrefix(owner, repo, tag string) string {
	return fmt.Sprintf("https://github.com/%s/%s/releases/download/%s/", owner, repo, tag)
}

// hostPath checks the scheme, host and path of a resolved URL.
func hostPath(raw, scheme, host, prefix string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != scheme || u.Host != host || !strings.HasPrefix(u.Path, prefix) {
		return fmt.Errorf("%w: unexpected URL %q", ErrResolvedMetadata, raw)
	}
	return nil
}

func githubArch(r Registry) (string, error) {
	switch r.appDeps.Arch() {
	case "amd64", "x86_64":
		return "amd64", nil
	case "arm64", "aarch64":
		return "arm64", nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedArch, r.appDeps.Arch())
	}
}

// ErrUnsupportedArch signals a host architecture a capability does not publish for.
var ErrUnsupportedArch = errors.New("unsupported architecture")

// resolveGitHub fetches one release description and resolves one asset from it.
func (r Registry) resolveGitHub(ctx context.Context, metadataURL, asset string, check func(artifact.Artifact) error) (resolved, error) {
	raw, err := r.appDeps.Fetch(ctx, metadataURL)
	if err != nil {
		return resolved{}, fmt.Errorf("fetch release metadata: %w", err)
	}
	return resolveGitHubRaw(raw, asset, check)
}

// resolveGitHubRaw resolves one asset from bytes already fetched, so callers
// that select an object from a releases array reuse the same resolver.
func resolveGitHubRaw(raw []byte, asset string, check func(artifact.Artifact) error) (resolved, error) {
	a, i, cf, err := resolve.FromGitHubRelease(raw, asset)
	if err != nil {
		return resolved{}, fmt.Errorf("resolve %s: %w", asset, err)
	}
	if check != nil {
		if err := check(a); err != nil {
			return resolved{}, err
		}
	}
	return resolved{artifact: a, integrity: i, checksums: cf}, nil
}

// resolveFormula fetches one Homebrew formula and resolves one asset from it.
func (r Registry) resolveFormula(ctx context.Context, formulaURL, asset string, check func(artifact.Artifact) error) (resolved, error) {
	raw, err := r.appDeps.Fetch(ctx, formulaURL)
	if err != nil {
		return resolved{}, fmt.Errorf("fetch formula: %w", err)
	}
	a, i, cf, err := resolve.FromFormula(raw, asset)
	if err != nil {
		return resolved{}, fmt.Errorf("resolve %s: %w", asset, err)
	}
	if check != nil {
		if err := check(a); err != nil {
			return resolved{}, err
		}
	}
	return resolved{artifact: a, integrity: i, checksums: cf}, nil
}

// fetchVerified downloads the artifact and any companion checksums material,
// then verifies the bytes against the published digest before returning them.
func (r Registry) fetchVerified(ctx context.Context, s resolved) ([]byte, error) {
	data, err := r.appDeps.Fetch(ctx, s.artifact.DownloadURL)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", s.artifact.FileName, err)
	}
	i := s.integrity
	if i.MaterialSource == "checksums" {
		material, err := r.appDeps.Fetch(ctx, s.checksums.DownloadURL)
		if err != nil {
			return nil, fmt.Errorf("download checksums: %w", err)
		}
		digest, err := s.checksums.ResolveDigest(material, i.AssetName)
		if err != nil {
			return nil, fmt.Errorf("resolve checksum: %w", err)
		}
		i.Digest = digest
	}
	if err := i.Verify(data); err != nil {
		return nil, fmt.Errorf("verify %s: %w", s.artifact.FileName, err)
	}
	return data, nil
}

// writeArchive stages verified bytes in a temporary directory under dir.
func writeArchive(dir, name string, data []byte) (string, error) {
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("stage %s: %w", name, err)
	}
	return path, nil
}

// extractTar extracts all or the named members of a verified tarball.
func (r Registry) extractTar(ctx context.Context, archive, dir string, members ...string) error {
	args := []string{"tar", "-xzf", archive, "-C", dir}
	args = append(args, members...)
	return r.runAppStream(ctx, args...)
}

// extractZipMember writes one member of a verified zip into dir as name.
func (r Registry) extractZipMember(ctx context.Context, archive, member, dir, name string) error {
	dest := filepath.Join(dir, name)
	// #nosec G302,G304 -- staged binaries must be executable after extraction
	file, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}
	_, runErr := r.appDeps.Run(ctx, Exec{Args: []string{"unzip", "-p", archive, member}, Out: file, Err: r.appErrOut()})
	closeErr := file.Close()
	if err := errors.Join(runErr, closeErr); err != nil {
		return fmt.Errorf("extract %s: %w", member, err)
	}
	return nil
}

// publishBinary installs a staged executable into dest using sudo when asked.
func (r Registry) publishBinary(ctx context.Context, src, dest string, sudo bool) error {
	// #nosec G301 -- install destinations are user or system bin directories
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(dest), err)
	}
	args := []string{"install", "-m", "0755", src, dest}
	if sudo {
		args = append([]string{"sudo"}, args...)
	}
	return r.runAppStream(ctx, args...)
}

// symlinkBinary creates the /usr/local/bin alias used by rc-file-only dirs.
func (r Registry) symlinkBinary(ctx context.Context, target, link string) error {
	return r.runAppStream(ctx, "sudo", "ln", "-sf", target, link)
}

// stagedVersion runs a staged binary's version command and returns its first line.
func (r Registry) stagedVersion(ctx context.Context, path string) (string, error) {
	out, err := r.runApp(ctx, path, "--version")
	if err != nil {
		return "", fmt.Errorf("staged binary failed to run: %w", err)
	}
	v := firstLine(out)
	if v == "" {
		return "", fmt.Errorf("staged binary returned no version")
	}
	return v, nil
}

// pathBinary resolves a per-user install explicitly: exec resolves a command
// name against the parent PATH, not the Env passed to the child process.
func (r Registry) pathBinary(dir, bin string) string {
	path := filepath.Join(dir, bin)
	if r.appDeps.Stat != nil {
		if _, err := r.appDeps.Stat(path); err == nil {
			return path
		}
	}
	return bin
}

// pathVersion runs a binary found only on a prepended PATH.
func (r Registry) pathVersion(ctx context.Context, dir, bin string, args ...string) (string, error) {
	cmdArgs := append([]string{r.pathBinary(dir, bin)}, args...)
	out, err := r.appDeps.Run(ctx, Exec{Env: []string{"PATH=" + dir + ":" + r.pathEnv()}, Args: cmdArgs})
	if err != nil {
		return "", err
	}
	return firstLine(out), nil
}

func (r Registry) pathEnv() string {
	if r.appDeps.Getenv == nil {
		return "/usr/bin:/bin"
	}
	if p := r.appDeps.Getenv("PATH"); p != "" {
		return p
	}
	return "/usr/bin:/bin"
}

func (r Registry) localBin() string {
	return filepath.Join(r.homeDir(), ".local", "bin")
}

// antigravity-cli

func antigravityCLIVersion(ctx context.Context, r Registry) (string, error) {
	return commandVersion(ctx, r, "agy", "--version")
}

func antigravityAsset(arch string) (string, error) {
	switch arch {
	case "amd64":
		return "agy_cli_linux_x64.tar.gz", nil
	case "arm64":
		return "agy_cli_linux_arm64.tar.gz", nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedArch, arch)
	}
}

func installAntigravityCLI(ctx context.Context, r Registry) error {
	if ver, err := antigravityCLIVersion(ctx, r); err == nil {
		return r.writeAppSkip("antigravity", ver)
	}
	arch, err := githubArch(r)
	if err != nil {
		return fmt.Errorf("antigravity-cli: %w", err)
	}
	s, err := r.resolveAntigravity(ctx, arch)
	if err != nil {
		return fmt.Errorf("antigravity-cli: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("antigravity-cli: %w", err)
	}
	return r.installAntigravityBinary(ctx, data, s)
}

//nolint:revive // the two manifest sources and their validation belong in one resolution
func (r Registry) resolveAntigravity(ctx context.Context, arch string) (resolved, error) {
	manifestURL := "https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests/linux_" + arch + ".json"
	raw, err := r.appDeps.Fetch(ctx, manifestURL)
	if err != nil {
		return resolved{}, fmt.Errorf("download publisher manifest: %w", err)
	}
	var manifest struct {
		Version string `json:"version"`
		URL     string `json:"url"`
		SHA512  string `json:"sha512"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return resolved{}, fmt.Errorf("parse publisher manifest: %w", err)
	}
	if !plainVersion.MatchString(manifest.Version) {
		return resolved{}, fmt.Errorf("%w: manifest version", ErrResolvedMetadata)
	}
	if err := hostPath(manifest.URL, "https", "storage.googleapis.com", "/antigravity-public/antigravity-cli/"); err != nil {
		return resolved{}, err
	}
	asset := filepath.Base(manifest.URL)
	if !strings.HasSuffix(asset, ".tar.gz") {
		return resolved{}, fmt.Errorf("%w: publisher artifact %s", ErrResolvedMetadata, asset)
	}
	if manifest.SHA512 != "" && len(manifest.SHA512) != 128 {
		return resolved{}, fmt.Errorf("%w: manifest SHA-512", ErrResolvedMetadata)
	}
	a := artifact.Artifact{FileName: asset, Version: manifest.Version, DownloadURL: manifest.URL, Format: "tar.gz"}
	i := integrity.Integrity{Algorithm: "sha512", Digest: strings.ToLower(manifest.SHA512), MaterialSource: "publisher", AssetName: asset}
	if manifest.SHA512 == "" {
		fallback, err := antigravityAsset(arch)
		if err != nil {
			return resolved{}, err
		}
		releaseURL := "https://api.github.com/repos/google-antigravity/antigravity-cli/releases/tags/" + manifest.Version
		s, err := r.resolveGitHub(ctx, releaseURL, fallback, func(got artifact.Artifact) error {
			if got.Version != manifest.Version && got.Version != "v"+manifest.Version {
				return fmt.Errorf("%w: release tag %s", ErrResolvedMetadata, got.Version)
			}
			return resolvedURL(got, releasePrefix("google-antigravity", "antigravity-cli", got.Version)+fallback)
		})
		if err != nil {
			return resolved{}, err
		}
		s.artifact.FileName = asset
		return s, nil
	}
	return resolved{artifact: a, integrity: i}, nil
}

func (r Registry) installAntigravityBinary(ctx context.Context, data []byte, s resolved) error {
	work, err := os.MkdirTemp("", "uw-antigravity-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	archive, err := writeArchive(work, s.artifact.FileName, data)
	if err != nil {
		return err
	}
	if err := r.extractTar(ctx, archive, work, "antigravity"); err != nil {
		return fmt.Errorf("extract %s: %w", s.artifact.FileName, err)
	}
	bin := filepath.Join(work, "antigravity")
	ver, err := r.stagedVersion(ctx, bin)
	if err != nil {
		return err
	}
	binDir := r.localBin()
	if err := r.publishBinary(ctx, bin, filepath.Join(binDir, "agy"), false); err != nil {
		return fmt.Errorf("install agy: %w", err)
	}
	if err := r.symlinkBinary(ctx, filepath.Join(binDir, "agy"), "/usr/local/bin/agy"); err != nil {
		return err
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: antigravity-cli %s to %s/agy\n", ver, binDir)
	return err
}

// anythingllm

func anythingLLMVersion(_ context.Context, r Registry) (string, error) {
	dir := anythingLLMDir(r)
	appImage := filepath.Join(dir, anythingLLMApp(r))
	state := anythingLLMStateFile(r)
	if _, err := r.appDeps.Stat(appImage); err != nil {
		return "", err
	}
	raw, err := r.appDeps.ReadFile(state)
	if err != nil {
		return "", err
	}
	v := firstLine(string(raw))
	if v == "" {
		return "", fmt.Errorf("anythingllm version not found")
	}
	return v, nil
}

func anythingLLMDir(r Registry) string {
	if d := r.appDeps.Getenv("ANYTHING_LLM_INSTALL_DIR"); d != "" {
		return d
	}
	return filepath.Join(r.homeDir(), "Applications")
}

const (
	anythingLLMAppAMD64 = "AnythingLLMDesktop.AppImage"
	anythingLLMAppARM64 = "AnythingLLMDesktop-Arm64.AppImage"
)

func anythingLLMApp(r Registry) string {
	if r.appDeps.Arch() == "arm64" || r.appDeps.Arch() == "aarch64" {
		return anythingLLMAppARM64
	}
	return anythingLLMAppAMD64
}

func anythingLLMStateFile(r Registry) string {
	base := r.appDeps.Getenv("XDG_STATE_HOME")
	if base == "" {
		base = filepath.Join(r.homeDir(), ".local", "state")
	}
	return filepath.Join(base, "anythingllm-desktop", "version")
}

func installAnythingLLM(ctx context.Context, r Registry) error {
	if ver, err := anythingLLMVersion(ctx, r); err == nil {
		return r.writeAppSkip("anythingllm", ver)
	}
	if r.appDeps.Arch() != "amd64" && r.appDeps.Arch() != "x86_64" &&
		r.appDeps.Arch() != "arm64" && r.appDeps.Arch() != "aarch64" {
		return fmt.Errorf("anythingllm: %w: %s", ErrUnsupportedArch, r.appDeps.Arch())
	}
	asset := anythingLLMApp(r)
	const owner, repo = "Mintplex-Labs", "anything-llm"
	s, err := r.resolveGitHub(ctx, "https://api.github.com/repos/"+owner+"/"+repo+"/releases/latest", asset,
		func(a artifact.Artifact) error {
			return resolvedURL(a, releasePrefix(owner, repo, a.Version)+asset)
		})
	if err != nil {
		return fmt.Errorf("anythingllm: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("anythingllm: %w", err)
	}
	if err := r.installAnythingLLMAppImage(ctx, data, s, asset); err != nil {
		return err
	}
	r.applyAnythingLLMExtras(ctx)
	return nil
}

func (r Registry) installAnythingLLMAppImage(ctx context.Context, data []byte, s resolved, asset string) error {
	dir := anythingLLMDir(r)
	// #nosec G301 -- the AppImage install dir is a user Applications folder
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("anythingllm: create %s: %w", dir, err)
	}
	part := filepath.Join(dir, anythingLLMApp(r)+".part")
	// #nosec G306 -- the staged AppImage must be executable
	if err := os.WriteFile(part, data, 0o755); err != nil {
		return fmt.Errorf("anythingllm: stage %s: %w", asset, err)
	}
	if err := r.runAppStream(ctx, "chmod", "+x", part); err != nil {
		return fmt.Errorf("anythingllm: prepare %s: %w", asset, err)
	}
	target := filepath.Join(dir, anythingLLMApp(r))
	if err := os.Rename(part, target); err != nil {
		return fmt.Errorf("anythingllm: publish %s: %w", asset, err)
	}
	state := anythingLLMStateFile(r)
	// #nosec G301 -- the state directory is under the user's XDG state home
	if err := os.MkdirAll(filepath.Dir(state), 0o755); err != nil {
		return err
	}
	version := strings.TrimPrefix(s.artifact.Version, "v")
	// #nosec G306 -- the version marker is a readable user-state file
	return os.WriteFile(state, []byte(version+"\n"), 0o644)
}

func (r Registry) applyAnythingLLMExtras(ctx context.Context) {
	r.applyAnythingLLMAppArmor(ctx)
	r.writeAnythingLLMDesktopEntry()
}

//nolint:revive // the best-effort profile steps are intentionally sequential
func (r Registry) applyAnythingLLMAppArmor(ctx context.Context) {
	const profile = "/etc/apparmor.d/anythingllmdesktop"
	if r.appDeps.Stat == nil {
		return
	}
	if _, err := r.appDeps.Stat("/sys/kernel/security/apparmor/profiles"); err != nil {
		_, _ = fmt.Fprintf(r.appOut(), "skip: apparmor not detected (create %s if the AppImage fails on SUID)\n", profile)
		return
	}
	if _, err := r.appDeps.Stat(profile); err == nil {
		return
	}
	if !r.hasCommand("apparmor_parser") {
		_, _ = fmt.Fprintf(r.appOut(), "warn: apparmor_parser missing; create %s before first run\n", profile)
		return
	}
	major := 0
	if out, err := r.runApp(ctx, "apparmor_parser", "--version"); err == nil {
		for _, field := range strings.Fields(out) {
			if n, convErr := strconv.Atoi(field); convErr == nil {
				major = n
				break
			}
		}
	}
	body := anythingLLMAppArmorClassic
	if major >= 4 {
		body = anythingLLMAppArmorV4
	}
	tmp, err := os.CreateTemp("", "uw-anythingllm-profile-*")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.WriteString(body); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return
	}
	if err := r.runAppStream(ctx, "sudo", "install", "-m", "0644", name, profile); err != nil {
		_ = os.Remove(name)
		return
	}
	_ = os.Remove(name)
	if err := r.runAppStream(ctx, "sudo", "apparmor_parser", "-r", profile); err != nil {
		_, _ = fmt.Fprintf(r.appOut(), "warn: profile written but not loaded: sudo apparmor_parser -r %s\n", profile)
	}
}

const (
	anythingLLMAppArmorV4 = `# AnythingLLMDesktop AppArmor profile (4.x syntax)
abi <abi/4.0>,
include <tunables/global>

profile anythingllmdesktop /**/AnythingLLMDesktop.AppImage flags=(unconfined) {
  userns,
}
`
	anythingLLMAppArmorClassic = `# AnythingLLMDesktop AppArmor profile (classic syntax)
#include <tunables/global>

profile anythingllmdesktop /**/AnythingLLMDesktop.AppImage flags=(unconfined) {
}
`
)

func (r Registry) writeAnythingLLMDesktopEntry() {
	entry := filepath.Join(r.homeDir(), ".local", "share", "applications", "anythingllmdesktop.desktop")
	if r.appDeps.Stat != nil {
		if _, err := r.appDeps.Stat(entry); err == nil {
			return
		}
	}
	target := filepath.Join(anythingLLMDir(r), anythingLLMApp(r))
	quoted := strings.NewReplacer(`\`, `\\`, `$`, `\$`, `"`, `\"`, "`", "\\`").Replace(target)
	body := fmt.Sprintf(`[Desktop Entry]
StartupWMClass=anythingllm-desktop
Type=Application
Name=AnythingLLM Desktop
Exec="%s"
Icon=%s/.config/anythingllm-desktop/storage/icon.png
Categories=Utility;
`, quoted, r.homeDir())
	// #nosec G301 -- desktop entries live in the user's applications folder
	if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
		return
	}
	// #nosec G306 -- desktop entries must be readable by the desktop session
	_ = os.WriteFile(entry, []byte(body), 0o644)
}

// bitwarden-cli

func bitwardenCLIVersion(ctx context.Context, r Registry) (string, error) {
	bin := filepath.Join(r.localBin(), "bw")
	if _, err := r.appDeps.Stat(bin); err != nil {
		return "", err
	}
	out, err := r.runApp(ctx, bin, "--version")
	if err != nil {
		return "", err
	}
	return firstLine(out), nil
}

func installBitwardenCLI(ctx context.Context, r Registry) error {
	if ver, err := bitwardenCLIVersion(ctx, r); err == nil {
		return r.writeAppSkip("bitwarden-cli", ver)
	}
	arch, err := githubArch(r)
	if err != nil {
		return fmt.Errorf("bitwarden-cli: %w", err)
	}
	s, err := r.resolveBitwarden(ctx, arch)
	if err != nil {
		return fmt.Errorf("bitwarden-cli: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("bitwarden-cli: %w", err)
	}
	return r.installBitwardenBinary(ctx, data, s)
}

//nolint:revive // release selection and validation are one trust-boundary operation
func (r Registry) resolveBitwarden(ctx context.Context, arch string) (resolved, error) {
	const releasesURL = "https://api.github.com/repos/bitwarden/clients/releases?per_page=100"
	raw, err := r.appDeps.Fetch(ctx, releasesURL)
	if err != nil {
		return resolved{}, fmt.Errorf("download release metadata: %w", err)
	}
	var releases []json.RawMessage
	if err := json.Unmarshal(raw, &releases); err != nil {
		return resolved{}, fmt.Errorf("parse release metadata: %w", err)
	}
	for i := range releases {
		var head struct {
			TagName string `json:"tag_name"`
		}
		if err := json.Unmarshal(releases[i], &head); err != nil || !cliTag.MatchString(head.TagName) {
			continue
		}
		version := strings.TrimPrefix(head.TagName, "cli-v")
		asset := "bw-bit-linux-" + version + ".zip"
		if arch == "arm64" {
			asset = "bw-bit-linux-arm64-" + version + ".zip"
		}
		s, err := resolveGitHubRaw(releases[i], asset, func(a artifact.Artifact) error {
			return resolvedURL(a, releasePrefix("bitwarden", "clients", head.TagName)+asset)
		})
		if err == nil {
			return s, nil
		}
		if !errors.Is(err, ErrResolvedMetadata) && !strings.Contains(err.Error(), "no asset named") {
			return resolved{}, err
		}
	}
	return resolved{}, fmt.Errorf("%w: no CLI release", ErrResolvedMetadata)
}

func (r Registry) installBitwardenBinary(ctx context.Context, data []byte, s resolved) error {
	work, err := os.MkdirTemp("", "uw-bitwarden-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	archive, err := writeArchive(work, s.artifact.FileName, data)
	if err != nil {
		return err
	}
	if err := r.extractZipMember(ctx, archive, "bw", work, "bw"); err != nil {
		return fmt.Errorf("extract %s: %w", s.artifact.FileName, err)
	}
	bin := filepath.Join(work, "bw")
	ver, err := r.stagedVersion(ctx, bin)
	if err != nil {
		return err
	}
	binDir := r.localBin()
	if err := r.publishBinary(ctx, bin, filepath.Join(binDir, "bw"), false); err != nil {
		return fmt.Errorf("install bw: %w", err)
	}
	if err := r.symlinkBinary(ctx, filepath.Join(binDir, "bw"), "/usr/local/bin/bw"); err != nil {
		return err
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: bitwarden-cli %s to %s/bw\n", ver, binDir)
	return err
}

// bun

func bunVersion(ctx context.Context, r Registry) (string, error) {
	return r.pathVersion(ctx, filepath.Join(r.homeDir(), ".bun", "bin"), "bun", "--version")
}

func bunAsset(arch string) (string, error) {
	switch arch {
	case "amd64", "x86_64":
		return "bun-linux-x64.zip", nil
	case "arm64", "aarch64", "armv8l":
		return "bun-linux-aarch64.zip", nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedArch, arch)
	}
}

func installBun(ctx context.Context, r Registry) error {
	if ver, err := bunVersion(ctx, r); err == nil {
		return r.writeAppSkip("bun", ver)
	}
	asset, err := bunAsset(r.appDeps.Arch())
	if err != nil {
		return fmt.Errorf("bun: %w", err)
	}
	s, err := r.resolveGitHub(ctx, "https://api.github.com/repos/oven-sh/bun/releases/latest", asset,
		func(a artifact.Artifact) error {
			return resolvedURL(a, releasePrefix("oven-sh", "bun", a.Version)+asset)
		})
	if err != nil {
		return fmt.Errorf("bun: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("bun: %w", err)
	}
	return r.installBunBinary(ctx, data, s)
}

func (r Registry) installBunBinary(ctx context.Context, data []byte, s resolved) error {
	work, err := os.MkdirTemp("", "uw-bun-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	archive, err := writeArchive(work, s.artifact.FileName, data)
	if err != nil {
		return err
	}
	member := strings.TrimSuffix(s.artifact.FileName, ".zip") + "/bun"
	if err := r.extractZipMember(ctx, archive, member, work, "bun"); err != nil {
		return fmt.Errorf("extract %s: %w", s.artifact.FileName, err)
	}
	bin := filepath.Join(work, "bun")
	ver, err := r.stagedVersion(ctx, bin)
	if err != nil {
		return err
	}
	binDir := filepath.Join(r.homeDir(), ".bun", "bin")
	if err := r.publishBinary(ctx, bin, filepath.Join(binDir, "bun"), false); err != nil {
		return fmt.Errorf("install bun: %w", err)
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: bun %s\n", ver)
	return err
}

// chezmoi

func chezmoiVersion(ctx context.Context, r Registry) (string, error) {
	return commandVersion(ctx, r, "chezmoi", "--version")
}

func chezmoiAsset(arch, version string) string {
	return fmt.Sprintf("chezmoi_%s_linux_%s.tar.gz", version, arch)
}

func installChezmoi(ctx context.Context, r Registry) error {
	if ver, err := chezmoiVersion(ctx, r); err == nil {
		return r.writeAppSkip("chezmoi", ver)
	}
	arch, err := githubArch(r)
	if err != nil {
		return fmt.Errorf("chezmoi: %w", err)
	}
	s, err := r.resolveChezmoi(ctx, arch)
	if err != nil {
		return fmt.Errorf("chezmoi: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("chezmoi: %w", err)
	}
	return r.installChezmoiBinary(ctx, data, s)
}

func (r Registry) resolveChezmoi(ctx context.Context, arch string) (resolved, error) {
	const owner, repo = "twpayne", "chezmoi"
	raw, err := r.appDeps.Fetch(ctx, "https://api.github.com/repos/"+owner+"/"+repo+"/releases/latest")
	if err != nil {
		return resolved{}, fmt.Errorf("fetch release metadata: %w", err)
	}
	var head struct {
		TagName string `json:"tag_name"`
	}
	if err := json.Unmarshal(raw, &head); err != nil || !semverTag.MatchString(head.TagName) {
		return resolved{}, fmt.Errorf("%w: chezmoi release tag", ErrResolvedMetadata)
	}
	version := strings.TrimPrefix(head.TagName, "v")
	asset := chezmoiAsset(arch, version)
	checksumsAsset := fmt.Sprintf("chezmoi_%s_checksums.txt", version)
	got, err := resolveGitHubRaw(raw, asset, func(a artifact.Artifact) error {
		return resolvedURL(a, releasePrefix(owner, repo, head.TagName)+asset)
	})
	if err != nil {
		return resolved{}, err
	}
	got.integrity = integrity.Integrity{Algorithm: "sha256", MaterialSource: "checksums", AssetName: asset}
	got.checksums = checksums.File{
		FileName:    checksumsAsset,
		DownloadURL: releasePrefix(owner, repo, head.TagName) + checksumsAsset,
		Format:      "sha256sum",
	}
	return got, nil
}

func (r Registry) installChezmoiBinary(ctx context.Context, data []byte, s resolved) error {
	work, err := os.MkdirTemp("", "uw-chezmoi-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	archive, err := writeArchive(work, s.artifact.FileName, data)
	if err != nil {
		return err
	}
	if err := r.extractTar(ctx, archive, work, "chezmoi"); err != nil {
		return fmt.Errorf("extract %s: %w", s.artifact.FileName, err)
	}
	bin := filepath.Join(work, "chezmoi")
	ver, err := r.stagedVersion(ctx, bin)
	if err != nil {
		return err
	}
	if err := r.publishBinary(ctx, bin, "/usr/local/bin/chezmoi", true); err != nil {
		return fmt.Errorf("install chezmoi: %w", err)
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: chezmoi %s (release %s) to /usr/local/bin/chezmoi\n", ver, s.artifact.Version)
	return err
}

// fnm

func fnmVersion(ctx context.Context, r Registry) (string, error) {
	return r.pathVersion(ctx, filepath.Join(r.homeDir(), ".local", "share", "fnm"), "fnm", "--version")
}

const fnmNodeVersion = "24"

func fnmAsset(arch string) (string, error) {
	switch arch {
	case "amd64", "x86_64":
		return "fnm-linux.zip", nil
	case "arm64", "aarch64", "armv8l":
		return "fnm-arm64.zip", nil
	case "arm", "armv7l":
		return "fnm-arm32.zip", nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedArch, arch)
	}
}

func installFnm(ctx context.Context, r Registry) error {
	if ver, err := fnmVersion(ctx, r); err == nil {
		return r.writeAppSkip("fnm", ver)
	}
	asset, err := fnmAsset(r.appDeps.Arch())
	if err != nil {
		return fmt.Errorf("fnm: %w", err)
	}
	const owner, repo = "Schniz", "fnm"
	s, err := r.resolveGitHub(ctx, "https://api.github.com/repos/"+owner+"/"+repo+"/releases/latest", asset,
		func(a artifact.Artifact) error {
			return resolvedURL(a, releasePrefix(owner, repo, a.Version)+asset)
		})
	if err != nil {
		return fmt.Errorf("fnm: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("fnm: %w", err)
	}
	return r.installFnmBinary(ctx, data, s)
}

func (r Registry) installFnmBinary(ctx context.Context, data []byte, s resolved) error {
	work, err := os.MkdirTemp("", "uw-fnm-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	archive, err := writeArchive(work, s.artifact.FileName, data)
	if err != nil {
		return err
	}
	entry := strings.TrimSuffix(s.artifact.FileName, ".zip") + "/fnm"
	if err := r.extractZipMember(ctx, archive, entry, work, "fnm"); err != nil {
		if err := r.extractZipMember(ctx, archive, "fnm", work, "fnm"); err != nil {
			return fmt.Errorf("extract %s: %w", s.artifact.FileName, err)
		}
	}
	bin := filepath.Join(work, "fnm")
	ver, err := r.stagedVersion(ctx, bin)
	if err != nil {
		return err
	}
	binDir := filepath.Join(r.homeDir(), ".local", "share", "fnm")
	if err := r.publishBinary(ctx, bin, filepath.Join(binDir, "fnm"), false); err != nil {
		return fmt.Errorf("install fnm: %w", err)
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: fnm %s (verified with GitHub SHA-256)\n", ver)
	return err
}

func applyFnm(ctx context.Context, r Registry) error {
	dir := filepath.Join(r.homeDir(), ".local", "share", "fnm")
	_, err := r.appDeps.Run(ctx, Exec{
		Env:  []string{"PATH=" + dir + ":" + r.pathEnv()},
		Args: []string{r.pathBinary(dir, "fnm"), "default", fnmNodeVersion},
		Out:  r.appOut(),
		Err:  r.appErrOut(),
	})
	return err
}

func guardFnm(ctx context.Context, r Registry) (domaintask.GuardResult, error) {
	bin := filepath.Join(r.homeDir(), ".local", "share", "fnm", "fnm")
	if _, err := r.appDeps.Stat(bin); err != nil {
		found, err := r.appDeps.LookPath("fnm")
		if err != nil {
			//nolint:nilerr // a missing fnm binary is NOT VERIFIABLE, not an error
			return domaintask.GuardNotVerifiable, nil
		}
		bin = found
	}
	out, err := r.runApp(ctx, bin, "default")
	if err != nil {
		//nolint:nilerr // a failed guard command reports MISSING, not an error
		return domaintask.GuardMissing, nil
	}
	if strings.Contains(out, fnmNodeVersion) {
		return domaintask.GuardPresent, nil
	}
	return domaintask.GuardMissing, nil
}

// opencode

func opencodeVersion(ctx context.Context, r Registry) (string, error) {
	return r.pathVersion(ctx, filepath.Join(r.homeDir(), ".opencode", "bin"), "opencode", "--version")
}

func opencodeAsset(arch string) (string, error) {
	switch arch {
	case "amd64", "x86_64":
		return "opencode-linux-x64-baseline.tar.gz", nil
	case "arm64", "aarch64":
		return "opencode-linux-arm64.tar.gz", nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedArch, arch)
	}
}

// checkOpencode enforces the V2 formula rules that the generic resolver does
// not encode: a 2.x version and the publisher's exact download location.
func checkOpencode(a artifact.Artifact) error {
	if !strings.HasPrefix(a.Version, "2.") {
		return fmt.Errorf("%w: opencode formula version %s", ErrResolvedMetadata, a.Version)
	}
	return hostPath(a.DownloadURL, "https", "opencode.ai", "/files/bin/"+a.Version+"/")
}

func installOpencode(ctx context.Context, r Registry) error {
	if ver, err := opencodeVersion(ctx, r); err == nil {
		return r.writeAppSkip("opencode", ver)
	}
	asset, err := opencodeAsset(r.appDeps.Arch())
	if err != nil {
		return fmt.Errorf("opencode: %w", err)
	}
	const formulaURL = "https://raw.githubusercontent.com/anomalyco/homebrew-tap/master/opencode-v2.rb"
	s, err := r.resolveFormula(ctx, formulaURL, asset, checkOpencode)
	if err != nil {
		return fmt.Errorf("opencode: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("opencode: %w", err)
	}
	return r.installOpencodeBinary(ctx, data, s)
}

func (r Registry) installOpencodeBinary(ctx context.Context, data []byte, s resolved) error {
	work, err := os.MkdirTemp("", "uw-opencode-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	archive, err := writeArchive(work, s.artifact.FileName, data)
	if err != nil {
		return err
	}
	if err := r.extractTar(ctx, archive, work, "opencode"); err != nil {
		return fmt.Errorf("extract %s: %w", s.artifact.FileName, err)
	}
	bin := filepath.Join(work, "opencode")
	ver, err := r.stagedVersion(ctx, bin)
	if err != nil {
		return err
	}
	binDir := filepath.Join(r.homeDir(), ".opencode", "bin")
	if err := r.publishBinary(ctx, bin, filepath.Join(binDir, "opencode"), false); err != nil {
		return fmt.Errorf("install opencode: %w", err)
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: opencode %s to %s/opencode\n", ver, binDir)
	return err
}

// pnpm

func pnpmVersion(ctx context.Context, r Registry) (string, error) {
	return r.pathVersion(ctx, r.localBin(), "pnpm", "--version")
}

func pnpmAsset(arch string) (string, error) {
	switch arch {
	case "amd64", "x86_64":
		return "pnpm-linux-x64.tar.gz", nil
	case "arm64", "aarch64", "armv8l":
		return "pnpm-linux-arm64.tar.gz", nil
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedArch, arch)
	}
}

func installPnpm(ctx context.Context, r Registry) error {
	if ver, err := pnpmVersion(ctx, r); err == nil {
		return r.writeAppSkip("pnpm", ver)
	}
	asset, err := pnpmAsset(r.appDeps.Arch())
	if err != nil {
		return fmt.Errorf("pnpm: %w", err)
	}
	const owner, repo = "pnpm", "pnpm"
	s, err := r.resolveGitHub(ctx, "https://api.github.com/repos/"+owner+"/"+repo+"/releases/latest", asset,
		func(a artifact.Artifact) error {
			return resolvedURL(a, releasePrefix(owner, repo, a.Version)+asset)
		})
	if err != nil {
		return fmt.Errorf("pnpm: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("pnpm: %w", err)
	}
	return r.installPnpmBinary(ctx, data, s)
}

func (r Registry) installPnpmBinary(ctx context.Context, data []byte, s resolved) error {
	work, err := os.MkdirTemp("", "uw-pnpm-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	archive, err := writeArchive(work, s.artifact.FileName, data)
	if err != nil {
		return err
	}
	if err := r.extractTar(ctx, archive, work, "pnpm"); err != nil {
		return fmt.Errorf("extract %s: %w", s.artifact.FileName, err)
	}
	bin := filepath.Join(work, "pnpm")
	ver, err := r.stagedVersion(ctx, bin)
	if err != nil {
		return err
	}
	if err := r.publishBinary(ctx, bin, filepath.Join(r.localBin(), "pnpm"), false); err != nil {
		return fmt.Errorf("install pnpm: %w", err)
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: pnpm %s\n", ver)
	return err
}

// uv

func uvVersion(ctx context.Context, r Registry) (string, error) {
	return r.pathVersion(ctx, r.localBin(), "uv", "--version")
}

func uvAsset(arch string) (string, string, error) {
	switch arch {
	case "amd64", "x86_64":
		return "uv-x86_64-unknown-linux-gnu.tar.gz", "uv-x86_64-unknown-linux-gnu", nil
	case "arm64", "aarch64":
		return "uv-aarch64-unknown-linux-gnu.tar.gz", "uv-aarch64-unknown-linux-gnu", nil
	default:
		return "", "", fmt.Errorf("%w: %s", ErrUnsupportedArch, arch)
	}
}

func installUV(ctx context.Context, r Registry) error {
	if ver, err := uvVersion(ctx, r); err == nil {
		return r.writeAppSkip("uv", ver)
	}
	asset, dirName, err := uvAsset(r.appDeps.Arch())
	if err != nil {
		return fmt.Errorf("uv: %w", err)
	}
	s, err := r.resolveUV(ctx, asset)
	if err != nil {
		return fmt.Errorf("uv: %w", err)
	}
	data, err := r.fetchVerified(ctx, s)
	if err != nil {
		return fmt.Errorf("uv: %w", err)
	}
	return r.installUVBinary(ctx, data, s, dirName)
}

//nolint:revive // the companion checksums file is part of this resolution
func (r Registry) resolveUV(ctx context.Context, asset string) (resolved, error) {
	const metadataURL = "https://api.github.com/repos/astral-sh/uv/releases/latest"
	raw, err := r.appDeps.Fetch(ctx, metadataURL)
	if err != nil {
		return resolved{}, fmt.Errorf("download release metadata: %w", err)
	}
	var release struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(raw, &release); err != nil {
		return resolved{}, fmt.Errorf("parse release metadata: %w", err)
	}
	found := false
	for _, a := range release.Assets {
		if a.Name == asset {
			found = true
		}
	}
	if release.TagName == "" || !found {
		return resolved{}, fmt.Errorf("%w: no uv release asset %s", ErrResolvedMetadata, asset)
	}
	base := releasePrefix("astral-sh", "uv", release.TagName)
	sumsURL := base + asset + ".sha256"
	sumsRaw, err := r.appDeps.Fetch(ctx, sumsURL)
	if err != nil {
		return resolved{}, fmt.Errorf("download checksum: %w", err)
	}
	cf := checksums.File{FileName: asset + ".sha256", DownloadURL: sumsURL, Format: "sha256sum"}
	digest, err := cf.ResolveDigest(sumsRaw, asset)
	if err != nil {
		return resolved{}, fmt.Errorf("resolve checksum: %w", err)
	}
	return resolved{
		artifact:  artifact.Artifact{FileName: asset, Version: release.TagName, DownloadURL: base + asset, Format: "tar.gz"},
		integrity: integrity.Integrity{Algorithm: "sha256", Digest: digest, MaterialSource: "publisher", AssetName: asset},
	}, nil
}

//nolint:revive // uv publishes two binaries from one verified archive
func (r Registry) installUVBinary(ctx context.Context, data []byte, s resolved, dirName string) error {
	work, err := os.MkdirTemp("", "uw-uv-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	archive, err := writeArchive(work, s.artifact.FileName, data)
	if err != nil {
		return err
	}
	if err := r.extractTar(ctx, archive, work); err != nil {
		return fmt.Errorf("extract %s: %w", s.artifact.FileName, err)
	}
	src := filepath.Join(work, dirName)
	for _, name := range []string{"uv", "uvx"} {
		if _, err := r.appDeps.Stat(filepath.Join(src, name)); err != nil {
			return fmt.Errorf("uv: %s has no %s binary", s.artifact.FileName, name)
		}
	}
	ver, err := r.stagedVersion(ctx, filepath.Join(src, "uv"))
	if err != nil {
		return err
	}
	binDir := r.localBin()
	for _, name := range []string{"uv", "uvx"} {
		if err := r.publishBinary(ctx, filepath.Join(src, name), filepath.Join(binDir, name), false); err != nil {
			return fmt.Errorf("install %s: %w", name, err)
		}
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: uv %s to %s/uv\n", ver, binDir)
	return err
}
