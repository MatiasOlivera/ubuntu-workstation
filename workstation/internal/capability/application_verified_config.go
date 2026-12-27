package capability

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/checksums"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/integrity"
	domaintask "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/task"
)

const (
	dejaVuUUID    = "deja-window@mcast.gnomext.com"
	dejaVuVersion = "17"
	dejaVuURL     = "https://extensions.gnome.org/download-extension/" + dejaVuUUID + ".shell-extension.zip?version_tag=76198"

	handyVersion   = "0.10.2"
	handyPubkeyB64 = "dW50cnVzdGVkIGNvbW1lbnQ6IG1pbmlzaWduIHB1YmxpYyBrZXk6IEJBQjcyMDk1MjA2NjAxRjkKUldUNUFXWWdsU0MzdXRRZi8zYzhqV2FaNUVDbDd2Rk5VM1IvWWowVXdmRFNKQ1BrMXF5RFFsLy8K"

	orcaVersion = "1.4.206"
	orcaSHA256  = "66e6ea0ca2aaeb706297d27bf7d6ecb8c352737954e4d527c6a66e0b1518b956"

	orcaAptPkg    = "orca-ide"
	ghosttyAptPkg = "ghostty"
	handyAptPkg   = "handy"
	zshAptPkg     = "zsh"
)

var dejaVuVersionRe = regexp.MustCompile(`"version"\s*:\s*([0-9]+)`)

func init() {
	registerApplications(
		applicationSpec{name: "copilot", version: copilotVersion, install: installCopilot},
		applicationSpec{name: "orca", version: orcaVersionFunc, install: installOrca},
		applicationSpec{name: "deja-vu", version: dejaVuVersionFunc, install: installDejaVu, apply: applyDejaVu, guard: guardDejaVu},
		applicationSpec{name: "ghostty", version: ghosttyVersion, install: installGhostty, apply: applyGhostty, guard: guardGhostty},
		applicationSpec{name: "handy", version: handyVersionFunc, install: installHandy, apply: applyHandy, guard: guardHandy},
		applicationSpec{name: "zsh", version: zshVersion, install: installZsh, apply: applyZsh, guard: guardZsh},
	)
}

func copilotVersion(ctx context.Context, r Registry) (string, error) {
	return commandVersion(ctx, r, "copilot", "--version")
}

func copilotPlatformArch(r Registry) (string, string, error) {
	var platform string
	switch r.appDeps.OS() {
	case "linux":
		platform = "linux"
	case "darwin":
		platform = "darwin"
	default:
		return "", "", fmt.Errorf("copilot: unsupported OS: %s", r.appDeps.OS())
	}
	var arch string
	switch r.appDeps.Arch() {
	case "amd64", "x86_64":
		arch = "x64"
	case "arm64", "aarch64":
		arch = "arm64"
	default:
		return "", "", fmt.Errorf("copilot: unsupported architecture: %s", r.appDeps.Arch())
	}
	return platform, arch, nil
}

var copilotTag = regexp.MustCompile(`releases/tag/(v?[0-9]+\.[0-9]+\.[0-9]+(?:[-+][A-Za-z0-9.-]+)?)`)

func copilotLatestTag(ctx context.Context, r Registry) (string, error) {
	const latestURL = "https://github.com/github/copilot-cli/releases/latest"
	if tag, ok := fetchLatestTag(ctx, r, latestURL); ok {
		return tag, nil
	}
	return headLatestTag(ctx, latestURL)
}

func fetchLatestTag(ctx context.Context, r Registry, latestURL string) (string, bool) {
	if r.appDeps.Fetch == nil {
		return "", false
	}
	raw, err := r.appDeps.Fetch(ctx, latestURL)
	if err != nil {
		return "", false
	}
	if match := copilotTag.FindSubmatch(raw); match != nil {
		return string(match[1]), true
	}
	var payload struct {
		TagName string `json:"tag_name"`
	}
	if json.Unmarshal(raw, &payload) == nil && copilotTag.MatchString("releases/tag/"+payload.TagName) {
		return payload.TagName, true
	}
	return "", false
}

