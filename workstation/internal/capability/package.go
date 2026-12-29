package capability

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/observability"
	domainpkg "github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/pkg"
)

// ErrUnknownPackage signals a package name that has no implementation.
var ErrUnknownPackage = errors.New("unknown package")

// PackageDeps carries the external operations used to install a package. Tests
// replace them to assert the commands and output an installation produces.
type PackageDeps struct {
	Status  func(context.Context, string) (bool, error)
	Install func(context.Context, ...string) error
}

type packageSpec struct {
	name string
	apt  string
}

var packageCatalog = []packageSpec{
	{name: "build_essential", apt: "build-essential"},
	{name: "ca_certificates", apt: "ca-certificates"},
	{name: "file", apt: "file"},
	{name: "flatpak", apt: "flatpak"},
	{name: "fontconfig", apt: "fontconfig"},
	{name: "fonts_firacode", apt: "fonts-firacode"},
	{name: "gnome_software_plugin_flatpak", apt: "gnome-software-plugin-flatpak"},
	{name: "libglib2_0_bin", apt: "libglib2.0-bin"},
	{name: "minisign", apt: "minisign"},
	{name: "procps", apt: "procps"},
	{name: "unzip", apt: "unzip"},
	{name: "util_linux_extra", apt: "util-linux-extra"},
	{name: "ydotool", apt: "ydotool"},
}

var packageByName = func() map[string]packageSpec {
	byName := make(map[string]packageSpec, len(packageCatalog))
	for _, spec := range packageCatalog {
		byName[spec.name] = spec
	}
	return byName
}()

// Install makes the named package available on the machine.
func (r Registry) Install(ctx context.Context, name string) error {
	spec, ok := packageByName[name]
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownPackage, name)
	}
	model := domainpkg.Package{Name: spec.apt}.WithRunner(func(ctx context.Context) error {
		return spec.install(ctx, r.pkgDeps, r.out)
	})
	if err := model.Install(ctx); err != nil {
		return fmt.Errorf("install %s: %w", name, err)
	}
	return nil
}

func (s packageSpec) install(ctx context.Context, deps PackageDeps, out io.Writer) error {
	installed, err := deps.Status(ctx, s.apt)
	if err != nil {
		return fmt.Errorf("check %s: %w", s.apt, err)
	}
	if installed {
		_, err := fmt.Fprintf(out, "skip: %s already installed\n", s.apt)
		return err
	}
	if err := deps.Install(ctx, "sudo", "apt", "install", "-y", s.apt); err != nil {
		return fmt.Errorf("apt install %s: %w", s.apt, err)
	}
	return nil
}

func packageStatus(ctx context.Context, apt string) (bool, error) {
	// #nosec G204 -- the package name comes from the package catalog
	out, err := exec.CommandContext(ctx, "dpkg-query", "-W", "-f=${Status}", apt).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return false, nil
		}
		return false, fmt.Errorf("query %s: %w", apt, err)
	}
	return strings.Contains(string(out), "install ok installed"), nil
}

func packageInstall(ctx context.Context, args ...string) error {
	return observability.ObserveCommand(ctx, args, func() error {
		// #nosec G204 -- command and arguments come from the package catalog
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", args[0], err)
		}
		return nil
	})
}
