// Package resolve turns publisher metadata into the artifact, integrity and
// checksums-file models.
package resolve

import (
	"fmt"
	"path"
	"strings"

	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/artifact"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/checksums"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/integrity"
	"github.com/MatiasOlivera/ubuntu-workstation/workstation/internal/metadata"
)

type resolution struct {
	artifact      artifact.Artifact
	integrity     integrity.Integrity
	checksumsFile checksums.ChecksumsFile
}

// FromGitHubRelease resolves one artifact from GitHub's release description.
func FromGitHubRelease(raw []byte, asset string) (artifact.Artifact, integrity.Integrity, checksums.ChecksumsFile, error) {
	m, err := metadata.ParseGitHubRelease(raw, asset)
	if err != nil {
		return artifact.Artifact{}, integrity.Integrity{}, checksums.ChecksumsFile{}, err
	}
	r, err := toDomain(m)
	return r.artifact, r.integrity, r.checksumsFile, err
}

// FromFormula resolves one artifact from a Homebrew formula.
func FromFormula(raw []byte, asset string) (artifact.Artifact, integrity.Integrity, checksums.ChecksumsFile, error) {
	m, err := metadata.ParseFormula(raw, asset)
	if err != nil {
		return artifact.Artifact{}, integrity.Integrity{}, checksums.ChecksumsFile{}, err
	}
	r, err := toDomain(m)
	return r.artifact, r.integrity, r.checksumsFile, err
}

// FromManifest resolves one artifact from the publisher's manifest.
func FromManifest(raw []byte, asset string) (artifact.Artifact, integrity.Integrity, checksums.ChecksumsFile, error) {
	m, err := metadata.ParseManifest(raw, asset)
	if err != nil {
		return artifact.Artifact{}, integrity.Integrity{}, checksums.ChecksumsFile{}, err
	}
	r, err := toDomain(m)
	return r.artifact, r.integrity, r.checksumsFile, err
}

func toDomain(m metadata.Metadata) (resolution, error) {
	if m.URL == "" || m.Algorithm == "" || (m.Digest == "" && m.ChecksumsURL == "") {
		return resolution{}, fmt.Errorf("incomplete metadata for %s", m.ArtifactName)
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
	var cf checksums.ChecksumsFile
	if m.ChecksumsURL != "" {
		i.MaterialSource = "checksums"
		i.MaterialURL = m.ChecksumsURL
		cf = checksums.ChecksumsFile{
			FileName:    path.Base(m.ChecksumsURL),
			DownloadURL: m.ChecksumsURL,
			Format:      "sha256sum",
		}
	}
	return resolution{artifact: a, integrity: i, checksumsFile: cf}, nil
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