func headLatestTag(ctx context.Context, latestURL string) (string, error) {
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, latestURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	match := copilotTag.FindStringSubmatch(resp.Header.Get("Location"))
	if match == nil {
		return "", fmt.Errorf("copilot: cannot determine latest release")
	}
	return match[1], nil
}

func installCopilot(ctx context.Context, r Registry) error {
	if ver, err := copilotVersion(ctx, r); err == nil {
		return r.writeAppSkip("copilot", ver)
	}
	platform, arch, err := copilotPlatformArch(r)
	if err != nil {
		return err
	}
	tag, err := copilotLatestTag(ctx, r)
	if err != nil {
		return err
	}
	base := "https://github.com/github/copilot-cli/releases/download/" + tag
	asset := fmt.Sprintf("copilot-%s-%s.tar.gz", platform, arch)

	sumsRaw, err := r.appDeps.Fetch(ctx, base+"/SHA256SUMS.txt")
	if err != nil {
		return fmt.Errorf("copilot: download checksums: %w", err)
	}
	cf := checksums.File{FileName: "SHA256SUMS.txt", DownloadURL: base + "/SHA256SUMS.txt"}
	digest, err := cf.ResolveDigest(sumsRaw, asset)
	if err != nil {
		return fmt.Errorf("copilot: %w", err)
	}
	archiveBytes, err := r.appDeps.Fetch(ctx, base+"/"+asset)
	if err != nil {
		return fmt.Errorf("copilot: download %s: %w", asset, err)
	}
	if err := (integrity.Integrity{
		Algorithm: "sha256",
		Digest:    digest,
		AssetName: asset,
	}).Verify(archiveBytes); err != nil {
		return fmt.Errorf("copilot: verify %s: %w", asset, err)
	}
	return extractAndInstallCopilot(ctx, r, asset, archiveBytes)
}

