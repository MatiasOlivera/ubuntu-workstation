package resolve

import (
	"fmt"
	"path"
	"strings"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/artifact"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/integrity"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/metadata"
)

func FromGitHubRelease(raw []byte, asset string) (artifact.Artifact, integrity.Integrity, error) {
	m, err := metadata.ParseGitHubRelease(raw, asset)
	if err != nil {
		return artifact.Artifact{}, integrity.Integrity{}, err
	}
	return toDomain(m)
}

func FromFormula(raw []byte, asset string) (artifact.Artifact, integrity.Integrity, error) {
	m, err := metadata.ParseFormula(raw, asset)
	if err != nil {
		return artifact.Artifact{}, integrity.Integrity{}, err
	}
	return toDomain(m)
}

func FromManifest(raw []byte, asset string) (artifact.Artifact, integrity.Integrity, error) {
	m, err := metadata.ParseManifest(raw, asset)
	if err != nil {
		return artifact.Artifact{}, integrity.Integrity{}, err
	}
	return toDomain(m)
}

func toDomain(m metadata.Metadata) (artifact.Artifact, integrity.Integrity, error) {
	if m.URL == "" || m.Algorithm == "" || (m.Digest == "" && m.ChecksumsURL == "") {
		return artifact.Artifact{}, integrity.Integrity{}, fmt.Errorf("incomplete metadata for %s", m.ArtifactName)
	}
	a := artifact.Artifact{
		FileName:     m.ArtifactName,
		Version:      m.Version,
		Architecture: architectureOf(m.ArtifactName),
		DownloadURL:  m.URL,
		Format:       formatOf(m.ArtifactName),
	}
	i := integrity.Integrity{
		Algorithm:      m.Algorithm,
		Digest:         m.Digest,
		MaterialSource: m.Origin,
		AssetName:      m.ArtifactName,
	}
	if m.ChecksumsURL != "" {
		i.MaterialSource = "checksums"
		i.MaterialURL = m.ChecksumsURL
	}
	return a, i, nil
}

func architectureOf(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "x86_64"), strings.Contains(lower, "x64"), strings.Contains(lower, "amd64"):
		return "x86_64"
	case strings.Contains(lower, "aarch64"), strings.Contains(lower, "arm64"):
		return "arm64"
	default:
		return ""
	}
}

func formatOf(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".tar.gz"):
		return "tar.gz"
	case strings.HasSuffix(lower, ".appimage"):
		return "AppImage"
	default:
		return strings.TrimPrefix(path.Ext(lower), ".")
	}
}
