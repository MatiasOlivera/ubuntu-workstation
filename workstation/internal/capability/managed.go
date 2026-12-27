package capability

import "slices"

// ManagedApps holds the external package and artifact names installed by
// declared capabilities, grouped by the tool that owns them.
type ManagedApps struct {
	Apt      []string
	Snap     []string
	Flatpak  []string
	AppImage []string
}

// Managed returns the declared external install targets for all capabilities.
func Managed() ManagedApps {
	apt := make([]string, 0, len(packageCatalog)+len(aptApps)+4)
	for _, spec := range packageCatalog {
		apt = append(apt, spec.apt)
	}
	for _, app := range aptApps {
		apt = append(apt, app.aptPkgs...)
		if app.dpkgPkg != "" {
			apt = append(apt, app.dpkgPkg)
		}
	}
	apt = append(apt, orcaAptPkg, ghosttyAptPkg, handyAptPkg, zshAptPkg)

	flatpak := make([]string, 0)
	for _, app := range flatpakApps {
		flatpak = append(flatpak, app.refs...)
	}
	return ManagedApps{
		Apt:      uniqueSorted(apt),
		Snap:     uniqueSorted([]string{gitkrakenSnap}),
		Flatpak:  uniqueSorted(flatpak),
		AppImage: uniqueSorted([]string{anythingLLMAppAMD64, anythingLLMAppARM64}),
	}
}

func uniqueSorted(values []string) []string {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}