func extractAndInstallCopilot(ctx context.Context, r Registry, asset string, archiveBytes []byte) error {
	tmp, err := os.MkdirTemp("", "uw-copilot-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	archivePath := filepath.Join(tmp, asset)
	if err := os.WriteFile(archivePath, archiveBytes, 0o600); err != nil {
		return err
	}
	if err := r.runAppStream(ctx, "tar", "-xzf", archivePath, "-C", tmp); err != nil {
		return fmt.Errorf("copilot: extract %s: %w", asset, err)
	}
	return installCopilotBinary(ctx, r, filepath.Join(tmp, "copilot"))
}

func copilotInstallDir(r Registry) string {
	prefix := "/usr/local"
	if r.appDeps.Getenv != nil {
		if p := r.appDeps.Getenv("PREFIX"); p != "" {
			prefix = p
		}
	}
	return filepath.Join(prefix, "bin")
}

func installCopilotBinary(ctx context.Context, r Registry, src string) error {
	installDir := copilotInstallDir(r)
	dest := filepath.Join(installDir, "copilot")
	if err := r.runAppStream(ctx, "sudo", "mkdir", "-p", installDir); err != nil {
		return err
	}
	if err := r.runAppStream(ctx, "sudo", "install", "-m", "0755", src, dest); err != nil {
		return err
	}
	out, err := r.runApp(ctx, dest, "--version")
	if err != nil {
		return fmt.Errorf("copilot: installed binary failed to run: %w", err)
	}
	_, err = fmt.Fprintf(r.appOut(), "installed: copilot %s to %s\n", firstLine(out), dest)
	return err
}

func orcaVersionFunc(ctx context.Context, r Registry) (string, error) {
	return dpkgVersion(ctx, r, orcaAptPkg)
}

func installOrca(ctx context.Context, r Registry) error {
	if ver, err := orcaVersionFunc(ctx, r); err == nil {
		return r.writeAppSkip("orca", ver)
	}
	asset := fmt.Sprintf("orca-ide_%s_amd64.deb", orcaVersion)
	url := fmt.Sprintf("https://github.com/stablyai/orca/releases/download/v%s/%s", orcaVersion, asset)
	data, err := r.appDeps.Fetch(ctx, url)
	if err != nil {
		return fmt.Errorf("orca: download %s: %w", asset, err)
	}
	if err := (integrity.Integrity{
		Algorithm: "sha256",
		Digest:    orcaSHA256,
		AssetName: asset,
	}).Verify(data); err != nil {
		return fmt.Errorf("orca: verify %s: %w", asset, err)
	}
	return installTempDeb(ctx, r, asset, data)
}

func installTempDeb(ctx context.Context, r Registry, asset string, data []byte) error {
	tmp, err := os.MkdirTemp("", "uw-deb-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	deb := filepath.Join(tmp, asset)
	if err := os.WriteFile(deb, data, 0o600); err != nil {
		return err
	}
	return r.runAppStream(ctx, "sudo", "apt", "install", "-y", deb)
}

func dejaVuVersionFunc(_ context.Context, r Registry) (string, error) {
	metaPath := filepath.Join(r.homeDir(), ".local", "share", "gnome-shell", "extensions", dejaVuUUID, "metadata.json")
	raw, err := r.appDeps.ReadFile(filepath.Clean(metaPath))
	if err != nil {
		return "", err
	}
	m := dejaVuVersionRe.FindSubmatch(raw)
	if len(m) < 2 {
		return "", fmt.Errorf("deja-vu version not found")
	}
	return string(m[1]), nil
}

func installDejaVu(ctx context.Context, r Registry) error {
	if ver, err := dejaVuVersionFunc(ctx, r); err == nil && ver == dejaVuVersion {
		return r.writeAppSkip("deja-vu", ver)
	}
	extRoot := filepath.Join(r.homeDir(), ".local", "share", "gnome-shell", "extensions")
	if err := os.MkdirAll(extRoot, 0o750); err != nil {
		return err
	}
	work, err := os.MkdirTemp(extRoot, ".deja-vu.*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()

	stage := filepath.Join(work, "stage")
	if err := stageDejaVu(ctx, r, work, stage); err != nil {
		return err
	}
	dest := filepath.Join(extRoot, dejaVuUUID)
	if err := r.runAppStream(ctx, "mv", "-T", "--backup=numbered", stage, dest); err != nil {
		return err
	}
	backups, _ := filepath.Glob(dest + ".~*~")
	for _, b := range backups {
		_ = os.RemoveAll(b)
	}
	return nil
}

func stageDejaVu(ctx context.Context, r Registry, work, stage string) error {
	data, err := r.appDeps.Fetch(ctx, dejaVuURL)
	if err != nil {
		return fmt.Errorf("deja-vu: download: %w", err)
	}
	zipPath := filepath.Join(work, "deja-vu.zip")
	if err := os.WriteFile(zipPath, data, 0o600); err != nil {
		return err
	}
	if err := os.MkdirAll(stage, 0o750); err != nil {
		return err
	}
	if err := r.runAppStream(ctx, "unzip", "-oq", zipPath, "-d", stage); err != nil {
		return err
	}
	if !r.hasCommand("glib-compile-schemas") {
		return fmt.Errorf("deja-vu: glib-compile-schemas required")
	}
	return r.runAppStream(ctx, "glib-compile-schemas", filepath.Join(stage, "schemas"))
}

func applyDejaVu(ctx context.Context, r Registry) error {
	if !r.hasCommand("gnome-extensions") {
		return nil
	}
	return r.runAppStream(ctx, "gnome-extensions", "enable", dejaVuUUID)
}

func guardDejaVu(ctx context.Context, r Registry) (domaintask.GuardResult, error) {
	if !r.hasCommand("gsettings") {
		return domaintask.GuardNotVerifiable, nil
	}
	out, err := r.runApp(ctx, "gsettings", "get", "org.gnome.shell", "enabled-extensions")
	if err == nil && strings.Contains(out, dejaVuUUID) {
		return domaintask.GuardPresent, nil
	}
	return domaintask.GuardMissing, nil
}

func ghosttyVersion(ctx context.Context, r Registry) (string, error) {
	return commandVersion(ctx, r, "ghostty", "--version")
}

func installGhostty(ctx context.Context, r Registry) error {
	if ver, err := ghosttyVersion(ctx, r); err == nil {
		return r.writeAppSkip("ghostty", ver)
	}
	return r.runAppStream(ctx, "sudo", "apt", "install", "-y", ghosttyAptPkg)
}

func applyGhostty(ctx context.Context, r Registry) error {
	return r.runAppStream(ctx, "gsettings", "set", "org.gnome.desktop.default-applications.terminal", "exec", "ghostty")
}

func guardGhostty(ctx context.Context, r Registry) (domaintask.GuardResult, error) {
	if !r.hasCommand("gsettings") {
		return domaintask.GuardNotVerifiable, nil
	}
	out, err := r.runApp(ctx, "gsettings", "get", "org.gnome.desktop.default-applications.terminal", "exec")
	if err == nil && strings.Contains(out, "ghostty") {
		return domaintask.GuardPresent, nil
	}
	return domaintask.GuardMissing, nil
}

func handyVersionFunc(ctx context.Context, r Registry) (string, error) {
	return dpkgVersion(ctx, r, handyAptPkg)
}

func handyArch(r Registry) (string, error) {
	switch r.appDeps.Arch() {
	case "amd64", "x86_64":
		return "amd64", nil
	case "arm64", "aarch64":
		return "arm64", nil
	default:
		return "", fmt.Errorf("handy: unsupported architecture: %s", r.appDeps.Arch())
	}
}

func installHandy(ctx context.Context, r Registry) error {
	if ver, err := handyVersionFunc(ctx, r); err == nil {
		return r.writeAppSkip("handy", ver)
	}
	arch, err := handyArch(r)
	if err != nil {
		return err
	}
	asset := fmt.Sprintf("Handy_%s_%s.deb", handyVersion, arch)
	base := fmt.Sprintf("https://github.com/cjpais/Handy/releases/download/v%s", handyVersion)

	pubBytes, err := base64.StdEncoding.DecodeString(handyPubkeyB64)
	if err != nil {
		return fmt.Errorf("handy: decode pubkey: %w", err)
	}
	debBytes, err := r.appDeps.Fetch(ctx, base+"/"+asset)
	if err != nil {
		return fmt.Errorf("handy: download %s: %w", asset, err)
	}
	sigB64, err := r.appDeps.Fetch(ctx, base+"/"+asset+".sig")
	if err != nil {
		return fmt.Errorf("handy: download signature: %w", err)
	}
	sigBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sigB64)))
	if err != nil {
		return fmt.Errorf("handy: decode signature: %w", err)
	}
	return verifyAndInstallHandy(ctx, r, asset, debBytes, pubBytes, sigBytes)
}

