package capability

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	registerApplications(
		applicationSpec{name: "oh-my-zsh", version: ohMyZshVersion, install: installOhMyZsh},
		applicationSpec{name: "oh-my-zsh-plugins", version: ohMyZshPluginsVersion, install: installOhMyZshPlugins},
		applicationSpec{name: "powerlevel10k", version: powerlevel10kVersion, install: installPowerlevel10k},
		applicationSpec{name: "cursor-cli", version: cursorCLIVersion, install: installCursorCLI},
		applicationSpec{name: "fonts", version: fontsVersion, install: installFonts},
		applicationSpec{name: "gitkraken", version: gitkrakenVersion, install: installGitkraken},
		applicationSpec{name: "homebrew", version: homebrewVersion, install: installHomebrew},
		applicationSpec{name: "node", version: nodeVersion, install: installNode},
		applicationSpec{name: "ollama", version: ollamaVersion, install: installOllama},
	)
}

func (r Registry) zshCustomDir() string {
	if r.appDeps.Getenv != nil {
		if custom := r.appDeps.Getenv("ZSH_CUSTOM"); custom != "" {
			return custom
		}
	}
	return filepath.Join(r.homeDir(), ".oh-my-zsh", "custom")
}

func (r Registry) dirExists(path string) bool {
	if r.appDeps.Stat == nil {
		return false
	}
	info, err := r.appDeps.Stat(filepath.Clean(path))
	return err == nil && info.IsDir()
}

func (r Registry) runRemoteScript(ctx context.Context, url, shell string, env []string, args ...string) error {
	script, err := r.appDeps.Fetch(ctx, url)
	if err != nil {
		return fmt.Errorf("download %s: %w", url, err)
	}
	cmdArgs := []string{shell}
	if len(args) > 0 {
		cmdArgs = append(cmdArgs, "-s", "--")
		cmdArgs = append(cmdArgs, args...)
	}
	_, err = r.appDeps.Run(ctx, Exec{
		Stdin: string(script),
		Env:   env,
		Args:  cmdArgs,
		Out:   r.appOut(),
		Err:   r.appErrOut(),
	})
	return err
}

func (r Registry) gitClone(ctx context.Context, repoURL, dest string, extra ...string) error {
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return fmt.Errorf("prepare git clone destination %s: %w", dest, err)
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		err := r.gitCloneAttempt(ctx, repoURL, dest, extra...)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("git clone %s: %w", repoURL, lastErr)
}

func (r Registry) gitCloneAttempt(ctx context.Context, repoURL, dest string, extra ...string) error {
	name := filepath.Base(dest)
	stage, err := os.MkdirTemp(filepath.Dir(dest), "."+name+".clone-*")
	if err != nil {
		return fmt.Errorf("stage git clone %s: %w", repoURL, err)
	}
	defer func() { _ = os.RemoveAll(stage) }()

	cloneDest := filepath.Join(stage, name)
	args := []string{"git", "clone"}
	args = append(args, extra...)
	args = append(args, repoURL, cloneDest)
	if err := r.runAppStream(ctx, args...); err != nil {
		return err
	}
	if err := os.Rename(cloneDest, dest); err != nil {
		return fmt.Errorf("publish git clone %s: %w", repoURL, err)
	}
	return nil
}

func ohMyZshVersion(_ context.Context, r Registry) (string, error) {
	if r.dirExists(filepath.Join(r.homeDir(), ".oh-my-zsh")) {
		return "present", nil
	}
	return "", fmt.Errorf("oh-my-zsh not installed")
}

func installOhMyZsh(ctx context.Context, r Registry) error {
	if ver, err := ohMyZshVersion(ctx, r); err == nil {
		return r.writeAppSkip("oh-my-zsh", ver)
	}
	return r.runRemoteScript(ctx,
		"https://raw.githubusercontent.com/ohmyzsh/ohmyzsh/master/tools/install.sh",
		"sh", nil, "--keep-zshrc", "--unattended")
}

func ohMyZshPluginsVersion(_ context.Context, r Registry) (string, error) {
	base := filepath.Join(r.zshCustomDir(), "plugins")
	if r.dirExists(filepath.Join(base, "zsh-autosuggestions")) &&
		r.dirExists(filepath.Join(base, "zsh-syntax-highlighting")) {
		return "present", nil
	}
	return "", fmt.Errorf("oh-my-zsh plugins not installed")
}