func verifyAndInstallHandy(ctx context.Context, r Registry, asset string, debBytes, pubBytes, sigBytes []byte) error {

	tmp, err := os.MkdirTemp("", "uw-handy-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	debPath := filepath.Join(tmp, asset)
	pubPath := filepath.Join(tmp, "handy.pub")
	sigPath := filepath.Join(tmp, asset+".minisig")
	if err := errors.Join(
		os.WriteFile(debPath, debBytes, 0o600),
		os.WriteFile(pubPath, pubBytes, 0o600),
		os.WriteFile(sigPath, sigBytes, 0o600),
	); err != nil {
		return err
	}
	if err := r.runAppStream(ctx, "minisign", "-Vm", debPath, "-p", pubPath, "-x", sigPath); err != nil {
		return fmt.Errorf("handy: signature mismatch for %s: %w", asset, err)
	}
	return r.runAppStream(ctx, "sudo", "apt", "install", "-y", debPath)
}

func applyHandy(ctx context.Context, r Registry) error {
	if !r.hasCommand("ydotool") {
		return fmt.Errorf("ydotool is required; refresh the CLI with bash uw.sh")
	}
	if err := r.writeAppSkip("ydotool", "ydotool"); err != nil {
		return err
	}
	user := ""
	if r.appDeps.Getenv != nil {
		user = r.appDeps.Getenv("USER")
	}
	if user != "" {
		if err := r.runAppStream(ctx, "sudo", "usermod", "-aG", "input", user); err != nil {
			return err
		}
	}
	return r.runAppStream(ctx, "systemctl", "--user", "enable", "--now", "ydotool")
}

func guardHandy(ctx context.Context, r Registry) (domaintask.GuardResult, error) {
	user := ""
	xdgRuntime := ""
	if r.appDeps.Getenv != nil {
		user = r.appDeps.Getenv("USER")
		xdgRuntime = r.appDeps.Getenv("XDG_RUNTIME_DIR")
	}
	groupsOut, ok := r.commandOutputOK(ctx, "id", "-nG", user)
	if !ok || !slicesContainsWord(groupsOut, "input") {
		return domaintask.GuardMissing, nil
	}
	if xdgRuntime == "" || !r.hasCommand("systemctl") {
		return domaintask.GuardNotVerifiable, nil
	}
	out, ok := r.commandOutputOK(ctx, "systemctl", "--user", "is-enabled", "ydotool")
	if ok && strings.TrimSpace(out) == "enabled" {
		return domaintask.GuardPresent, nil
	}
	return domaintask.GuardMissing, nil
}

func (r Registry) commandOutputOK(ctx context.Context, args ...string) (string, bool) {
	out, err := r.runApp(ctx, args...)
	return out, err == nil
}

func slicesContainsWord(s, word string) bool {
	for _, f := range strings.Fields(s) {
		if f == word {
			return true
		}
	}
	return false
}

func zshVersion(ctx context.Context, r Registry) (string, error) {
	return commandVersion(ctx, r, "zsh", "--version")
}

func installZsh(ctx context.Context, r Registry) error {
	if ver, err := zshVersion(ctx, r); err == nil {
		return r.writeAppSkip("zsh", ver)
	}
	return r.runAppStream(ctx, "sudo", "apt", "install", "-y", zshAptPkg)
}

func applyZsh(ctx context.Context, r Registry) error {
	if r.appDeps.LookPath == nil {
		return fmt.Errorf("zsh not found")
	}
	zshBin, err := r.appDeps.LookPath("zsh")
	if err != nil {
		return fmt.Errorf("zsh not found: %w", err)
	}
	userOut, err := r.runApp(ctx, "id", "-un")
	if err != nil {
		return err
	}
	return r.runAppStream(ctx, "sudo", "chsh", "-s", zshBin, strings.TrimSpace(userOut))
}

func guardZsh(ctx context.Context, r Registry) (domaintask.GuardResult, error) {
	if !r.hasCommand("getent") {
		return domaintask.GuardNotVerifiable, nil
	}
	userOut, ok := r.commandOutputOK(ctx, "id", "-un")
	if !ok {
		return domaintask.GuardMissing, nil
	}
	entry, ok := r.commandOutputOK(ctx, "getent", "passwd", strings.TrimSpace(userOut))
	if !ok {
		return domaintask.GuardMissing, nil
	}
	fields := strings.Split(strings.TrimSpace(entry), ":")
	if len(fields) > 0 && strings.HasSuffix(fields[len(fields)-1], "/zsh") {
		return domaintask.GuardPresent, nil
	}
	return domaintask.GuardMissing, nil
}