func installOhMyZshPlugins(ctx context.Context, r Registry) error {
	if ver, err := ohMyZshPluginsVersion(ctx, r); err == nil {
		return r.writeAppSkip("oh-my-zsh plugins", ver)
	}
	base := filepath.Join(r.zshCustomDir(), "plugins")
	plugins := []struct {
		dir string
		url string
	}{
		{dir: "zsh-autosuggestions", url: "https://github.com/zsh-users/zsh-autosuggestions"},
		{dir: "zsh-syntax-highlighting", url: "https://github.com/zsh-users/zsh-syntax-highlighting"},
	}
	for _, p := range plugins {
		dest := filepath.Join(base, p.dir)
		if r.dirExists(dest) {
			continue
		}
		if err := r.gitClone(ctx, p.url, dest); err != nil {
			return err
		}
	}
	return nil
}

func powerlevel10kVersion(_ context.Context, r Registry) (string, error) {
	if r.dirExists(filepath.Join(r.zshCustomDir(), "themes", "powerlevel10k")) {
		return "present", nil
	}
	return "", fmt.Errorf("powerlevel10k not installed")
}

func installPowerlevel10k(ctx context.Context, r Registry) error {
	if ver, err := powerlevel10kVersion(ctx, r); err == nil {
		return r.writeAppSkip("powerlevel10k", ver)
	}
	dest := filepath.Join(r.zshCustomDir(), "themes", "powerlevel10k")
	return r.gitClone(ctx, "https://github.com/romkatv/powerlevel10k.git", dest, "--depth=1")
}

func cursorCLIVersion(ctx context.Context, r Registry) (string, error) {
	if v, err := commandVersion(ctx, r, "cursor", "--version"); err == nil {
		return v, nil
	}
	return commandVersion(ctx, r, "cursor-agent", "--version")
}

func installCursorCLI(ctx context.Context, r Registry) error {
	if ver, err := cursorCLIVersion(ctx, r); err == nil {
		return r.writeAppSkip("cursor-cli", ver)
	}
	return r.runRemoteScript(ctx, "https://cursor.com/install", "bash", nil)
}

const gitkrakenSnap = "gitkraken"

func gitkrakenVersion(ctx context.Context, r Registry) (string, error) {
	out, err := r.runApp(ctx, "snap", "list", gitkrakenSnap)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) == 0 {
		return "", fmt.Errorf("gitkraken not installed")
	}
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" {
		return "", fmt.Errorf("gitkraken not installed")
	}
	return last, nil
}

func installGitkraken(ctx context.Context, r Registry) error {
	if ver, err := gitkrakenVersion(ctx, r); err == nil {
		return r.writeAppSkip("gitkraken", ver)
	}
	return r.runAppStream(ctx, "sudo", "snap", "install", gitkrakenSnap, "--classic")
}

func homebrewPathEnv(r Registry) []string {
	cur := ""
	if r.appDeps.Getenv != nil {
		cur = r.appDeps.Getenv("PATH")
	}
	brewPath := "/home/linuxbrew/.linuxbrew/bin:/home/linuxbrew/.linuxbrew/sbin"
	if cur != "" {
		brewPath += ":" + cur
	}
	return []string{"PATH=" + brewPath}
}

func homebrewVersion(ctx context.Context, r Registry) (string, error) {
	out, err := r.appDeps.Run(ctx, Exec{
		Env:  homebrewPathEnv(r),
		Args: []string{r.pathBinary("/home/linuxbrew/.linuxbrew/bin", "brew"), "--version"},
	})
	if err != nil {
		return "", err
	}
	v := firstLine(out)
	if v == "" {
		return "", fmt.Errorf("homebrew not installed")
	}
	return v, nil
}

func installHomebrew(ctx context.Context, r Registry) error {
	if ver, err := homebrewVersion(ctx, r); err == nil {
		return r.writeAppSkip("homebrew", ver)
	}
	return r.runRemoteScript(ctx,
		"https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh",
		"bash", []string{"NONINTERACTIVE=1"})
}

func fnmPathEnv(r Registry) []string {
	cur := ""
	if r.appDeps.Getenv != nil {
		cur = r.appDeps.Getenv("PATH")
	}
	fnmDir := filepath.Join(r.homeDir(), ".local", "share", "fnm")
	if cur != "" {
		fnmDir += ":" + cur
	}
	return []string{"PATH=" + fnmDir}
}

func nodeVersion(ctx context.Context, r Registry) (string, error) {
	if v, err := commandVersion(ctx, r, "node", "--version"); err == nil {
		return v, nil
	}
	fnmDir := filepath.Join(r.homeDir(), ".local", "share", "fnm")
	matches, err := filepath.Glob(filepath.Join(fnmDir, "node-versions", "*", "installation", "bin", "node"))
	if err != nil || len(matches) == 0 {
		return "", fmt.Errorf("node not installed")
	}
	out, err := r.runApp(ctx, matches[0], "--version")
	if err != nil {
		return "", err
	}
	v := firstLine(out)
	if v == "" {
		return "", fmt.Errorf("node not installed")
	}
	return v, nil
}

func installNode(ctx context.Context, r Registry) error {
	if ver, err := nodeVersion(ctx, r); err == nil {
		return r.writeAppSkip("node", ver)
	}
	_, err := r.appDeps.Run(ctx, Exec{
		Env:  fnmPathEnv(r),
		Args: []string{r.pathBinary(filepath.Join(r.homeDir(), ".local", "share", "fnm"), "fnm"), "install", "24"},
		Out:  r.appOut(),
		Err:  r.appErrOut(),
	})
	return err
}

func ollamaVersion(ctx context.Context, r Registry) (string, error) {
	return commandVersion(ctx, r, "ollama", "--version")
}

func installOllama(ctx context.Context, r Registry) error {
	if ver, err := ollamaVersion(ctx, r); err == nil {
		return r.writeAppSkip("ollama", ver)
	}
	return r.runRemoteScript(ctx, "https://ollama.com/install.sh", "sh", nil)
}

func fontsVersion(ctx context.Context, r Registry) (string, error) {
	out, err := r.runApp(ctx, "fc-list")
	if err != nil {
		return "", err
	}
	lower := strings.ToLower(out)
	if strings.Contains(lower, "firacode") &&
		strings.Contains(lower, "iosevka") &&
		strings.Contains(lower, "meslo") {
		return "present", nil
	}
	return "", fmt.Errorf("fonts not installed")
}

func installFonts(ctx context.Context, r Registry) error {
	if ver, err := fontsVersion(ctx, r); err == nil {
		return r.writeAppSkip("fonts", ver)
	}
	fontsDir := filepath.Join(r.homeDir(), ".local", "share", "fonts")
	iosevkaDir := filepath.Join(fontsDir, "Iosevka")
	mesloDir := filepath.Join(fontsDir, "MesloLGS_NF")
	if err := os.MkdirAll(iosevkaDir, 0o750); err != nil {
		return fmt.Errorf("fonts: create %s: %w", iosevkaDir, err)
	}
	if err := os.MkdirAll(mesloDir, 0o750); err != nil {
		return fmt.Errorf("fonts: create %s: %w", mesloDir, err)
	}
	if err := installIosevkaFonts(ctx, r, iosevkaDir); err != nil {
		return err
	}
	if err := installMesloFonts(ctx, r, mesloDir); err != nil {
		return err
	}
	return r.runAppStream(ctx, "fc-cache", "-f")
}

func installIosevkaFonts(ctx context.Context, r Registry, dir string) error {
	const ver = "34.8.1"
	for _, variant := range []string{"", "Term"} {
		name := fmt.Sprintf("PkgTTF-Iosevka%s-%s.zip", variant, ver)
		url := fmt.Sprintf("https://github.com/be5invis/Iosevka/releases/download/v%s/%s", ver, name)
		data, err := r.appDeps.Fetch(ctx, url)
		if err != nil {
			return fmt.Errorf("fonts: download Iosevka%s: %w", variant, err)
		}
		archive := filepath.Join(dir, name)
		if err := os.WriteFile(archive, data, 0o600); err != nil {
			return fmt.Errorf("fonts: write %s: %w", archive, err)
		}
		err = r.runAppStream(ctx, "unzip", "-oq", archive, "-d", dir)
		_ = os.Remove(archive)
		if err != nil {
			return fmt.Errorf("fonts: extract Iosevka%s: %w", variant, err)
		}
	}
	return nil
}

func installMesloFonts(ctx context.Context, r Registry, dir string) error {
	styles := []string{"Regular", "Bold", "Italic", "Bold Italic"}
	for _, style := range styles {
		encoded := strings.ReplaceAll(style, " ", "%20")
		url := fmt.Sprintf("https://github.com/romkatv/powerlevel10k-media/raw/master/MesloLGS%%20NF%%20%s.ttf", encoded)
		data, err := r.appDeps.Fetch(ctx, url)
		if err != nil {
			return fmt.Errorf("fonts: download MesloLGS NF %s: %w", style, err)
		}
		dest := filepath.Join(dir, fmt.Sprintf("MesloLGS NF %s.ttf", style))
		if err := os.WriteFile(dest, data, 0o600); err != nil {
			return fmt.Errorf("fonts: write %s: %w", dest, err)
		}
	}
	return nil
}
